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

const sampleMemberDetail = {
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
};

describe("Admin Account Detail route and shell (FEAT-010-T04.1)", () => {
  it("renders 401 view when signed out without calling admin detail API", async () => {
    let detailCalled = false;
    server.use(
      http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
        HttpResponse.json({ status: 401 }, { status: 401 }),
      ),
      http.get("http://127.0.0.1:8080/admin/accounts/:accountId", () => {
        detailCalled = true;
        return HttpResponse.json(sampleMemberDetail);
      }),
    );

    renderAt("/admin/accounts/acc-member-1");

    expect(
      await screen.findByRole("heading", { name: "Yêu cầu đăng nhập" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Đăng nhập" })).toHaveAttribute(
      "href",
      "/signin",
    );
    expect(detailCalled).toBe(false);
  });

  it("renders 403 view for non-admin accounts without calling admin detail API", async () => {
    let detailCalled = false;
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
      http.get("http://127.0.0.1:8080/admin/accounts/:accountId", () => {
        detailCalled = true;
        return HttpResponse.json(sampleMemberDetail);
      }),
    );

    renderAt("/admin/accounts/acc-member-1");

    expect(
      await screen.findByRole("heading", { name: "Không có quyền truy cập" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Quay về tài khoản" }),
    ).toHaveAttribute("href", "/account");
    expect(detailCalled).toBe(false);
  });

  it("renders 404 managed-account-not-found state view with back link to /admin/accounts", async () => {
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/accounts/:accountId", () =>
        HttpResponse.json(
          {
            type: "https://tripmind.example/problems/managed-account-not-found",
            title: "Managed account not found",
            status: 404,
            code: "managed-account-not-found",
          },
          { status: 404 },
        ),
      ),
    );

    renderAt("/admin/accounts/nonexistent-id");

    expect(
      await screen.findByRole("heading", { name: "Không tìm thấy tài khoản" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Quay lại danh sách tài khoản" }),
    ).toHaveAttribute("href", "/admin/accounts");
  });

  it("loads detail with URL-encoded accountId, focuses #page-heading, sets document.title, and supports retry on error", async () => {
    let attempts = 0;
    let requestedPath = "";
    server.use(
      mockAdminSession(),
      http.get(
        "http://127.0.0.1:8080/admin/accounts/:accountId",
        ({ request }) => {
          attempts += 1;
          requestedPath = new URL(request.url).pathname;
          if (attempts === 1) {
            return HttpResponse.json(
              { status: 500, title: "Server Error" },
              { status: 500 },
            );
          }
          return HttpResponse.json(sampleMemberDetail);
        },
      ),
    );

    const user = userEvent.setup();
    renderAt("/admin/accounts/acc%201");

    const retryButton = await screen.findByRole("button", { name: "Thử lại" });
    expect(requestedPath).toBe("/admin/accounts/acc%201");
    await user.click(retryButton);

    const heading = await screen.findByRole("heading", { name: "Linh Tran" });
    expect(heading).toHaveAttribute("id", "page-heading");
    expect(heading).toHaveAttribute("tabindex", "-1");
    await waitFor(() => {
      expect(heading).toHaveFocus();
      expect(document.title).toBe("Linh Tran · Quản lý tài khoản · TripMind");
    });

    const backLink = screen.getByRole("link", {
      name: "Quay lại danh sách tài khoản",
    });
    expect(backLink).toHaveAttribute("href", "/admin/accounts");
  });
});
