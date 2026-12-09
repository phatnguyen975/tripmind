import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { server } from "../../tests/support/server";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";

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

function renderAtDesktop() {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: true,
    media: query,
    onchange: null,
    addListener: vi.fn(),
    removeListener: vi.fn(),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    dispatchEvent: vi.fn(),
  }));

  return render(
    <MemoryRouter initialEntries={["/admin/accounts"]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const LINH = {
  accountId: "9d4e2f10-3a8b-4c6d-8e1f-2b5a7c9d0e11",
  displayName: "Linh Tran",
  email: "linh@example.com",
  avatarUrl: null,
  role: "member" as const,
  status: "active" as const,
  createdAt: "2026-12-01T08:00:00Z",
  activatedAt: "2026-12-01T08:05:00Z",
};

const NAM_LE = {
  accountId: "2a1b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
  displayName: "Nam Le",
  email: "nam@example.com",
  avatarUrl: null,
  role: "member" as const,
  status: "suspended" as const,
  createdAt: "2026-12-02T10:00:00Z",
  activatedAt: "2026-12-02T10:10:00Z",
};

describe("Admin Accounts suspend and reactivate modals", () => {
  it("opens accessible suspend dialog, validates required reason, and restores focus on Escape", async () => {
    const user = userEvent.setup();
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/accounts", () =>
        HttpResponse.json({ items: [LINH], nextCursor: null }),
      ),
    );

    renderAtDesktop();
    const suspendBtn = await screen.findByRole("button", { name: "Tạm khóa" });
    await user.click(suspendBtn);

    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveAttribute("aria-modal", "true");

    const textarea = screen.getByLabelText(/Lý do tạm khóa/);
    expect(textarea).toHaveFocus();

    await user.click(screen.getByRole("button", { name: "Xác nhận tạm khóa" }));
    expect(textarea).toHaveAttribute("aria-invalid", "true");
    expect(
      screen.getByText("Vui lòng nhập lý do tạm khóa."),
    ).toBeInTheDocument();

    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    expect(suspendBtn).toHaveFocus();
  });

  it("suspends account, updates row from 200 response, and surfaces deliveryState failed warning", async () => {
    const user = userEvent.setup();
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/accounts", () =>
        HttpResponse.json({ items: [LINH], nextCursor: null }),
      ),
      http.post(
        `http://127.0.0.1:8080/admin/accounts/${LINH.accountId}/suspension`,
        () =>
          HttpResponse.json({
            ...LINH,
            status: "suspended",
            signInMethods: { hasLocalPassword: true, linkedProviders: [] },
            activeSessionCount: 0,
            statusHistory: [
              {
                actionId: "act-1",
                action: "suspend",
                reason: "Spam",
                actor: {
                  accountId: "admin-1",
                  displayName: "Admin Minh",
                  email: "minh@tripmind.example",
                },
                actedAt: "2026-12-09T02:00:00Z",
                deliveryState: "failed",
                deliveryErrorCode: "provider_unavailable",
              },
            ],
          }),
      ),
    );

    renderAtDesktop();
    await user.click(await screen.findByRole("button", { name: "Tạm khóa" }));
    await user.type(screen.getByLabelText(/Lý do tạm khóa/), "Spam");
    await user.click(screen.getByRole("button", { name: "Xác nhận tạm khóa" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Đã tạm khóa tài khoản Linh Tran.");
    expect(alert).toHaveTextContent("provider_unavailable");
    expect(screen.getByRole("button", { name: "Mở khóa" })).toBeInTheDocument();
  });

  it("reactivates suspended account with optional blank reason and updates row", async () => {
    const user = userEvent.setup();
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/accounts", () =>
        HttpResponse.json({ items: [NAM_LE], nextCursor: null }),
      ),
      http.post(
        `http://127.0.0.1:8080/admin/accounts/${NAM_LE.accountId}/reactivation`,
        () =>
          HttpResponse.json({
            ...NAM_LE,
            status: "active",
            signInMethods: { hasLocalPassword: true, linkedProviders: [] },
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
                actedAt: "2026-12-09T03:00:00Z",
                deliveryState: "sent",
                deliveryErrorCode: null,
              },
            ],
          }),
      ),
    );

    renderAtDesktop();
    await user.click(await screen.findByRole("button", { name: "Mở khóa" }));
    await user.click(screen.getByRole("button", { name: "Xác nhận mở khóa" }));

    expect(
      await screen.findByText("Đã mở khóa tài khoản Nam Le."),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Tạm khóa" }),
    ).toBeInTheDocument();
  });

  it("handles 409 conflict by refreshing the affected row from GET /admin/accounts/:accountId", async () => {
    const user = userEvent.setup();
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/accounts", () =>
        HttpResponse.json({ items: [LINH], nextCursor: null }),
      ),
      http.post(
        `http://127.0.0.1:8080/admin/accounts/${LINH.accountId}/suspension`,
        () =>
          HttpResponse.json(
            {
              type: "urn:tripmind:problem:account-already-suspended",
              title: "Conflict",
              status: 409,
              detail: "Already suspended",
            },
            { status: 409 },
          ),
      ),
      http.get(`http://127.0.0.1:8080/admin/accounts/${LINH.accountId}`, () =>
        HttpResponse.json({
          ...LINH,
          status: "suspended",
          signInMethods: { hasLocalPassword: true, linkedProviders: [] },
          activeSessionCount: 0,
          statusHistory: [],
        }),
      ),
    );

    renderAtDesktop();
    await user.click(await screen.findByRole("button", { name: "Tạm khóa" }));
    await user.type(screen.getByLabelText(/Lý do tạm khóa/), "Spam");
    await user.click(screen.getByRole("button", { name: "Xác nhận tạm khóa" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(
      "Tài khoản này đã bị tạm khóa trước đó. Đã cập nhật lại trạng thái mới nhất.",
    );
    expect(
      await screen.findByRole("button", { name: "Mở khóa" }),
    ).toBeInTheDocument();
  });
});
