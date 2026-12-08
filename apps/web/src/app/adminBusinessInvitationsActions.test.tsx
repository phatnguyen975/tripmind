import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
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

const pendingOpenItem = {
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

describe("Admin Business Invitations modals and actions", () => {
  it("validates Invite business modal, handles 409 conflict, and shows 201 sent/failed banners", async () => {
    const user = userEvent.setup();
    let createCount = 0;
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/business-invitations", () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
      http.post(
        "http://127.0.0.1:8080/admin/business-invitations",
        async () => {
          createCount += 1;
          if (createCount === 1) {
            return HttpResponse.json(
              {
                type: "urn:tripmind:problem:email-already-in-use",
                title: "Conflict",
                status: 409,
                detail: "Already used",
              },
              { status: 409 },
            );
          }
          return HttpResponse.json(
            {
              ...pendingOpenItem,
              latestInvitation: {
                ...pendingOpenItem.latestInvitation,
                deliveryState: "failed",
                deliveryErrorCode: "provider_unavailable",
              },
            },
            { status: 201 },
          );
        },
      ),
    );

    renderAdminWorkspace();

    const inviteBtn = await screen.findByRole("button", {
      name: "Mời doanh nghiệp",
    });
    await user.click(inviteBtn);

    const dialog = await screen.findByRole("dialog", {
      name: "Mời doanh nghiệp",
    });
    expect(dialog).toHaveAttribute("aria-modal", "true");

    // Submit empty -> focuses first invalid field
    await user.click(screen.getByRole("button", { name: "Tạo & gửi lời mời" }));
    const nameInput = screen.getByLabelText(/Tên hiển thị/);
    expect(nameInput).toHaveAttribute("aria-invalid", "true");
    expect(document.activeElement).toBe(nameInput);

    // Fill valid data -> 409 email-already-in-use
    await user.type(nameInput, "Saigon Craft Coffee");
    await user.type(
      screen.getByLabelText(/Email doanh nghiệp/),
      "hello@saigoncraft.example",
    );
    await user.click(screen.getByRole("button", { name: "Tạo & gửi lời mời" }));

    expect(
      await screen.findByText(
        "Email này đã được sử dụng bởi một tài khoản TripMind khác.",
      ),
    ).toBeInTheDocument();

    // Retry -> 201 with deliveryState: failed
    await user.click(screen.getByRole("button", { name: "Tạo & gửi lời mời" }));

    expect(await screen.findByText(/gửi email thất bại/i)).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    expect(document.activeElement).toBe(inviteBtn);
  });

  it("confirms revocation in modal and handles 429 rate limit on reissue", async () => {
    const user = userEvent.setup();
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/business-invitations", () =>
        HttpResponse.json({ items: [pendingOpenItem], nextCursor: null }),
      ),
      http.post(
        "http://127.0.0.1:8080/admin/business-invitations/7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10/reissue",
        () =>
          HttpResponse.json(
            {
              type: "urn:tripmind:problem:reissue-rate-limited",
              title: "Rate limited",
              status: 429,
              detail: "Wait",
              retryAvailableAt: "2026-12-08T09:01:00Z",
            },
            { status: 429, headers: { "Retry-After": "45" } },
          ),
      ),
      http.post(
        "http://127.0.0.1:8080/admin/business-invitations/7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10/revocation",
        () =>
          HttpResponse.json({
            ...pendingOpenItem,
            latestInvitation: {
              ...pendingOpenItem.latestInvitation,
              status: "revoked",
              revokedAt: "2026-12-08T09:03:00Z",
            },
          }),
      ),
    );

    renderAdminWorkspace();

    expect(await screen.findByText("Saigon Craft Coffee")).toBeInTheDocument();

    // Reissue -> 429
    await user.click(screen.getByRole("button", { name: "Gửi lại" }));
    expect(
      await screen.findByText(/vượt giới hạn 24 giờ/i),
    ).toBeInTheDocument();

    // Revoke -> confirmation dialog -> 200
    await user.click(screen.getByRole("button", { name: "Thu hồi" }));
    expect(
      await screen.findByRole("dialog", { name: "Xác nhận thu hồi lời mời" }),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Xác nhận thu hồi" }));
    expect(
      await screen.findByText(
        /Đã thu hồi lời mời đang mở của Saigon Craft Coffee/,
      ),
    ).toBeInTheDocument();
  });
});
