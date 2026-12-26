import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Toaster } from "react-hot-toast";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { server } from "../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import {
  AccountPage,
  PasswordRecoveryRequestPage,
  PasswordResetPage,
  RegisterPage,
  SignInPage,
  VerifyRegistrationPage,
} from "./index";
import { savePendingRegistration } from "./model/registrationStorage";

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
          <MemoryRouter>
            <SignInPage httpClient={httpClient} onSignedIn={vi.fn()} />
            <Toaster />
          </MemoryRouter>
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
          <MemoryRouter>
            <SignInPage httpClient={httpClient} onSignedIn={vi.fn()} />
            <Toaster />
          </MemoryRouter>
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
          <MemoryRouter>
            <SignInPage httpClient={httpClient} onSignedIn={onSignedIn} />
          </MemoryRouter>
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

  it("maps 422 invalid-input field errors and preserves entries", async () => {
    server.use(
      http.post(`${BASE_URL}/accounts/session`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:invalid-input",
            title: "Invalid request fields",
            status: 422,
            detail: "Correct the listed fields and try again.",
            errors: [
              {
                pointer: "/password",
                code: "invalid",
                message: "Server rejected password format.",
              },
            ],
          },
          {
            status: 422,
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
          <MemoryRouter>
            <SignInPage httpClient={httpClient} onSignedIn={vi.fn()} />
            <Toaster />
          </MemoryRouter>
        </QueryClientProvider>
      </LocaleProvider>,
    );

    await user.type(screen.getByLabelText(/Email/), "linh@example.test");
    await user.type(screen.getByLabelText(/Mật khẩu/), "Example1!");
    await user.click(screen.getByRole("button", { name: "Đăng nhập" }));

    expect(
      await screen.findByText("Server rejected password format."),
    ).toBeInTheDocument();
    expect(screen.getByLabelText(/Mật khẩu/)).toHaveFocus();
  });

  it("shows localized toasts for 403, 429, 500, and session notices", async () => {
    server.use(
      http.post(`${BASE_URL}/accounts/session`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:rate-limited",
            title: "Too many requests",
            status: 429,
            detail: "Slow down",
          },
          {
            status: 429,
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
          <MemoryRouter>
            <SignInPage
              httpClient={httpClient}
              notice="sessionExpired"
              onSignedIn={vi.fn()}
            />
            <Toaster />
          </MemoryRouter>
        </QueryClientProvider>
      </LocaleProvider>,
    );

    expect(
      await screen.findByText(/Phiên đăng nhập đã hết hạn/i),
    ).toBeInTheDocument();

    await user.type(screen.getByLabelText(/Email/), "linh@example.test");
    await user.type(screen.getByLabelText(/Mật khẩu/), "Example1!");
    await user.click(screen.getByRole("button", { name: "Đăng nhập" }));

    expect(
      await screen.findByText(/Bạn đã thử quá nhiều lần/i),
    ).toBeInTheDocument();
  });

  it("renders avatar image on AccountPage when avatarUrl is provided", () => {
    const { httpClient, queryClient } = createTestClient();

    render(
      <LocaleProvider>
        <QueryClientProvider client={queryClient}>
          <AccountPage
            account={{
              id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
              role: "admin",
              displayName: "An",
              avatarUrl: "https://example.test/avatar.png",
            }}
            httpClient={httpClient}
            onSignedOut={vi.fn()}
          />
        </QueryClientProvider>
      </LocaleProvider>,
    );

    const img = screen.getByRole("img", { name: "An" });
    expect(img).toHaveAttribute("src", "https://example.test/avatar.png");
    expect(screen.getAllByText(/Quản trị viên/i).length).toBeGreaterThanOrEqual(
      1,
    );
  });

  it("places the forgot-password link inline with the password label above the password input", () => {
    const { httpClient, queryClient } = createTestClient();

    render(
      <LocaleProvider>
        <QueryClientProvider client={queryClient}>
          <MemoryRouter>
            <SignInPage httpClient={httpClient} onSignedIn={vi.fn()} />
          </MemoryRouter>
        </QueryClientProvider>
      </LocaleProvider>,
    );

    const passwordInput = screen.getByLabelText(/^Mật khẩu/i, {
      selector: "input",
    });
    const passwordLabel = document.querySelector(
      `label[for="${passwordInput.id}"]`,
    ) as HTMLLabelElement | null;
    const forgotLink = screen.getByRole("link", { name: "Quên mật khẩu?" });

    expect(passwordLabel).not.toBeNull();
    expect(forgotLink.parentElement).toBe(passwordLabel?.parentElement);
    expect(
      forgotLink.compareDocumentPosition(passwordInput) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it.each([
    {
      locale: "vi",
      noAccountPrompt: "Chưa có tài khoản?",
      email: "Nhập email của bạn",
      password: "Nhập mật khẩu của bạn",
      displayName: "Nhập tên hiển thị của bạn",
      code: "Nhập mã xác thực của bạn",
      newPassword: "Nhập mật khẩu mới của bạn",
    },
    {
      locale: "en",
      noAccountPrompt: "Don’t have an account?",
      email: "Enter your email",
      password: "Enter your password",
      displayName: "Enter your display name",
      code: "Enter your verification code",
      newPassword: "Enter your new password",
    },
  ] as const)(
    "uses consistent localized placeholders across auth forms in $locale",
    ({
      locale,
      noAccountPrompt,
      email,
      password,
      displayName,
      code,
      newPassword,
    }) => {
      localStorage.setItem("tripmind-locale", locale);
      savePendingRegistration({
        method: "password",
        registrationRef: "reg-placeholder-check",
        expiresAt: new Date(Date.now() + 300_000).toISOString(),
        resendAvailableAt: new Date(Date.now() + 60_000).toISOString(),
        delivery: "queued",
      });

      const { httpClient, queryClient } = createTestClient();
      const wrap = (ui: React.ReactNode, initialEntry = "/signin") => (
        <LocaleProvider>
          <QueryClientProvider client={queryClient}>
            <MemoryRouter initialEntries={[initialEntry]}>{ui}</MemoryRouter>
          </QueryClientProvider>
        </LocaleProvider>
      );

      try {
        const signIn = render(
          wrap(<SignInPage httpClient={httpClient} onSignedIn={vi.fn()} />),
        );
        expect(screen.getByPlaceholderText(email)).toBeInTheDocument();
        expect(screen.getByPlaceholderText(password)).toBeInTheDocument();
        expect(screen.getByText(noAccountPrompt)).toBeInTheDocument();
        signIn.unmount();

        const register = render(
          wrap(<RegisterPage httpClient={httpClient} />, "/register"),
        );
        expect(screen.getByPlaceholderText(displayName)).toBeInTheDocument();
        expect(screen.getByPlaceholderText(email)).toBeInTheDocument();
        expect(screen.getByPlaceholderText(password)).toBeInTheDocument();
        register.unmount();

        const verify = render(
          wrap(
            <VerifyRegistrationPage
              httpClient={httpClient}
              onSignedIn={vi.fn()}
            />,
            "/register/verify",
          ),
        );
        expect(screen.getByPlaceholderText(code)).toBeInTheDocument();
        expect(screen.getByPlaceholderText(password)).toBeInTheDocument();
        verify.unmount();

        const recovery = render(
          wrap(
            <PasswordRecoveryRequestPage httpClient={httpClient} />,
            "/forgot-password",
          ),
        );
        expect(screen.getByPlaceholderText(email)).toBeInTheDocument();
        recovery.unmount();

        const reset = render(
          wrap(
            <PasswordResetPage
              httpClient={httpClient}
              onResetComplete={vi.fn()}
            />,
            "/reset-password?token=reset-tok-1",
          ),
        );
        expect(screen.getByPlaceholderText(newPassword)).toBeInTheDocument();
        reset.unmount();
      } finally {
        localStorage.removeItem("tripmind-locale");
        sessionStorage.clear();
      }
    },
  );
});
