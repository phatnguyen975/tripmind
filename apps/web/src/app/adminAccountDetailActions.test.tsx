import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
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

describe("Admin Account Detail suspend and reactivate actions (FEAT-010-T04.4)", () => {
  it("suspends an active member, updates detail from 200 without extra GET, and shows delivery failure warning", async () => {
    let getCount = 0;
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/accounts/:accountId", () => {
        getCount += 1;
        return HttpResponse.json({
          accountId: "acc-member-1",
          displayName: "Linh Tran",
          email: "linh@example.com",
          avatarUrl: null,
          role: "member",
          status: "active",
          createdAt: "2026-10-01T08:00:00Z",
          activatedAt: "2026-10-01T08:05:00Z",
          signInMethods: { hasLocalPassword: true, linkedProviders: [] },
          activeSessionCount: 2,
          statusHistory: [],
        });
      }),
      http.post(
        "http://127.0.0.1:8080/admin/accounts/:accountId/suspension",
        () =>
          HttpResponse.json({
            accountId: "acc-member-1",
            displayName: "Linh Tran",
            email: "linh@example.com",
            avatarUrl: null,
            role: "member",
            status: "suspended",
            createdAt: "2026-10-01T08:00:00Z",
            activatedAt: "2026-10-01T08:05:00Z",
            signInMethods: { hasLocalPassword: true, linkedProviders: [] },
            activeSessionCount: 0,
            statusHistory: [
              {
                actionId: "act-1",
                action: "suspend",
                reason: "Repeated spam",
                actor: {
                  accountId: "admin-1",
                  displayName: "Admin Minh",
                  email: "minh@tripmind.example",
                },
                actedAt: "2026-10-06T10:00:00Z",
                deliveryState: "failed",
                deliveryErrorCode: "smtp_timeout",
              },
            ],
          }),
      ),
    );

    const user = userEvent.setup();
    renderAt("/admin/accounts/acc-member-1");

    const suspendBtn = await screen.findByRole("button", {
      name: "Tạm khóa tài khoản",
    });
    await user.click(suspendBtn);

    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveAttribute("aria-modal", "true");

    const textarea = screen.getByLabelText(/Lý do tạm khóa/i);
    expect(textarea).toHaveFocus();
    await user.type(textarea, "Repeated spam");
    await user.click(screen.getByRole("button", { name: "Xác nhận tạm khóa" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/Đã tạm khóa tài khoản Linh Tran/i);
    expect(alert).toHaveTextContent(/smtp_timeout/);
    expect(getCount).toBe(1);
    expect(
      screen.getByRole("button", { name: "Mở khóa tài khoản" }),
    ).toBeInTheDocument();
  });

  it("recovers from 409 conflict by refreshing detail via GET", async () => {
    let getCount = 0;
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/accounts/:accountId", () => {
        getCount += 1;
        return HttpResponse.json({
          accountId: "acc-member-1",
          displayName: "Linh Tran",
          email: "linh@example.com",
          avatarUrl: null,
          role: "member",
          status: getCount === 1 ? "active" : "suspended",
          createdAt: "2026-10-01T08:00:00Z",
          activatedAt: "2026-10-01T08:05:00Z",
          signInMethods: { hasLocalPassword: true, linkedProviders: [] },
          activeSessionCount: getCount === 1 ? 1 : 0,
          statusHistory: [],
        });
      }),
      http.post(
        "http://127.0.0.1:8080/admin/accounts/:accountId/suspension",
        () =>
          HttpResponse.json(
            {
              type: "urn:tripmind:problem:account-already-suspended",
              title: "Account already suspended",
              status: 409,
              detail: "Already suspended",
            },
            {
              status: 409,
              headers: { "Content-Type": "application/problem+json" },
            },
          ),
      ),
    );

    const user = userEvent.setup();
    renderAt("/admin/accounts/acc-member-1");

    await user.click(
      await screen.findByRole("button", { name: "Tạm khóa tài khoản" }),
    );
    await user.type(screen.getByLabelText(/Lý do tạm khóa/i), "Duplicate");
    await user.click(screen.getByRole("button", { name: "Xác nhận tạm khóa" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/đã bị tạm khóa trước đó/i);
    await waitFor(() => {
      expect(getCount).toBe(2);
      expect(
        screen.getByRole("button", { name: "Mở khóa tài khoản" }),
      ).toBeInTheDocument();
    });
  });

  it("reactivates a suspended pending business account back to pending_activation", async () => {
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/accounts/:accountId", () =>
        HttpResponse.json({
          accountId: "acc-biz-1",
          displayName: "Saigon Craft",
          email: "hello@saigoncraft.example",
          avatarUrl: null,
          role: "business",
          status: "suspended",
          createdAt: "2026-10-02T03:00:00Z",
          activatedAt: null,
          signInMethods: { hasLocalPassword: false, linkedProviders: [] },
          activeSessionCount: 0,
          statusHistory: [],
        }),
      ),
      http.post(
        "http://127.0.0.1:8080/admin/accounts/:accountId/reactivation",
        () =>
          HttpResponse.json({
            accountId: "acc-biz-1",
            displayName: "Saigon Craft",
            email: "hello@saigoncraft.example",
            avatarUrl: null,
            role: "business",
            status: "pending_activation",
            createdAt: "2026-10-02T03:00:00Z",
            activatedAt: null,
            signInMethods: { hasLocalPassword: false, linkedProviders: [] },
            activeSessionCount: 0,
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
                actedAt: "2026-10-07T10:00:00Z",
                deliveryState: "sent",
                deliveryErrorCode: null,
              },
            ],
          }),
      ),
    );

    const user = userEvent.setup();
    renderAt("/admin/accounts/acc-biz-1");

    await user.click(
      await screen.findByRole("button", { name: "Mở khóa tài khoản" }),
    );
    await user.click(screen.getByRole("button", { name: "Xác nhận mở khóa" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/Đã mở khóa tài khoản Saigon Craft/i);
    expect(screen.getByText("Chờ kích hoạt")).toBeInTheDocument();
  });
});
