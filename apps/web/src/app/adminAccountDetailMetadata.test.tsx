import { render, screen } from "@testing-library/react";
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

function mockAdminSession() {
  return http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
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
  );
}

describe("Admin Account Detail metadata card (FEAT-010-T04.2)", () => {
  it("renders administrative metadata, sign-in methods, activeSessionCount, and never renders private member fields", async () => {
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/accounts/:accountId", () =>
        HttpResponse.json({
          accountId: "acc-member-1",
          displayName: "Linh Tran",
          email: "linh@example.com",
          avatarUrl: null,
          role: "member",
          status: "active",
          createdAt: "2026-10-01T08:00:00Z",
          activatedAt: "2026-10-01T08:05:00Z",
          signInMethods: {
            hasLocalPassword: true,
            linkedProviders: ["google"],
          },
          activeSessionCount: 1,
          statusHistory: [],
          // Unexpected private fields must never be rendered
          interest_tags: ["secret-interest-tag"],
          personalSpendingCapVnd: 1500000,
          password_hash: "argon2-secret-hash",
          provider_subject: "google-sub-999",
        }),
      ),
    );

    renderAt("/admin/accounts/acc-member-1");

    expect(
      await screen.findByRole("heading", { name: "Thông tin quản trị" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Thành viên")).toBeInTheDocument();
    expect(screen.getByText("Đang hoạt động")).toBeInTheDocument();
    expect(screen.getByText("Mật khẩu cục bộ, google")).toBeInTheDocument();
    expect(screen.getByText("1")).toBeInTheDocument();
    expect(screen.queryByText("secret-interest-tag")).not.toBeInTheDocument();
    expect(screen.queryByText("1500000")).not.toBeInTheDocument();
    expect(screen.queryByText("argon2-secret-hash")).not.toBeInTheDocument();
    expect(screen.queryByText("google-sub-999")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "Mở lời mời doanh nghiệp" }),
    ).not.toBeInTheDocument();
  });

  it("renders Open Business invitations link only for pending_activation business accounts", async () => {
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/accounts/:accountId", () =>
        HttpResponse.json({
          accountId: "acc-biz-1",
          displayName: "Saigon Craft",
          email: "hello@saigoncraft.example",
          avatarUrl: null,
          role: "business",
          status: "pending_activation",
          createdAt: "2026-10-02T03:00:00Z",
          activatedAt: null,
          signInMethods: {
            hasLocalPassword: false,
            linkedProviders: [],
          },
          activeSessionCount: 0,
          statusHistory: [],
        }),
      ),
    );

    renderAt("/admin/accounts/acc-biz-1");

    expect(
      await screen.findByRole("heading", { name: "Thông tin quản trị" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Chưa kích hoạt")).toBeInTheDocument();
    expect(screen.getByText("Chưa thiết lập")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Mở lời mời doanh nghiệp" }),
    ).toHaveAttribute("href", "/admin/business-invitations");
  });
});
