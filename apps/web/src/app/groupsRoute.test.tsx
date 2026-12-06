import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { server } from "../../tests/support/server";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { useSession } from "@/app/providers/SessionContext";

function SwitchAccount() {
  const { applySignedIn, status } = useSession();
  return (
    <button
      disabled={status !== "authenticated"}
      onClick={() =>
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
        })
      }
    >
      Switch account
    </button>
  );
}

describe("Groups route", () => {
  it("returns to the signed-out state after a final 401", async () => {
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
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:unauthenticated",
            title: "Sign in",
            status: 401,
            detail: "Sign in",
          },
          { status: 401 },
        ),
      ),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    expect(
      await screen.findByText("Đăng nhập để xem nhóm của bạn."),
    ).toBeVisible();
    expect(screen.queryByRole("link", { name: "Nhóm" })).toBeNull();
  });
  it("does not show a late response from the previous account", async () => {
    localStorage.clear();
    let release: () => void = () => {};
    let requested: () => void = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      requested = resolve;
    });
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "first",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/groups", async ({ request }) => {
        if (request.headers.get("Authorization") === "Bearer first") {
          requested();
          await pending;
          return HttpResponse.json({
            items: [
              {
                groupId: "old",
                name: "Private old group",
                isOrganizer: true,
                memberCount: 1,
              },
            ],
            nextCursor: null,
          });
        }
        return HttpResponse.json({
          items: [
            {
              groupId: "new",
              name: "New group",
              isOrganizer: true,
              memberCount: 1,
            },
          ],
          nextCursor: null,
        });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <SwitchAccount />
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    await started;
    await userEvent.click(
      screen.getByRole("button", { name: "Switch account" }),
    );
    expect(
      await screen.findByRole("link", { name: "New group" }),
    ).toBeVisible();
    release();
    expect(screen.queryByText("Private old group")).toBeNull();
  });
  it.each(["business", "admin"])(
    "does not request groups for a %s account",
    async (role) => {
      localStorage.clear();
      let requests = 0;
      server.use(
        http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
          HttpResponse.json({
            outcome: "signedIn",
            accessToken: "test",
            expiresIn: 3600,
            account: {
              id: "other",
              role,
              displayName: "Linh",
              avatarUrl: null,
            },
          }),
        ),
        http.get("http://127.0.0.1:8080/groups", () => {
          requests++;
          return HttpResponse.json({ items: [], nextCursor: null });
        }),
      );
      render(
        <MemoryRouter initialEntries={["/groups"]}>
          <AppProviders>
            <AppRoutes />
          </AppProviders>
        </MemoryRouter>,
      );
      expect(
        await screen.findByText("Tài khoản này không thể sử dụng nhóm."),
      ).toBeVisible();
      expect(screen.queryByRole("link", { name: "Nhóm" })).toBeNull();
      expect(requests).toBe(0);
    },
  );
  it("hides the header entry after an access denial", async () => {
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
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:access-denied",
            title: "Denied",
            status: 403,
            detail: "Denied",
          },
          { status: 403 },
        ),
      ),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    expect(
      await screen.findByText("Tài khoản này không thể sử dụng nhóm."),
    ).toBeVisible();
    expect(screen.queryByRole("link", { name: "Nhóm" })).toBeNull();
  });

  it.each(["malformed", "server error"])(
    "retries a %s first-page response",
    async (failure) => {
      localStorage.clear();
      let count = 0;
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
        http.get("http://127.0.0.1:8080/groups", () => {
          count++;
          if (count === 1 && failure === "server error")
            return HttpResponse.json({}, { status: 500 });
          return HttpResponse.json(
            count === 1 ? { items: [] } : { items: [], nextCursor: null },
          );
        }),
      );
      render(
        <MemoryRouter initialEntries={["/groups"]}>
          <AppProviders>
            <AppRoutes />
          </AppProviders>
        </MemoryRouter>,
      );
      await userEvent.click(
        await screen.findByRole("button", { name: "Thử lại" }),
      );
      expect(await screen.findByText("Bạn chưa có nhóm nào.")).toBeVisible();
      expect(count).toBe(2);
    },
  );
  it("loads the first page for a member and presents links in server order", async () => {
    localStorage.clear();
    let search = "";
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
      http.get("http://127.0.0.1:8080/groups", ({ request }) => {
        search = new URL(request.url).search;
        return HttpResponse.json({
          items: [
            {
              groupId: "one",
              name: "Hà Nội",
              isOrganizer: true,
              memberCount: 2,
            },
            {
              groupId: "two",
              name: "Đà Lạt",
              isOrganizer: false,
              memberCount: 1,
            },
          ],
          nextCursor: null,
        });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    expect(await screen.findByRole("link", { name: "Hà Nội" })).toHaveAttribute(
      "href",
      "/groups/one",
    );
    expect(screen.getByRole("link", { name: "Đà Lạt" })).toHaveAttribute(
      "href",
      "/groups/two",
    );
    expect(search).toBe("?limit=20");
    expect(screen.getByRole("link", { name: "Nhóm" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });
  it("offers sign in to a signed-out visitor without requesting groups", async () => {
    localStorage.clear();
    let requests = 0;
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({}, { status: 401 }),
      ),
      http.get("http://127.0.0.1:8080/groups", () => {
        requests++;
        return HttpResponse.json({ items: [], nextCursor: null });
      }),
    );
    render(
      <MemoryRouter initialEntries={["/groups"]}>
        <AppProviders>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    expect(
      await screen.findByRole("heading", { name: "Nhóm của bạn" }),
    ).toBeVisible();
    expect(
      await screen.findByRole("link", { name: "Đăng nhập" }),
    ).toHaveAttribute("href", "/signin");
    expect(requests).toBe(0);
  });
});
