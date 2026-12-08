import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { SessionProvider } from "@/app/providers/SessionProvider";
import { LocaleProvider } from "@/shared/i18n";
import { ThemeProvider } from "@/shared/ui";
import { server } from "../../tests/support/server";

const BASE_URL = "http://127.0.0.1:8080";

describe("BusinessInvitationActivateRoute", () => {
  it("replaces an existing member session with the activated business session on /account", async () => {
    server.use(
      http.post(`${BASE_URL}/accounts/session/renewal`, () => {
        return HttpResponse.json({
          outcome: "signedIn",
          accessToken: "member-token",
          expiresIn: 600,
          account: {
            id: "member-1",
            role: "member",
            displayName: "Linh",
            email: "linh@example.test",
            avatarUrl: null,
          },
        });
      }),
      http.post(`${BASE_URL}/business-invitations/preview`, () => {
        return HttpResponse.json({
          displayName: "Saigon Craft Coffee",
          email: "hello@saigoncraft.example",
          expiresAt: "2026-12-11T09:00:00Z",
        });
      }),
      http.post(`${BASE_URL}/business-invitations/activation`, () => {
        return HttpResponse.json({
          outcome: "signedIn",
          accessToken: "business-token",
          expiresIn: 600,
          account: {
            id: "biz-1",
            role: "business",
            displayName: "Saigon Craft Coffee",
            email: "hello@saigoncraft.example",
            avatarUrl: "https://media.example.test/avatars/biz-1.png",
          },
        });
      }),
    );

    const queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
        mutations: { retry: false },
      },
    });

    render(
      <QueryClientProvider client={queryClient}>
        <ThemeProvider>
          <LocaleProvider>
            <SessionProvider>
              <MemoryRouter
                initialEntries={[
                  "/business-invitations/activate?token=live-token-123",
                ]}
              >
                <AppRoutes />
              </MemoryRouter>
            </SessionProvider>
          </LocaleProvider>
        </ThemeProvider>
      </QueryClientProvider>,
    );

    expect(await screen.findByText("Saigon Craft Coffee")).toBeInTheDocument();

    await userEvent.type(screen.getByLabelText(/^Mật khẩu/i), "Craft#2026!");
    await userEvent.click(
      screen.getByRole("button", { name: /Kích hoạt tài khoản doanh nghiệp/i }),
    );

    await waitFor(() => {
      expect(
        screen.getByText(/Tài khoản doanh nghiệp của bạn đã được kích hoạt/i),
      ).toBeInTheDocument();
    });

    expect(
      screen.queryByRole("tab", { name: /Sở thích/i }),
    ).not.toBeInTheDocument();
  });
});
