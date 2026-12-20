import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { AppRoutes } from "@/app/App";
import {
  SessionContext,
  type SessionContextValue,
} from "@/app/providers/SessionContext";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { ThemeProvider } from "@/shared/ui";

const adminAccount: SessionAccount = {
  id: "11111111-1111-4111-8111-111111111111",
  email: "admin@example.com",
  displayName: "Admin An",
  role: "admin",
  avatarUrl: null,
};

function renderWithSession(
  status: "unauthenticated" | "authenticated",
  account: SessionAccount | null,
  initialEntry: string,
) {
  window.localStorage.removeItem("tripmind.locale");
  const mockClient = {
    request: vi.fn().mockResolvedValue({ items: [], nextCursor: null }),
  } as unknown as HttpClient;

  return render(
    <ThemeProvider>
      <LocaleProvider>
        {/* The shell's footer reads the backend revision with a query. */}
        <QueryClientProvider client={new QueryClient()}>
          <SessionContext.Provider
            value={
              {
                status,
                account,
                notice: null,
                sessionVersion: 1,
                httpClient: mockClient,
                signOutLocal: vi.fn(),
                isCurrentSession: () => true,
              } as unknown as SessionContextValue
            }
          >
            <MemoryRouter initialEntries={[initialEntry]}>
              <AppRoutes />
            </MemoryRouter>
          </SessionContext.Provider>
        </QueryClientProvider>
      </LocaleProvider>
    </ThemeProvider>,
  );
}

describe("AdminMemberReportsRoute", () => {
  it("renders inline sign-in gate on /admin/member-reports when signed out", async () => {
    renderWithSession("unauthenticated", null, "/admin/member-reports");

    expect(
      await screen.findByRole("heading", { name: "Vui lòng đăng nhập" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "Báo cáo thành viên" }),
    ).not.toBeInTheDocument();
  });

  it("shows Member reports nav link only for authenticated admin accounts", async () => {
    renderWithSession("authenticated", adminAccount, "/admin/member-reports");

    expect(
      await screen.findByRole("link", { name: "Báo cáo thành viên" }),
    ).toHaveAttribute("href", "/admin/member-reports");
  });
});
