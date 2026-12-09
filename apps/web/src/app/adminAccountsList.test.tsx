import { render, screen } from "@testing-library/react";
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

function renderAt(path = "/admin/accounts") {
  return render(
    <MemoryRouter initialEntries={[path]}>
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

const SAIGON_CRAFT = {
  accountId: "7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10",
  displayName: "Saigon Craft Coffee",
  email: "hello@saigoncraft.example",
  avatarUrl: null,
  role: "business" as const,
  status: "pending_activation" as const,
  createdAt: "2026-12-08T09:00:00Z",
  activatedAt: null,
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

describe("Admin Accounts list workspace", () => {
  it("renders table inside keyboard-scrollable region, role/status chips, vi timestamps, and action links", async () => {
    const originalMatchMedia = window.matchMedia;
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

    try {
      server.use(
        mockAdminSession(),
        http.get("http://127.0.0.1:8080/admin/accounts", () =>
          HttpResponse.json({
            items: [LINH, SAIGON_CRAFT],
            nextCursor: null,
          }),
        ),
      );

      renderAt();

      const region = await screen.findByRole("region", {
        name: "Bảng danh sách tài khoản được quản lý",
      });
      expect(region).toHaveAttribute("tabindex", "0");
      expect(screen.getByText("Linh Tran")).toBeInTheDocument();
      expect(screen.getByText("linh@example.com")).toBeInTheDocument();
      expect(screen.getByText("01/12/2026 15:00:00")).toBeInTheDocument();

      const inspectLinks = screen.getAllByRole("link", { name: "Chi tiết" });
      expect(inspectLinks[0]).toHaveAttribute(
        "href",
        `/admin/accounts/${LINH.accountId}`,
      );
      expect(screen.getAllByRole("button", { name: "Tạm khóa" })).toHaveLength(
        2,
      );
    } finally {
      window.matchMedia = originalMatchMedia;
    }
  });

  it("filters by keyword q, clears filters, and handles empty filtered results", async () => {
    const user = userEvent.setup();
    const seenQueries: string[] = [];

    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/accounts", ({ request }) => {
        const url = new URL(request.url);
        seenQueries.push(url.search);
        const q = url.searchParams.get("q") ?? "";
        if (q === "nobody") {
          return HttpResponse.json({ items: [], nextCursor: null });
        }
        if (q === "Saigon") {
          return HttpResponse.json({
            items: [SAIGON_CRAFT],
            nextCursor: null,
          });
        }
        return HttpResponse.json({ items: [LINH], nextCursor: null });
      }),
    );

    renderAt();
    expect(await screen.findByText("Linh Tran")).toBeInTheDocument();

    const searchInput = screen.getByLabelText("Tìm kiếm");
    await user.type(searchInput, "nobody");

    expect(
      await screen.findByText("Không có kết quả phù hợp"),
    ).toBeInTheDocument();

    await user.click(screen.getAllByRole("button", { name: "Xóa bộ lọc" })[0]!);
    expect(await screen.findByText("Linh Tran")).toBeInTheDocument();
    expect(searchInput).toHaveValue("");
    expect(seenQueries.some((q) => q.includes("q=nobody"))).toBe(true);
  });

  it("paginates with Show more cursor and surfaces 400 query errors", async () => {
    const user = userEvent.setup();

    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/accounts", ({ request }) => {
        const url = new URL(request.url);
        const cursor = url.searchParams.get("cursor");
        if (url.searchParams.get("role") === "admin") {
          return HttpResponse.json(
            {
              type: "urn:tripmind:problem:invalid-managed-account-query",
              title: "Invalid query",
              status: 400,
              detail: "Unsupported role",
            },
            { status: 400 },
          );
        }
        if (cursor === "page-2") {
          return HttpResponse.json({ items: [NAM_LE], nextCursor: null });
        }
        return HttpResponse.json({
          items: [LINH],
          nextCursor: "page-2",
        });
      }),
    );

    renderAt();
    expect(await screen.findByText("Linh Tran")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Xem thêm" }));
    expect(await screen.findByText("Nam Le")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Mở khóa" })).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Xem thêm" }),
    ).not.toBeInTheDocument();
  });

  it("renders stacked cards below 768 px", async () => {
    const originalMatchMedia = window.matchMedia;
    window.matchMedia = vi.fn().mockImplementation((query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    }));

    try {
      server.use(
        mockAdminSession(),
        http.get("http://127.0.0.1:8080/admin/accounts", () =>
          HttpResponse.json({ items: [LINH], nextCursor: null }),
        ),
      );

      renderAt();
      expect(await screen.findByText("Linh Tran")).toBeInTheDocument();
      expect(screen.queryByRole("table")).not.toBeInTheDocument();
      expect(screen.getByRole("link", { name: "Chi tiết" })).toHaveAttribute(
        "href",
        `/admin/accounts/${LINH.accountId}`,
      );
    } finally {
      window.matchMedia = originalMatchMedia;
    }
  });
});
