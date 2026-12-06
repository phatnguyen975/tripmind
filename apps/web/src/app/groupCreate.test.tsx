import { act, fireEvent, render, screen } from "@testing-library/react";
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
    const switchSession = () =>
      applySignedIn({
        outcome: "signedIn",
        accessToken: "other",
        expiresIn: 3600,
        account: {
          id: "member-2",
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
  it("ignores a create response after the account changes", async () => {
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
      window.dispatchEvent(new Event("test-switch-session"));
      release();
    });
    expect(
      await screen.findByRole("heading", { name: "Nhóm của bạn" }),
    ).toBeVisible();
    expect(screen.queryByRole("heading", { name: "Old group" })).toBeNull();
  });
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
