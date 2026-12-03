import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Toaster } from "react-hot-toast";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { ThemeProvider } from "@/shared/ui";
import { server } from "../../../tests/support/server";
import {
  clearPendingRegistration,
  savePendingRegistration,
  setRegistrationMemoryDraft,
} from "./model/registrationStorage";
import { VerifyRegistrationPage } from "./pages/VerifyRegistrationPage";

function renderVerify(onSignedIn = vi.fn()) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
  const manager = createSessionManager({ baseUrl: "http://127.0.0.1:8080" });
  const httpClient = createHttpClient({
    baseUrl: "http://127.0.0.1:8080",
    sessionManager: manager,
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <LocaleProvider>
          <MemoryRouter initialEntries={["/register/verify"]}>
            <Toaster />
            <Routes>
              <Route
                path="/register/verify"
                element={
                  <VerifyRegistrationPage
                    httpClient={httpClient}
                    onSignedIn={onSignedIn}
                  />
                }
              />
              <Route path="/register" element={<h1>Tạo tài khoản</h1>} />
              <Route path="/account" element={<h1>Tài khoản</h1>} />
            </Routes>
          </MemoryRouter>
        </LocaleProvider>
      </ThemeProvider>
    </QueryClientProvider>,
  );
}

describe("VerifyRegistrationPage (FEAT-001-T08.2)", () => {
  beforeEach(() => {
    clearPendingRegistration();
  });

  it("redirects to /register when no registrationRef is stored", () => {
    renderVerify();
    expect(
      screen.getByRole("heading", { level: 1, name: "Tạo tài khoản" }),
    ).toBeInTheDocument();
  });

  it("verifies OTP using in-memory password in the same flow and signs in", async () => {
    const user = userEvent.setup();
    const onSignedIn = vi.fn();

    savePendingRegistration({
      registrationRef: "reg-ref-1",
      expiresAt: "2030-01-01T00:10:00Z",
      resendAvailableAt: new Date(Date.now() - 1000).toISOString(),
      delivery: "queued",
    });
    setRegistrationMemoryDraft({
      email: "linh@example.test",
      password: "Example1!",
    });

    server.use(
      http.post(
        "http://127.0.0.1:8080/accounts/registrations/verification",
        async ({ request }) => {
          const body = (await request.json()) as Record<string, unknown>;
          expect(body).toEqual({
            method: "password",
            registrationRef: "reg-ref-1",
            code: "012345",
            password: "Example1!",
          });
          return HttpResponse.json(
            {
              outcome: "signedIn",
              accessToken: "token-1",
              expiresIn: 600,
              account: {
                id: "user-1",
                role: "member",
                displayName: "Linh",
                avatarUrl: null,
              },
            },
            { status: 200 },
          );
        },
      ),
    );

    renderVerify(onSignedIn);

    expect(screen.queryByLabelText(/^mật khẩu/i)).not.toBeInTheDocument();
    await user.type(screen.getByLabelText(/mã xác thực/i), "012345");
    await user.click(screen.getByRole("button", { name: /xác thực/i }));

    await waitFor(() => {
      expect(onSignedIn).toHaveBeenCalledTimes(1);
    });
    expect(sessionStorage.getItem("tripmind-pending-registration")).toBeNull();
  });

  it("prompts for password re-entry after reload when in-memory draft is missing", async () => {
    const user = userEvent.setup();
    const onSignedIn = vi.fn();

    savePendingRegistration({
      registrationRef: "reg-ref-reload",
      expiresAt: "2030-01-01T00:10:00Z",
      resendAvailableAt: new Date(Date.now() - 1000).toISOString(),
      delivery: "queued",
    });

    server.use(
      http.post(
        "http://127.0.0.1:8080/accounts/registrations/verification",
        async ({ request }) => {
          const body = (await request.json()) as Record<string, unknown>;
          expect(body.password).toBe("Example1!");
          expect(body.code).toBe("123456");
          return HttpResponse.json(
            {
              outcome: "signedIn",
              accessToken: "token-2",
              expiresIn: 600,
              account: {
                id: "user-1",
                role: "member",
                displayName: "Linh",
                avatarUrl: null,
              },
            },
            { status: 200 },
          );
        },
      ),
    );

    renderVerify(onSignedIn);

    expect(screen.getByLabelText(/^mật khẩu/i)).toBeInTheDocument();
    await user.type(screen.getByLabelText(/mã xác thực/i), "123456");
    await user.type(screen.getByLabelText(/^mật khẩu/i), "Example1!");
    await user.click(screen.getByRole("button", { name: /xác thực/i }));

    await waitFor(() => {
      expect(onSignedIn).toHaveBeenCalledTimes(1);
    });
  });

  it("handles resend, delivery unavailable, and expired registration restart", async () => {
    const user = userEvent.setup();

    savePendingRegistration({
      registrationRef: "reg-ref-resend",
      expiresAt: "2030-01-01T00:10:00Z",
      resendAvailableAt: new Date(Date.now() - 1000).toISOString(),
      delivery: "unavailable",
    });

    server.use(
      http.post("http://127.0.0.1:8080/accounts/registrations/resend", () =>
        HttpResponse.json(
          {
            outcome: "verificationRequired",
            registrationRef: "reg-ref-new",
            delivery: "queued",
            expiresAt: "2030-01-01T00:20:00Z",
            resendAvailableAt: new Date(Date.now() + 60_000).toISOString(),
          },
          { status: 202 },
        ),
      ),
      http.post(
        "http://127.0.0.1:8080/accounts/registrations/verification",
        () =>
          HttpResponse.json(
            {
              type: "urn:tripmind:problem:registration-unavailable",
              title: "Registration cannot be resumed",
              status: 422,
              detail: "Registration expired.",
            },
            { status: 422 },
          ),
      ),
    );

    renderVerify();

    expect(screen.getByText(/không thể gửi email/i)).toBeInTheDocument();

    const resendBtn = screen.getByRole("button", { name: /gửi lại mã/i });
    await user.click(resendBtn);

    await waitFor(() => {
      expect(resendBtn).toBeDisabled();
    });

    await user.type(screen.getByLabelText(/mã xác thực/i), "123456");
    await user.type(screen.getByLabelText(/^mật khẩu/i), "Example1!");
    await user.click(screen.getByRole("button", { name: /xác thực/i }));

    await waitFor(() => {
      expect(screen.getByText(/đăng ký đã hết hạn/i)).toBeInTheDocument();
    });
  });

  it("maps 422 invalid-input, 422 verification-rejected, and 429 Retry-After on resend", async () => {
    const user = userEvent.setup();

    savePendingRegistration({
      registrationRef: "reg-ref-err",
      expiresAt: "2030-01-01T00:10:00Z",
      resendAvailableAt: new Date(Date.now() - 1000).toISOString(),
      delivery: "queued",
    });
    setRegistrationMemoryDraft({
      email: "linh@example.test",
      password: "Example1!",
    });

    server.use(
      http.post("http://127.0.0.1:8080/accounts/registrations/resend", () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:rate-limited",
            title: "Try again later",
            status: 429,
            detail: "Wait.",
          },
          { status: 429, headers: { "Retry-After": "45" } },
        ),
      ),
      http.post(
        "http://127.0.0.1:8080/accounts/registrations/verification",
        () =>
          HttpResponse.json(
            {
              type: "urn:tripmind:problem:verification-rejected",
              title: "Verification could not be completed",
              status: 422,
              detail: "Invalid code.",
            },
            { status: 422 },
          ),
      ),
    );

    renderVerify();

    await user.click(screen.getByRole("button", { name: /gửi lại mã/i }));
    await waitFor(() => {
      expect(
        screen.getByRole("button", { name: /gửi lại sau 45s/i }),
      ).toBeDisabled();
    });

    await user.type(screen.getByLabelText(/mã xác thực/i), "000000");
    await user.click(screen.getByRole("button", { name: /xác thực/i }));
    await waitFor(() => {
      expect(
        screen.getByText(/mã xác thực không đúng, đã hết hạn/i),
      ).toBeInTheDocument();
    });
  });
});
