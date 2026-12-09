import { render, screen, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { server } from "../../tests/support/server";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

describe("Admin Accounts route and navigation", () => {
  it("hides Account administration nav link and renders 401 view when signed out without calling admin APIs", async () => {
    let adminApiCalled = false;
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({ status: 401 }, { status: 401 }),
      ),
      http.get("http://127.0.0.1:8080/admin/accounts", () => {
        adminApiCalled = true;
        return HttpResponse.json({ items: [], nextCursor: null });
      }),
    );

    renderAt("/admin/accounts");

    expect(
      await screen.findByRole("heading", { name: "Yêu cầu đăng nhập" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Đăng nhập" })).toHaveAttribute(
      "href",
      "/signin",
    );
    expect(
      screen.queryByRole("link", { name: "Quản lý tài khoản" }),
    ).not.toBeInTheDocument();
    expect(adminApiCalled).toBe(false);
  });

  it("hides Account administration nav link and renders 403 view for member accounts", async () => {
    let adminApiCalled = false;
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "member-token",
          expiresIn: 3600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/admin/accounts", () => {
        adminApiCalled = true;
        return HttpResponse.json({ items: [], nextCursor: null });
      }),
    );

    renderAt("/admin/accounts");

    expect(
      await screen.findByRole("heading", { name: "Không có quyền truy cập" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Quay về tài khoản" }),
    ).toHaveAttribute("href", "/account");
    expect(
      screen.queryByRole("link", { name: "Quản lý tài khoản" }),
    ).not.toBeInTheDocument();
    expect(adminApiCalled).toBe(false);
  });

  it("shows Account administration nav link, focuses #page-heading, and sets document.title for admin", async () => {
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "admin-token",
          expiresIn: 3600,
          account: {
            id: "admin-1",
            role: "admin",
            displayName: "Admin Minh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/admin/accounts", () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
    );

    renderAt("/admin/accounts");

    const heading = await screen.findByRole("heading", {
      name: "Quản lý tài khoản",
    });
    expect(heading).toHaveAttribute("id", "page-heading");
    expect(heading).toHaveAttribute("tabindex", "-1");
    await waitFor(() => {
      expect(heading).toHaveFocus();
      expect(document.title).toBe("Quản lý tài khoản · TripMind");
    });

    const navLink = screen.getByRole("link", { name: "Quản lý tài khoản" });
    expect(navLink).toHaveAttribute("href", "/admin/accounts");
  });
});
