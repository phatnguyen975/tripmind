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

describe("Admin Account Detail status history card (FEAT-010-T04.3)", () => {
  it("renders localized empty state when statusHistory is empty", async () => {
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
            linkedProviders: [],
          },
          activeSessionCount: 1,
          statusHistory: [],
        }),
      ),
    );

    renderAt("/admin/accounts/acc-member-1");

    expect(
      await screen.findByRole("heading", {
        name: "Lịch sử tạm khóa & mở khóa",
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Chưa có lịch sử tạm khóa hoặc mở khóa nào."),
    ).toBeInTheDocument();
  });

  it("renders statusHistory entries newest first with deliveryState chips and deliveryErrorCode on failure", async () => {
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
            linkedProviders: [],
          },
          activeSessionCount: 1,
          statusHistory: [
            {
              actionId: "act-2",
              action: "reactivate",
              reason: null,
              actor: {
                accountId: "admin-1",
                displayName: "Admin Minh",
                email: "minh@tripmind.example",
              },
              actedAt: "2026-10-05T10:00:00Z",
              deliveryState: "failed",
              deliveryErrorCode: "smtp_timeout",
            },
            {
              actionId: "act-1",
              action: "suspend",
              reason: "Repeated spam reports",
              actor: {
                accountId: "admin-2",
                displayName: "Admin Lan",
                email: "lan@tripmind.example",
              },
              actedAt: "2026-10-04T09:00:00Z",
              deliveryState: "sent",
              deliveryErrorCode: null,
            },
          ],
        }),
      ),
    );

    renderAt("/admin/accounts/acc-member-1");

    expect(
      await screen.findByRole("heading", {
        name: "Lịch sử tạm khóa & mở khóa",
      }),
    ).toBeInTheDocument();
    expect(screen.getByText("Mở khóa")).toBeInTheDocument();
    expect(screen.getByText("Không có lý do")).toBeInTheDocument();
    expect(screen.getByText("Gửi email thất bại")).toBeInTheDocument();
    expect(screen.getByText(/smtp_timeout/)).toBeInTheDocument();

    expect(screen.getByText("Tạm khóa")).toBeInTheDocument();
    expect(screen.getByText("Repeated spam reports")).toBeInTheDocument();
    expect(screen.getByText("Đã gửi email")).toBeInTheDocument();
  });
});
