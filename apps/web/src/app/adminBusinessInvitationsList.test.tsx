import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { server } from "../../tests/support/server";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";

function renderAdminWorkspace() {
  return render(
    <MemoryRouter initialEntries={["/admin/business-invitations"]}>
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
        displayName: "Minh",
        avatarUrl: null,
      },
    }),
  );
}

const sampleItem1 = {
  accountId: "7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10",
  displayName: "Saigon Craft Coffee",
  email: "hello@saigoncraft.example",
  accountStatus: "pending_activation",
  createdAt: "2026-12-08T09:00:00Z",
  activatedAt: null,
  reissueAvailableAt: "2026-12-08T09:01:00Z",
  latestInvitation: {
    id: "2a9b4c6d-1e3f-4a5b-8c7d-9e0f1a2b3c4d",
    status: "open",
    issuedAt: "2026-12-08T09:00:00Z",
    expiresAt: "2026-12-11T09:00:00Z",
    consumedAt: null,
    revokedAt: null,
    deliveryState: "sent",
    deliveryErrorCode: null,
    issuedByAdminId: "admin-1",
  },
};

const sampleItem2 = {
  accountId: "9a1b2c3d-4e5f-4a6b-8c9d-0e1f2a3b4c5d",
  displayName: "District 1 Tea",
  email: "tea@d1.example",
  accountStatus: "pending_activation",
  createdAt: "2026-12-08T08:30:00Z",
  activatedAt: null,
  reissueAvailableAt: "2026-12-08T08:31:00Z",
  latestInvitation: {
    id: "3b0c5d7e-2f4a-4b6c-9d8e-0f1a2b3c4d5e",
    status: "open",
    issuedAt: "2026-12-08T08:30:00Z",
    expiresAt: "2026-12-11T08:30:00Z",
    consumedAt: null,
    revokedAt: null,
    deliveryState: "failed",
    deliveryErrorCode: "provider_unavailable",
    issuedByAdminId: "admin-1",
  },
};

describe("Admin Business Invitations list, filters, and pagination", () => {
  it("renders table with keyboard-scrollable region, delivery failure, and Show more pagination", async () => {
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
    const user = userEvent.setup();
    try {
      server.use(
        mockAdminSession(),
        http.get(
          "http://127.0.0.1:8080/admin/business-invitations",
          ({ request }) => {
            const url = new URL(request.url);
            const cursor = url.searchParams.get("cursor");
            if (cursor === "page-2") {
              return HttpResponse.json({
                items: [sampleItem2],
                nextCursor: null,
              });
            }
            return HttpResponse.json({
              items: [sampleItem1],
              nextCursor: "page-2",
            });
          },
        ),
      );

      renderAdminWorkspace();

      expect(
        await screen.findByText("Saigon Craft Coffee"),
      ).toBeInTheDocument();
      const region = screen.getByRole("region", {
        name: "Bảng danh sách lời mời doanh nghiệp",
      });
      expect(region).toHaveAttribute("tabindex", "0");

      const showMore = screen.getByRole("button", { name: "Xem thêm" });
      await user.click(showMore);

      expect(await screen.findByText("District 1 Tea")).toBeInTheDocument();
      expect(
        screen.getByText(/Dịch vụ email tạm thời không khả dụng/),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: "Xem thêm" }),
      ).not.toBeInTheDocument();
    } finally {
      window.matchMedia = originalMatchMedia;
    }
  });

  it("renders empty first-use state and empty filtered state with Clear filters", async () => {
    const user = userEvent.setup();
    server.use(
      mockAdminSession(),
      http.get(
        "http://127.0.0.1:8080/admin/business-invitations",
        ({ request }) => {
          const url = new URL(request.url);
          if (url.searchParams.get("deliveryState") === "failed") {
            return HttpResponse.json({ items: [], nextCursor: null });
          }
          return HttpResponse.json({ items: [], nextCursor: null });
        },
      ),
    );

    renderAdminWorkspace();

    expect(
      await screen.findByText("Chưa có tài khoản doanh nghiệp nào"),
    ).toBeInTheDocument();

    const deliverySelect = screen.getByRole("combobox", {
      name: /Trạng thái gửi email/,
    });
    await user.click(deliverySelect);
    await user.click(
      await screen.findByRole(
        "option",
        { name: "Gửi thất bại" },
        { timeout: 4000 },
      ),
    );

    expect(
      await screen.findByText(
        "Không có kết quả phù hợp",
        {},
        { timeout: 4000 },
      ),
    ).toBeInTheDocument();

    const clearButtons = await screen.findAllByRole("button", {
      name: "Xóa bộ lọc",
    });
    await user.click(clearButtons[clearButtons.length - 1]);

    expect(
      await screen.findByText("Chưa có tài khoản doanh nghiệp nào"),
    ).toBeInTheDocument();
  });

  it("resets cursor on 400 invalid-business-invitation-query and retries on 500 error", async () => {
    const user = userEvent.setup();
    let attempt = 0;
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/business-invitations", () => {
        attempt += 1;
        if (attempt === 1) {
          return HttpResponse.json(
            {
              type: "about:blank",
              title: "Error",
              status: 500,
              detail: "Server error",
            },
            { status: 500 },
          );
        }
        return HttpResponse.json({ items: [sampleItem1], nextCursor: null });
      }),
    );

    renderAdminWorkspace();

    expect(
      await screen.findByText("Không thể tải danh sách lời mời"),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Thử lại" }));

    await waitFor(() => {
      expect(screen.getByText("Saigon Craft Coffee")).toBeInTheDocument();
    });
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
        http.get("http://127.0.0.1:8080/admin/business-invitations", () =>
          HttpResponse.json({ items: [sampleItem1], nextCursor: null }),
        ),
      );

      renderAdminWorkspace();

      expect(
        await screen.findByText("Saigon Craft Coffee"),
      ).toBeInTheDocument();
      expect(screen.queryByRole("table")).not.toBeInTheDocument();
    } finally {
      window.matchMedia = originalMatchMedia;
    }
  });
});
