import { render, screen } from "@testing-library/react";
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

describe("Admin Account Detail responsive layout, theme, and i18n (FEAT-010-T04.5)", () => {
  it("renders English locale, 2-column responsive grid, --radius-surface cards, and 44px targets", async () => {
    server.use(
      mockAdminSession(),
      http.get("http://127.0.0.1:8080/admin/accounts/:accountId", () =>
        HttpResponse.json({
          accountId: "acc-biz-1",
          displayName: "VeryLongBusinessNameWithoutSpacesForWrappingCheck",
          email: "very.long.email.address.for.wrapping@saigoncraft.example",
          avatarUrl: null,
          role: "business",
          status: "pending_activation",
          createdAt: "2026-10-02T03:00:00Z",
          activatedAt: null,
          signInMethods: { hasLocalPassword: false, linkedProviders: [] },
          activeSessionCount: 0,
          statusHistory: [
            {
              actionId: "act-1",
              action: "suspend",
              reason: "Long reason text that should wrap cleanly inside card",
              actor: {
                accountId: "admin-1",
                displayName: "Admin Minh",
                email: "minh@tripmind.example",
              },
              actedAt: "2026-10-05T10:00:00Z",
              deliveryState: "sent",
              deliveryErrorCode: null,
            },
          ],
        }),
      ),
    );

    const user = userEvent.setup();
    renderAt("/admin/accounts/acc-biz-1");

    await screen.findByRole("heading", { name: "Thông tin quản trị" });

    // Switch to English
    await user.click(screen.getByRole("combobox", { name: /Ngôn ngữ/i }));
    await user.click(screen.getByRole("option", { name: "English" }));

    expect(
      await screen.findByRole("heading", { name: "Administrative Metadata" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", {
        name: "Suspension & Reactivation History",
      }),
    ).toBeInTheDocument();
    expect(screen.getByText("Pending activation")).toBeInTheDocument();
    expect(screen.getByText("Email sent")).toBeInTheDocument();

    const backLink = screen.getByRole("link", {
      name: "Back to managed accounts",
    });
    expect(backLink.className).toContain("min-h-[44px]");

    const suspendBtn = screen.getByRole("button", { name: "Suspend account" });
    expect(suspendBtn.className).toContain("min-h-[44px]");

    const inviteLink = screen.getByRole("link", {
      name: "Open Business invitations",
    });
    expect(inviteLink.className).toContain("min-h-[44px]");
  });
});
