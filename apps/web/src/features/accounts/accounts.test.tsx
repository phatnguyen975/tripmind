import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Toaster } from "react-hot-toast";
import { describe, expect, it, vi } from "vitest";
import { server } from "../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { AccountPage, SignInPage } from "./index";

const BASE_URL = "http://127.0.0.1:8080";

function createTestClient() {
  const sessionManager = createSessionManager({ baseUrl: BASE_URL });
  const httpClient = createHttpClient({ baseUrl: BASE_URL, sessionManager });
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return { httpClient, queryClient };
}

describe("Accounts Sign-In and Account destination", () => {
  it("validates fields client-side and focuses the first invalid field", async () => {
    const { httpClient, queryClient } = createTestClient();
    const user = userEvent.setup();

    render(
      <LocaleProvider>
        <QueryClientProvider client={queryClient}>
          <SignInPage httpClient={httpClient} onSignedIn={vi.fn()} />
          <Toaster />
        </QueryClientProvider>
      </LocaleProvider>,
    );

    await user.click(screen.getByRole("button", { name: "Đăng nhập" }));

    const emailInput = screen.getByLabelText(/Email/);
    expect(emailInput).toHaveAttribute("aria-invalid", "true");
    expect(emailInput).toHaveFocus();
  });

  it("preserves entries and shows generic error on 401 sign-in-rejected", async () => {
    server.use(
      http.post(`${BASE_URL}/accounts/session`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:sign-in-rejected",
            title: "Sign-in could not be completed",
            status: 401,
            detail:
              "Check your credentials or use password recovery if available.",
          },
          {
            status: 401,
            headers: { "Content-Type": "application/problem+json" },
          },
        ),
      ),
    );

    const { httpClient, queryClient } = createTestClient();
    const user = userEvent.setup();

    render(
      <LocaleProvider>
        <QueryClientProvider client={queryClient}>
          <SignInPage httpClient={httpClient} onSignedIn={vi.fn()} />
          <Toaster />
        </QueryClientProvider>
      </LocaleProvider>,
    );

    const emailInput = screen.getByLabelText(/Email/);
    const passwordInput = screen.getByLabelText(/Mật khẩu/);

    await user.type(emailInput, "linh@example.test");
    await user.type(passwordInput, "WrongPass1!");
    await user.click(screen.getByRole("button", { name: "Đăng nhập" }));

    expect(
      await screen.findByText(/Không thể đăng nhập|Check your credentials/i),
    ).toBeInTheDocument();
    expect(emailInput).toHaveValue("linh@example.test");
    expect(passwordInput).toHaveValue("WrongPass1!");
  });

  it("signs in and invokes onSignedIn with session payload", async () => {
    const payload = {
      outcome: "signedIn" as const,
      accessToken: "access-123",
      expiresIn: 600,
      account: {
        id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
        role: "member" as const,
        displayName: "Linh",
        avatarUrl: null,
      },
    };

    server.use(
      http.post(`${BASE_URL}/accounts/session`, () =>
        HttpResponse.json(payload),
      ),
    );

    const { httpClient, queryClient } = createTestClient();
    const onSignedIn = vi.fn();
    const user = userEvent.setup();

    render(
      <LocaleProvider>
        <QueryClientProvider client={queryClient}>
          <SignInPage httpClient={httpClient} onSignedIn={onSignedIn} />
        </QueryClientProvider>
      </LocaleProvider>,
    );

    await user.type(screen.getByLabelText(/Email/), "linh@example.test");
    await user.type(screen.getByLabelText(/Mật khẩu/), "Example1!");
    await user.click(screen.getByRole("button", { name: "Đăng nhập" }));

    await waitFor(() => {
      expect(onSignedIn).toHaveBeenCalledWith(payload);
    });
  });

  it("renders AccountPage tabs and triggers sign-out", async () => {
    server.use(
      http.delete(
        `${BASE_URL}/accounts/session`,
        () => new HttpResponse(null, { status: 204 }),
      ),
    );

    const { httpClient, queryClient } = createTestClient();
    const onSignedOut = vi.fn();
    const user = userEvent.setup();

    render(
      <LocaleProvider>
        <QueryClientProvider client={queryClient}>
          <AccountPage
            account={{
              id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
              role: "member",
              displayName: "Linh",
              avatarUrl: null,
            }}
            httpClient={httpClient}
            onSignedOut={onSignedOut}
          />
        </QueryClientProvider>
      </LocaleProvider>,
    );

    expect(screen.getByRole("tablist")).toBeInTheDocument();
    expect(
      screen.getByRole("tab", { name: /Thông tin tài khoản/i }),
    ).toHaveAttribute("aria-selected", "true");
    expect(screen.getAllByText("Linh").length).toBeGreaterThanOrEqual(1);
    expect(screen.getAllByText(/Thành viên/i).length).toBeGreaterThanOrEqual(1);

    await user.click(screen.getByRole("button", { name: "Đăng xuất" }));

    await waitFor(() => {
      expect(onSignedOut).toHaveBeenCalledTimes(1);
    });
  });
});
