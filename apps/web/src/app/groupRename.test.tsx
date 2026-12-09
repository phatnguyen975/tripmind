import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { server } from "../../tests/support/server";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";

const id = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
const group = (name: string, isOrganizer = true) => ({
  groupId: id,
  name,
  isOrganizer,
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
});

function setup(isOrganizer = true) {
  localStorage.clear();
  let payload: unknown;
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
    http.get("http://127.0.0.1:8080/groups/:id", () =>
      HttpResponse.json(group("Hà Nội", isOrganizer)),
    ),
    http.patch("http://127.0.0.1:8080/groups/:id", async ({ request }) => {
      payload = await request.json();
      return HttpResponse.json(group("Đà Lạt"));
    }),
  );
  render(
    <MemoryRouter initialEntries={[`/groups/${id}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
  return () => payload;
}

describe("renaming a group", () => {
  it("reports a rename failure returned after the dialog closes", async () => {
    setup();
    let release = () => {};
    let markStarted = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    server.use(
      http.patch("http://127.0.0.1:8080/groups/:id", async () => {
        markStarted();
        await pending;
        return HttpResponse.json({}, { status: 500 });
      }),
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Đổi tên" }));
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    await started;
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    await act(async () => {
      release();
    });
    expect(
      await screen.findByText("Không thể đổi tên nhóm. Hãy thử lại.", {
        selector: "p",
      }),
    ).toBeVisible();
    expect(screen.getByRole("heading", { name: "Hà Nội" })).toBeVisible();
  });
  it("reports a late rename failure once while the dialog is reopened", async () => {
    setup();
    let release = () => {};
    let markStarted = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    server.use(
      http.patch("http://127.0.0.1:8080/groups/:id", async () => {
        markStarted();
        await pending;
        return HttpResponse.json({}, { status: 500 });
      }),
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Đổi tên" }));
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    await started;
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    await user.click(screen.getByRole("button", { name: "Đổi tên" }));
    await act(async () => {
      release();
    });
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Không thể đổi tên nhóm. Hãy thử lại.",
    );
    await new Promise((resolve) => setTimeout(resolve, 300));
    expect(screen.getByTestId("group-announcer")).toBeEmptyDOMElement();
  });
  it("updates the group when rename succeeds after the dialog closes", async () => {
    setup();
    let release = () => {};
    let markStarted = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    server.use(
      http.patch("http://127.0.0.1:8080/groups/:id", async () => {
        markStarted();
        await pending;
        return HttpResponse.json(group("Đà Lạt"));
      }),
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Đổi tên" }));
    const input = screen.getByRole("textbox", { name: "Tên nhóm" });
    await user.clear(input);
    await user.type(input, "Đà Lạt");
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    await started;
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    await act(async () => {
      release();
    });
    expect(
      await screen.findByRole("heading", { name: "Đà Lạt" }),
    ).toBeVisible();
    expect(
      screen.getByText("Đã đổi tên nhóm.", { selector: "p" }),
    ).toBeVisible();
  });
  it.each([
    [
      403,
      "urn:tripmind:problem:access-denied",
      "Tài khoản này không thể sử dụng nhóm.",
    ],
    [404, "urn:tripmind:problem:group-not-found", "Không tìm thấy nhóm"],
    [
      401,
      "urn:tripmind:problem:unauthenticated",
      "Đăng nhập để xem nhóm của bạn.",
    ],
  ])(
    "handles a late %i after the rename dialog is closed",
    async (status, type, message) => {
      setup();
      let release = () => {};
      let markStarted = () => {};
      const pending = new Promise<void>((resolve) => {
        release = resolve;
      });
      const started = new Promise<void>((resolve) => {
        markStarted = resolve;
      });
      server.use(
        http.patch("http://127.0.0.1:8080/groups/:id", async () => {
          markStarted();
          await pending;
          return HttpResponse.json(
            { type, title: "Denied", status, detail: "Denied" },
            { status },
          );
        }),
      );
      const user = userEvent.setup();
      await user.click(await screen.findByRole("button", { name: "Đổi tên" }));
      await user.click(screen.getByRole("button", { name: "Lưu" }));
      await started;
      await user.click(screen.getByRole("button", { name: "Hủy" }));
      await act(async () => {
        release();
      });
      expect((await screen.findAllByText(message))[0]).toBeVisible();
      expect(screen.queryByRole("heading", { name: "Thành viên" })).toBeNull();
      if (status === 403)
        expect(screen.queryByRole("link", { name: "Nhóm" })).toBeNull();
    },
  );
  it("keeps the draft and retries a transient rename failure", async () => {
    setup();
    let attempts = 0;
    server.use(
      http.patch("http://127.0.0.1:8080/groups/:id", () =>
        ++attempts === 1
          ? HttpResponse.json({}, { status: 500 })
          : HttpResponse.json(group("Đà Lạt")),
      ),
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Đổi tên" }));
    const input = screen.getByRole("textbox", { name: "Tên nhóm" });
    await user.clear(input);
    await user.type(input, "Đà Lạt");
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    expect(
      await screen.findByText("Không thể đổi tên nhóm. Hãy thử lại."),
    ).toBeVisible();
    expect(input).toHaveValue("Đà Lạt");
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    expect(
      await screen.findByRole("heading", { name: "Đà Lạt" }),
    ).toBeVisible();
    expect(attempts).toBe(2);
  });
  it("keeps details and reconciles authority after organizer-required", async () => {
    setup();
    let reads = 0;
    server.use(
      http.get("http://127.0.0.1:8080/groups/:id", () =>
        HttpResponse.json(group("Hà Nội", ++reads === 1)),
      ),
      http.patch("http://127.0.0.1:8080/groups/:id", () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:organizer-required",
            title: "Forbidden",
            status: 403,
            detail: "Forbidden",
          },
          { status: 403 },
        ),
      ),
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Đổi tên" }));
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    expect(
      await screen.findByText("Chỉ người tổ chức mới có thể đổi tên nhóm."),
    ).toBeVisible();
    expect(
      await screen.findByRole("heading", { name: "Hà Nội" }),
    ).toBeVisible();
    await screen.findByText("Linh");
    expect(screen.queryByRole("button", { name: "Đổi tên" })).toBeNull();
  });
  it.each([
    [
      403,
      "urn:tripmind:problem:access-denied",
      "Tài khoản này không thể sử dụng nhóm.",
    ],
    [404, "urn:tripmind:problem:group-not-found", "Không tìm thấy nhóm"],
  ])(
    "hides protected details after a %i response",
    async (status, type, message) => {
      setup();
      server.use(
        http.patch("http://127.0.0.1:8080/groups/:id", () =>
          HttpResponse.json(
            { type, title: "Denied", status, detail: "Denied" },
            { status },
          ),
        ),
      );
      const user = userEvent.setup();
      await user.click(await screen.findByRole("button", { name: "Đổi tên" }));
      await user.click(screen.getByRole("button", { name: "Lưu" }));
      expect((await screen.findAllByText(message))[0]).toBeVisible();
      expect(screen.queryByRole("heading", { name: "Thành viên" })).toBeNull();
      expect(screen.queryByText("Linh")).toBeNull();
    },
  );
  it("retains the draft and accepted name on a name validation error", async () => {
    setup();
    server.use(
      http.patch("http://127.0.0.1:8080/groups/:id", () =>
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
      ),
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Đổi tên" }));
    const input = screen.getByRole("textbox", { name: "Tên nhóm" });
    await user.clear(input);
    await user.type(input, "Draft");
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    expect(
      await screen.findByText("Tên nhóm phải có từ 1 đến 60 ký tự."),
    ).toBeVisible();
    expect(input).toHaveValue("Draft");
    expect(input).toHaveFocus();
    expect(
      screen.getByRole("heading", { level: 1, hidden: true }),
    ).toHaveTextContent("Hà Nội");
  });
  it("lets the organizer save a trimmed name and keeps focus on the action", async () => {
    const payload = setup();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Đổi tên" }));
    const input = screen.getByRole("textbox", { name: "Tên nhóm" });
    expect(input).toHaveValue("Hà Nội");
    await user.clear(input);
    await user.type(input, "  Đà Lạt  ");
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    expect(
      await screen.findByRole("heading", { name: "Đà Lạt" }),
    ).toBeVisible();
    expect(payload()).toEqual({ name: "Đà Lạt" });
    expect(screen.getByRole("button", { name: "Đổi tên" })).toHaveFocus();
    expect(
      screen.getByText("Đã đổi tên nhóm.", { selector: "p" }),
    ).toBeVisible();
    expect(document.title).toBe("Đà Lạt · TripMind");
    await user.click(screen.getByRole("button", { name: "Đổi tên" }));
    expect(
      screen.queryByText("Đã đổi tên nhóm.", { selector: "p" }),
    ).toBeNull();
    expect(screen.getByRole("textbox", { name: "Tên nhóm" })).toHaveValue(
      "Đà Lạt",
    );
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    const announcements = await screen.findAllByText("Đã đổi tên nhóm.");
    expect(announcements.some((el) => el.tagName === "P")).toBe(true);
  });
  it("announces each saved rename through one persistent polite region", async () => {
    setup();
    const user = userEvent.setup();
    await screen.findByRole("heading", { name: "Hà Nội" });
    const region = screen.getByTestId("group-announcer");
    expect(region).toHaveAttribute("aria-live", "polite");
    expect(region).toBeEmptyDOMElement();
    await user.click(screen.getByRole("button", { name: "Đổi tên" }));
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    await waitFor(() => expect(region).toHaveTextContent("Đã đổi tên nhóm."));
    expect(
      screen.getByText("Đã đổi tên nhóm.", { selector: "p" }),
    ).not.toHaveAttribute("role");
    const first = region.firstElementChild;
    await user.click(screen.getByRole("button", { name: "Đổi tên" }));
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    await waitFor(() => expect(region.firstElementChild).not.toBe(first));
    expect(region).toHaveTextContent("Đã đổi tên nhóm.");
    expect(screen.getByTestId("group-announcer")).toBe(region);
  });
  it("does not offer rename to an ordinary member", async () => {
    setup(false);
    await screen.findByRole("heading", { name: "Hà Nội" });
    expect(screen.queryByRole("button", { name: "Đổi tên" })).toBeNull();
  });
});
