import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { useEffect } from "react";
import { describe, expect, it } from "vitest";
import { server } from "../../tests/support/server";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { useSession } from "@/app/providers/SessionContext";

function SessionSwitch() {
  const { applySignedIn } = useSession();
  useEffect(() => {
    const switchSession = (event: Event) =>
      applySignedIn({
        outcome: "signedIn",
        accessToken: "other",
        expiresIn: 3600,
        account: {
          id: (event as CustomEvent<string>).detail,
          role: "member",
          displayName: "Minh",
          avatarUrl: null,
        },
      });
    window.addEventListener("test-switch-session", switchSession);
    return () =>
      window.removeEventListener("test-switch-session", switchSession);
  }, [applySignedIn]);
  return null;
}

function setup(post: Parameters<typeof http.post>[1]) {
  localStorage.clear();
  server.use(
    http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
      HttpResponse.json({
        outcome: "signedIn",
        accessToken: "test",
        expiresIn: 3600,
        account: {
          id: "member-1",
          role: "member",
          displayName: "Linh",
          avatarUrl: null,
        },
      }),
    ),
    http.get("http://127.0.0.1:8080/groups", () =>
      HttpResponse.json({ items: [], nextCursor: null }),
    ),
    http.post("http://127.0.0.1:8080/groups", post),
  );
  render(
    <MemoryRouter initialEntries={["/groups"]}>
      <AppProviders>
        <SessionSwitch />
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

describe("creating a group", () => {
  it("offers a list check when an ambiguous creation fails after the dialog closes", async () => {
    let release = () => {};
    let markStarted = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    let posts = 0;
    setup(async () => {
      posts++;
      markStarted();
      await pending;
      return HttpResponse.json({}, { status: 500 });
    });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
    await user.type(screen.getByRole("textbox", { name: "Tên nhóm" }), "Draft");
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    await started;
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    await act(async () => {
      release();
    });
    const check = await screen.findByRole("button", {
      name: "Kiểm tra danh sách nhóm",
    });
    await user.click(check);
    expect(posts).toBe(1);
    expect(screen.getByRole("heading", { name: "Nhóm của bạn" })).toBeVisible();
  });
  it("reports a late creation failure once while the dialog is reopened", async () => {
    let release = () => {};
    let markStarted = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    let posts = 0;
    setup(async () => {
      posts++;
      markStarted();
      await pending;
      return HttpResponse.json({}, { status: 500 });
    });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
    await user.type(screen.getByRole("textbox", { name: "Tên nhóm" }), "Draft");
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    await started;
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    await act(async () => {
      release();
    });
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Không thể xác nhận việc tạo nhóm.");
    expect(screen.getByRole("dialog")).toContainElement(alert);
    expect(screen.getAllByRole("alert", { hidden: true })).toHaveLength(1);
    await new Promise((resolve) => setTimeout(resolve, 300));
    expect(screen.getByTestId("group-announcer")).toBeEmptyDOMElement();
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    expect(
      await screen.findByRole("button", { name: "Kiểm tra danh sách nhóm" }),
    ).toBeVisible();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(posts).toBe(1);
  });
  it("refreshes and announces a group created after the dialog closes", async () => {
    localStorage.clear();
    let release = () => {};
    let markStarted = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    const id = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
    let created = false;
    const details = {
      groupId: id,
      name: "Late group",
      isOrganizer: true,
      memberCount: 1,
      members: [
        {
          memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
          displayName: "Linh",
          isOrganizer: true,
          availableForTrips: true,
        },
      ],
      limits: { groupBudgetVnd: null, myCapVnd: null, effectiveCapVnd: null },
    };
    let posts = 0;
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "test",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups", () =>
        HttpResponse.json({
          items: created
            ? [
                {
                  groupId: id,
                  name: "Late group",
                  isOrganizer: true,
                  memberCount: 1,
                },
              ]
            : [],
          nextCursor: null,
        }),
      ),
      http.post("http://127.0.0.1:8080/groups", async () => {
        posts++;
        markStarted();
        await pending;
        created = true;
        return HttpResponse.json(details, { status: 201 });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
    await user.type(
      screen.getByRole("textbox", { name: "Tên nhóm" }),
      "Late group",
    );
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    await started;
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    await act(async () => {
      release();
    });
    expect(
      await screen.findByRole("link", { name: "Late group" }),
    ).toBeVisible();
    expect(screen.getByRole("heading", { name: "Nhóm của bạn" })).toBeVisible();
    expect(screen.getByText("Đã tạo nhóm.", { selector: "p" })).toBeVisible();
    await waitFor(() =>
      expect(screen.getByTestId("group-announcer")).toHaveTextContent(
        "Đã tạo nhóm.",
      ),
    );
    expect(posts).toBe(1);
  });
  it("announces a late creation once while the dialog is reopened", async () => {
    let release = () => {};
    let markStarted = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    setup(async () => {
      markStarted();
      await pending;
      return HttpResponse.json(
        {
          groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
          name: "Late group",
          isOrganizer: true,
          memberCount: 1,
          members: [
            {
              memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
              displayName: "Linh",
              isOrganizer: true,
              availableForTrips: true,
            },
          ],
          limits: {
            groupBudgetVnd: null,
            myCapVnd: null,
            effectiveCapVnd: null,
          },
        },
        { status: 201 },
      );
    });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
    await user.type(
      screen.getByRole("textbox", { name: "Tên nhóm" }),
      "Late group",
    );
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    await started;
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    await act(async () => {
      release();
    });
    expect(
      await screen.findByText("Đã tạo nhóm.", { selector: "[role=dialog] p" }),
    ).toBeVisible();
    await waitFor(() =>
      expect(
        screen
          .getAllByTestId("group-announcer")
          .filter((region) => region.textContent === "Đã tạo nhóm."),
      ).toHaveLength(1),
    );
    await new Promise((resolve) => setTimeout(resolve, 300));
    expect(
      screen
        .getAllByTestId("group-announcer")
        .filter((region) => region.textContent === "Đã tạo nhóm."),
    ).toHaveLength(1);
  });
  it("announces a created group once through the destination's polite region", async () => {
    const details = {
      groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
      name: "Đà Lạt",
      isOrganizer: true,
      memberCount: 1,
      members: [
        {
          memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
          displayName: "Linh",
          isOrganizer: true,
          availableForTrips: true,
        },
      ],
      limits: { groupBudgetVnd: null, myCapVnd: null, effectiveCapVnd: null },
    };
    setup(() => HttpResponse.json(details, { status: 201 }));
    server.use(
      http.get("http://127.0.0.1:8080/groups/:id", () =>
        HttpResponse.json(details),
      ),
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
    await user.type(
      screen.getByRole("textbox", { name: "Tên nhóm" }),
      "Đà Lạt",
    );
    const states: string[] = [];
    let destination: Element | null = null;
    const observer = new MutationObserver(() => {
      const region = document.querySelector('[data-testid="group-announcer"]');
      if (region && region !== destination) {
        destination = region;
        states.length = 0;
      }
      if (region) states.push(region.textContent ?? "");
    });
    observer.observe(document.body, {
      childList: true,
      subtree: true,
      characterData: true,
    });
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    expect(
      await screen.findByRole("heading", { name: "Đà Lạt", level: 1 }),
    ).toHaveFocus();
    const region = screen.getByTestId("group-announcer");
    await waitFor(() => expect(region).toHaveTextContent("Đã tạo nhóm."));
    observer.disconnect();
    expect(region).toBe(destination);
    expect(states[0]).toBe("");
    expect(region.children).toHaveLength(1);
    expect(screen.getByText("Đã tạo nhóm.", { selector: "p" })).toBeVisible();
    expect(
      screen.getByText("Đã tạo nhóm.", { selector: "p" }),
    ).not.toHaveAttribute("role");
  });
  it("ignores an old session's access denial after switching accounts", async () => {
    let release = () => {};
    let markStarted = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    setup(async () => {
      markStarted();
      await pending;
      return HttpResponse.json(
        {
          type: "urn:tripmind:problem:access-denied",
          title: "Denied",
          status: 403,
          detail: "Denied",
        },
        { status: 403 },
      );
    });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
    await user.type(screen.getByRole("textbox", { name: "Tên nhóm" }), "Draft");
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    await started;
    await act(async () => {
      window.dispatchEvent(
        new CustomEvent("test-switch-session", { detail: "member-2" }),
      );
    });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await act(async () => {
      release();
    });
    expect(await screen.findByRole("link", { name: "Nhóm" })).toBeVisible();
    expect(
      screen.queryByText("Tài khoản này không thể sử dụng nhóm."),
    ).toBeNull();
  });
  it("enforces access denial returned after the create dialog closes", async () => {
    let release = () => {};
    let markStarted = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    setup(async () => {
      markStarted();
      await pending;
      return HttpResponse.json(
        {
          type: "urn:tripmind:problem:access-denied",
          title: "Denied",
          status: 403,
          detail: "Denied",
        },
        { status: 403 },
      );
    });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
    await user.type(screen.getByRole("textbox", { name: "Tên nhóm" }), "Draft");
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    await started;
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    await act(async () => {
      release();
    });
    expect(
      await screen.findByText("Tài khoản này không thể sử dụng nhóm."),
    ).toBeVisible();
    expect(screen.queryByRole("link", { name: "Nhóm" })).toBeNull();
  });
  it("keeps a fresh session when initial restoration finishes late", async () => {
    localStorage.clear();
    let release: () => void = () => {};
    let requestStarted: () => void = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      requestStarted = resolve;
    });
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", async () => {
        requestStarted();
        await pending;
        return HttpResponse.json({}, { status: 401 });
      }),
      http.get("http://127.0.0.1:8080/groups", () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <SessionSwitch />
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    await started;
    await act(async () =>
      window.dispatchEvent(
        new CustomEvent("test-switch-session", { detail: "member-1" }),
      ),
    );
    expect(await screen.findByRole("link", { name: "Nhóm" })).toBeVisible();
    await act(async () => {
      release();
    });
    await waitFor(() =>
      expect(screen.getByRole("link", { name: "Nhóm" })).toBeVisible(),
    );
    expect(screen.queryByText("Đăng nhập để xem nhóm của bạn.")).toBeNull();
  });
  it("keeps the dialog's attempt through a definite 401 and renewal", async () => {
    let posts = 0;
    const id = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
    const details = {
      groupId: id,
      name: "New group",
      isOrganizer: true,
      memberCount: 1,
      members: [
        {
          memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
          displayName: "Linh",
          isOrganizer: true,
          availableForTrips: true,
        },
      ],
      limits: { groupBudgetVnd: null, myCapVnd: null, effectiveCapVnd: null },
    };
    setup(() =>
      ++posts === 1
        ? HttpResponse.json(
            {
              type: "urn:tripmind:problem:unauthenticated",
              title: "Sign in",
              status: 401,
              detail: "Sign in",
            },
            { status: 401 },
          )
        : HttpResponse.json(details, { status: 201 }),
    );
    server.use(
      http.get("http://127.0.0.1:8080/groups/:id", () =>
        HttpResponse.json(details),
      ),
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
    await user.type(
      screen.getByRole("textbox", { name: "Tên nhóm" }),
      "New group",
    );
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    expect(
      await screen.findByRole("heading", { name: "New group" }),
    ).toBeVisible();
    expect(posts).toBe(2);
  });
  it.each(["member-1", "member-2"])(
    "ignores a create response after a new session for %s",
    async (nextId) => {
      let release: () => void = () => {};
      let requestStarted: () => void = () => {};
      const pending = new Promise<void>((resolve) => {
        release = resolve;
      });
      const started = new Promise<void>((resolve) => {
        requestStarted = resolve;
      });
      setup(async () => {
        requestStarted();
        await pending;
        return HttpResponse.json(
          {
            groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
            name: "Old group",
            isOrganizer: true,
            memberCount: 1,
            members: [
              {
                memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
                displayName: "Linh",
                isOrganizer: true,
                availableForTrips: true,
              },
            ],
            limits: {
              groupBudgetVnd: null,
              myCapVnd: null,
              effectiveCapVnd: null,
            },
          },
          { status: 201 },
        );
      });
      const user = userEvent.setup();
      await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
      await user.type(
        screen.getByRole("textbox", { name: "Tên nhóm" }),
        "Old group",
      );
      await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
      await started;
      await act(async () => {
        window.dispatchEvent(
          new CustomEvent("test-switch-session", { detail: nextId }),
        );
      });
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      await act(async () => {
        release();
      });
      expect(
        await screen.findByRole("heading", { name: "Nhóm của bạn" }),
      ).toBeVisible();
      expect(screen.queryByRole("heading", { name: "Old group" })).toBeNull();
    },
  );
  it.each(["x", "😀".repeat(60)])(
    "accepts a valid boundary name",
    async (name) => {
      let submitted: unknown;
      setup(async ({ request }) => {
        submitted = await request.json();
        return HttpResponse.json(
          {
            type: "urn:tripmind:problem:invalid-input",
            title: "Invalid",
            status: 422,
            detail: "Invalid",
            errors: [{ pointer: "/name", code: "invalid", message: "Invalid" }],
          },
          { status: 422 },
        );
      });
      const user = userEvent.setup();
      await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
      fireEvent.change(screen.getByRole("textbox", { name: "Tên nhóm" }), {
        target: { value: `  ${name}  ` },
      });
      await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
      expect(
        await screen.findByText("Tên nhóm phải có từ 1 đến 60 ký tự."),
      ).toBeVisible();
      expect(submitted).toEqual({ name });
    },
  );
  it("rejects blank and overlong names without a request", async () => {
    let posts = 0;
    setup(() => {
      posts++;
      return HttpResponse.json({});
    });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
    const field = screen.getByRole("textbox", { name: "Tên nhóm" });
    await user.type(field, "   ");
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    expect(field).toHaveAttribute("aria-invalid", "true");
    await user.clear(field);
    await user.type(field, "x".repeat(61));
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    expect(field).toHaveAttribute("aria-invalid", "true");
    expect(posts).toBe(0);
  });

  it("keeps a 422 name draft and focuses the field", async () => {
    setup(() =>
      HttpResponse.json(
        {
          type: "urn:tripmind:problem:invalid-input",
          title: "Invalid",
          status: 422,
          detail: "Invalid",
          errors: [{ pointer: "/name", code: "invalid", message: "Invalid" }],
        },
        { status: 422 },
      ),
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
    const field = screen.getByRole("textbox", { name: "Tên nhóm" });
    await user.type(field, "Draft");
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    expect(
      await screen.findByText("Tên nhóm phải có từ 1 đến 60 ký tự."),
    ).toBeVisible();
    expect(field).toHaveValue("Draft");
    expect(field).toHaveFocus();
  });

  it("does not retry an ambiguous creation when checking the list", async () => {
    let posts = 0;
    setup(() => {
      posts++;
      return HttpResponse.json({}, { status: 500 });
    });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Tạo nhóm" }));
    const field = screen.getByRole("textbox", { name: "Tên nhóm" });
    await user.type(field, "Draft");
    await user.click(screen.getByRole("button", { name: "Tạo nhóm" }));
    await user.click(
      await screen.findByRole("button", { name: "Kiểm tra danh sách nhóm" }),
    );
    expect(posts).toBe(1);
    expect(field).toHaveValue("Draft");
  });
});
