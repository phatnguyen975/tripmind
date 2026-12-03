import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { Toaster } from "react-hot-toast";
import { beforeEach, describe, expect, it } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { ThemeProvider } from "@/shared/ui";
import { server } from "../../../tests/support/server";
import { RegisterPage } from "./pages/RegisterPage";

function renderRegister() {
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
          <MemoryRouter initialEntries={["/register"]}>
            <Toaster />
            <Routes>
              <Route
                path="/register"
                element={<RegisterPage httpClient={httpClient} />}
              />
              <Route
                path="/register/verify"
                element={<h1>Xác thực email</h1>}
              />
              <Route path="/signin" element={<h1>Đăng nhập</h1>} />
            </Routes>
          </MemoryRouter>
        </LocaleProvider>
      </ThemeProvider>
    </QueryClientProvider>,
  );
}

describe("RegisterPage (FEAT-001-T08.1)", () => {
  beforeEach(() => {
    sessionStorage.clear();
  });

  it("validates required fields and BR-002 password policy client-side and focuses first invalid field", async () => {
    const user = userEvent.setup();
    renderRegister();

    expect(screen.getByText(/ít nhất 8 ký tự/i)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /tạo tài khoản/i }));

    await waitFor(() => {
      expect(screen.getByLabelText(/tên hiển thị/i)).toHaveFocus();
    });

    await user.type(screen.getByLabelText(/tên hiển thị/i), "Linh");
    await user.type(screen.getByLabelText(/email/i), "linh@example.test");
    await user.type(screen.getByLabelText(/^mật khẩu/i), "Abcd1234");
    await user.click(screen.getByRole("button", { name: /tạo tài khoản/i }));

    await waitFor(() => {
      expect(screen.getByLabelText(/^mật khẩu/i)).toHaveFocus();
    });
  });

  it("submits valid registration, stores only registrationRef in sessionStorage, and navigates to /register/verify", async () => {
    const user = userEvent.setup();

    server.use(
      http.post("http://127.0.0.1:8080/accounts/registrations", () =>
        HttpResponse.json(
          {
            outcome: "verificationRequired",
            registrationRef: "reg-ref-123",
            delivery: "queued",
            expiresAt: "2030-01-01T00:10:00Z",
            resendAvailableAt: "2030-01-01T00:01:00Z",
          },
          { status: 202 },
        ),
      ),
    );

    renderRegister();

    await user.type(screen.getByLabelText(/tên hiển thị/i), "Linh");
    await user.type(screen.getByLabelText(/email/i), "linh@example.test");
    await user.type(screen.getByLabelText(/^mật khẩu/i), "Example1!");
    await user.click(screen.getByRole("button", { name: /tạo tài khoản/i }));

    await waitFor(() => {
      expect(
        screen.getByRole("heading", { level: 1, name: "Xác thực email" }),
      ).toBeInTheDocument();
    });

    const stored = sessionStorage.getItem("tripmind-pending-registration");
    expect(stored).toContain("reg-ref-123");
    expect(stored).not.toContain("Example1!");
    expect(stored).not.toContain("linh@example.test");
  });

  it("displays toast error on 409 registration-unavailable while preserving entered inputs", async () => {
    const user = userEvent.setup();

    server.use(
      http.post("http://127.0.0.1:8080/accounts/registrations", () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:registration-unavailable",
            title: "Registration is unavailable for this address",
            status: 409,
            detail:
              "Use sign-in for an existing account or resume verification from the original tab.",
          },
          { status: 409 },
        ),
      ),
    );

    renderRegister();

    await user.type(screen.getByLabelText(/tên hiển thị/i), "Linh");
    await user.type(screen.getByLabelText(/email/i), "linh@example.test");
    await user.type(screen.getByLabelText(/^mật khẩu/i), "Example1!");
    await user.click(screen.getByRole("button", { name: /tạo tài khoản/i }));

    await waitFor(() => {
      expect(
        screen.getByText(/không thể đăng ký với địa chỉ này/i),
      ).toBeInTheDocument();
    });
    expect(screen.getByLabelText(/tên hiển thị/i)).toHaveValue("Linh");
    expect(screen.getByLabelText(/email/i)).toHaveValue("linh@example.test");
  });

  it("maps 422 invalid-input field errors and handles 429 rate-limit", async () => {
    const user = userEvent.setup();

    server.use(
      http.post("http://127.0.0.1:8080/accounts/registrations", () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:invalid-input",
            title: "Invalid request fields",
            status: 422,
            detail: "Correct the listed fields.",
            errors: [
              {
                pointer: "/email",
                code: "invalid",
                message: "Email server error",
              },
            ],
          },
          { status: 422 },
        ),
      ),
    );

    renderRegister();

    await user.type(screen.getByLabelText(/tên hiển thị/i), "Linh");
    await user.type(screen.getByLabelText(/email/i), "linh@example.test");
    await user.type(screen.getByLabelText(/^mật khẩu/i), "Example1!");
    await user.click(screen.getByRole("button", { name: /tạo tài khoản/i }));

    await waitFor(() => {
      expect(screen.getByText("Email server error")).toBeInTheDocument();
      expect(screen.getByLabelText(/email/i)).toHaveFocus();
    });

    server.use(
      http.post("http://127.0.0.1:8080/accounts/registrations", () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:rate-limited",
            title: "Try again later",
            status: 429,
            detail: "Wait before trying again.",
          },
          { status: 429 },
        ),
      ),
    );

    await user.click(screen.getByRole("button", { name: /tạo tài khoản/i }));
    await waitFor(() => {
      expect(screen.getByText(/thử quá nhiều lần/i)).toBeInTheDocument();
    });
  });
});
