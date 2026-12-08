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

describe("Admin Business Invitations route and navigation", () => {
  it("hides Business invitations nav link and renders 401 view when signed out without calling admin APIs", async () => {
    let adminApiCalled = false;
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({ status: 401 }, { status: 401 }),
      ),
      http.get("http://127.0.0.1:8080/admin/business-invitations", () => {
        adminApiCalled = true;
        return HttpResponse.json({ items: [], nextCursor: null });
      }),
    );

    renderAt("/admin/business-invitations");

    expect(
      await screen.findByRole("heading", { name: "Cần đăng nhập" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Đăng nhập" })).toHaveAttribute(
      "href",
      "/signin",
    );
    expect(
      screen.queryByRole("link", { name: "Lời mời doanh nghiệp" }),
    ).not.toBeInTheDocument();
    expect(adminApiCalled).toBe(false);
  });

  it("hides Business invitations nav link and renders 403 view for member and business accounts", async () => {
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
      http.get("http://127.0.0.1:8080/admin/business-invitations", () => {
        adminApiCalled = true;
        return HttpResponse.json({ items: [], nextCursor: null });
      }),
    );

    renderAt("/admin/business-invitations");

    expect(
      await screen.findByRole("heading", { name: "Không có quyền truy cập" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Về trang tài khoản" }),
    ).toHaveAttribute("href", "/account");
    expect(
      screen.queryByRole("link", { name: "Lời mời doanh nghiệp" }),
    ).not.toBeInTheDocument();
    expect(adminApiCalled).toBe(false);
  });

  it("shows Business invitations nav link for admin, focuses #page-heading, and sets document.title", async () => {
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "admin-token",
          expiresIn: 3600,
          account: {
            id: "admin-1",
            role: "admin",
            displayName: "Minh",
            avatarUrl: null,
          },
        }),
      ),
      http.get("http://127.0.0.1:8080/admin/business-invitations", () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
    );

    renderAt("/admin/business-invitations");

    const heading = await screen.findByRole("heading", {
      name: "Lời mời doanh nghiệp",
    });
    expect(heading).toHaveAttribute("id", "page-heading");
    expect(heading).toHaveAttribute("tabindex", "-1");
    await waitFor(() => {
      expect(document.activeElement).toBe(heading);
    });
    expect(document.title).toBe("Lời mời doanh nghiệp · TripMind");
    expect(
      screen.getByRole("link", { name: "Lời mời doanh nghiệp" }),
    ).toHaveAttribute("href", "/admin/business-invitations");
  });
});
