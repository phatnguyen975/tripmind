import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import toast, { Toaster } from "react-hot-toast";
import { MemoryRouter, Route, Routes } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { server } from "../../../tests/support/server";
import { PasswordRecoveryRequestPage } from "./pages/PasswordRecoveryRequestPage";
import { PasswordRecoverySentPage } from "./pages/PasswordRecoverySentPage";
import { SignInPage } from "./pages/SignInPage";

const BASE_URL = "http://127.0.0.1:8080";

function createTestClient() {
  const sessionManager = createSessionManager({ baseUrl: BASE_URL });
  const httpClient = createHttpClient({ baseUrl: BASE_URL, sessionManager });
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return { httpClient, queryClient };
}

function renderRecovery(initialEntry = "/forgot-password") {
  const { httpClient, queryClient } = createTestClient();
  render(
    <LocaleProvider>
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[initialEntry]}>
          <Routes>
            <Route
              path="/forgot-password"
              element={<PasswordRecoveryRequestPage httpClient={httpClient} />}
            />
            <Route
              path="/forgot-password/sent"
              element={<PasswordRecoverySentPage />}
            />
            <Route path="/signin" element={<div>Sign-in destination</div>} />
          </Routes>
          <Toaster />
        </MemoryRouter>
      </QueryClientProvider>
    </LocaleProvider>,
  );
  return { httpClient };
}

function renderSignIn() {
  const { httpClient, queryClient } = createTestClient();
  render(
    <LocaleProvider>
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={["/signin"]}>
          <SignInPage httpClient={httpClient} onSignedIn={vi.fn()} />
        </MemoryRouter>
      </QueryClientProvider>
    </LocaleProvider>,
  );
}

afterEach(() => {
  toast.remove();
  window.localStorage.clear();
});

describe("password recovery request", () => {
  it("links from sign-in to the recovery request", () => {
    renderSignIn();

    const link = screen.getByRole("link", { name: /Quên mật khẩu\?/i });

    expect(link).toHaveAttribute("href", "/forgot-password");
  });

  it("offers a back-to-sign-in link on the request form", () => {
    renderRecovery();

    expect(
      screen.getByRole("link", { name: /Quay lại đăng nhập/i }),
    ).toHaveAttribute("href", "/signin");
  });

  it("keeps a back-to-sign-in link on the acknowledgement", () => {
    renderRecovery("/forgot-password/sent");

    expect(
      screen.getByRole("link", { name: /Quay lại đăng nhập/i }),
    ).toHaveAttribute("href", "/signin");
  });

  it("shows a disabled localized progress label while sending", async () => {
    const user = userEvent.setup();
    let releaseRequest: () => void = () => {};
    const requestGate = new Promise<void>((resolve) => {
      releaseRequest = resolve;
    });
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery`, async () => {
        await requestGate;
        return HttpResponse.json({ outcome: "accepted" }, { status: 202 });
      }),
    );
    renderRecovery();

    await user.type(screen.getByLabelText(/^Email/i), "linh@example.test");
    await user.click(screen.getByRole("button", { name: /Gửi liên kết/i }));

    const pendingButton = screen.getByRole("button", { name: /Đang gửi/i });
    expect(pendingButton).toBeDisabled();

    releaseRequest();
    await waitFor(() => {
      expect(
        screen.getByText(/Nếu email này thuộc tài khoản đủ điều kiện/i),
      ).toBeInTheDocument();
    });
  });

  it("focuses the email field and skips the API for an empty address", async () => {
    const user = userEvent.setup();
    let requests = 0;
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery`, () => {
        requests += 1;
        return HttpResponse.json({ outcome: "accepted" }, { status: 202 });
      }),
    );
    renderRecovery();

    await user.click(screen.getByRole("button", { name: /Gửi liên kết/i }));

    expect(
      screen.getByText(/Vui lòng nhập địa chỉ email/i),
    ).toBeInTheDocument();
    expect(screen.getByLabelText(/^Email/i)).toHaveFocus();
    expect(requests).toBe(0);
  });

  it("submits a valid address and shows the same neutral acknowledgement", async () => {
    const user = userEvent.setup();
    let requests = 0;
    server.use(
      http.post(
        `${BASE_URL}/accounts/password-recovery`,
        async ({ request }) => {
          requests += 1;
          expect(await request.json()).toEqual({ email: "linh@example.test" });
          return HttpResponse.json({ outcome: "accepted" }, { status: 202 });
        },
      ),
    );
    renderRecovery();

    await user.type(screen.getByLabelText(/^Email/i), "linh@example.test");
    await user.click(screen.getByRole("button", { name: /Gửi liên kết/i }));

    await waitFor(() => {
      expect(
        screen.getByText(
          /Nếu email này thuộc tài khoản đủ điều kiện, bạn sẽ nhận được liên kết đặt lại mật khẩu/i,
        ),
      ).toBeInTheDocument();
    });
    expect(requests).toBe(1);
    expect(screen.queryByText("linh@example.test")).not.toBeInTheDocument();
    expect(
      screen.queryByText(/đã gửi (email|liên kết)/i),
    ).not.toBeInTheDocument();
  });

  it("maps a 422 field problem to the email field and keeps the value", async () => {
    const user = userEvent.setup();
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:invalid-input",
            title: "Invalid request fields",
            status: 422,
            detail: "Correct the listed fields and try again.",
            errors: [
              {
                pointer: "/email",
                code: "invalid",
                message: "Enter a valid email address.",
              },
            ],
          },
          { status: 422 },
        ),
      ),
    );
    renderRecovery();

    const input = screen.getByLabelText(/^Email/i);
    await user.type(input, "linh@example.test");
    await user.click(screen.getByRole("button", { name: /Gửi liên kết/i }));

    await waitFor(() => {
      expect(
        screen.getByText("Enter a valid email address."),
      ).toBeInTheDocument();
    });
    expect(input).toHaveValue("linh@example.test");
    expect(input).toHaveFocus();
  });

  it("falls back to the service error for an unmapped 422 field problem", async () => {
    const user = userEvent.setup();
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:invalid-input",
            title: "Invalid request fields",
            status: 422,
            detail: "Correct the listed fields and try again.",
            errors: [
              {
                pointer: "/other",
                code: "invalid",
                message: "Unexpected field.",
              },
            ],
          },
          { status: 422 },
        ),
      ),
    );
    renderRecovery();

    const input = screen.getByLabelText(/^Email/i);
    await user.type(input, "linh@example.test");
    await user.click(screen.getByRole("button", { name: /Gửi liên kết/i }));

    expect(
      await screen.findByText(
        "Không thể hoàn tất yêu cầu. Vui lòng thử lại sau.",
      ),
    ).toBeInTheDocument();
    expect(input).toHaveValue("linh@example.test");
  });

  it("sends a single request when the form is submitted twice", async () => {
    const user = userEvent.setup();
    let requests = 0;
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery`, async () => {
        requests += 1;
        await new Promise((resolve) => setTimeout(resolve, 25));
        return HttpResponse.json({ outcome: "accepted" }, { status: 202 });
      }),
    );
    renderRecovery();

    await user.type(screen.getByLabelText(/^Email/i), "linh@example.test");
    const form = screen
      .getByRole("button", { name: /Gửi liên kết/i })
      .closest("form");
    fireEvent.submit(form!);
    fireEvent.submit(form!);

    await waitFor(() => {
      expect(
        screen.getByText(/Nếu email này thuộc tài khoản đủ điều kiện/i),
      ).toBeInTheDocument();
    });
    expect(requests).toBe(1);
  });

  it("shows localized Retry-After guidance for a 429", async () => {
    const user = userEvent.setup();
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:rate-limited",
            title: "Too many requests",
            status: 429,
            detail: "Try again later.",
          },
          { status: 429, headers: { "Retry-After": "42" } },
        ),
      ),
    );
    renderRecovery();

    await user.type(screen.getByLabelText(/^Email/i), "linh@example.test");
    await user.click(screen.getByRole("button", { name: /Gửi liên kết/i }));

    expect(
      await screen.findByText(
        "Bạn đã yêu cầu quá nhiều lần. Thử lại sau 42 giây.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByLabelText(/^Email/i)).toHaveValue("linh@example.test");
  });

  it("keeps the request available for a safe retry after a service error", async () => {
    const user = userEvent.setup();
    let requests = 0;
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery`, () => {
        requests += 1;
        if (requests === 1) {
          return HttpResponse.json(
            {
              type: "urn:tripmind:problem:internal-error",
              title: "Internal error",
              status: 500,
              detail: "Try again later.",
            },
            { status: 500 },
          );
        }
        return HttpResponse.json({ outcome: "accepted" }, { status: 202 });
      }),
    );
    renderRecovery();

    const input = screen.getByLabelText(/^Email/i);
    await user.type(input, "linh@example.test");
    await user.click(screen.getByRole("button", { name: /Gửi liên kết/i }));

    expect(
      await screen.findByText(
        "Không thể hoàn tất yêu cầu. Vui lòng thử lại sau.",
      ),
    ).toBeInTheDocument();
    expect(input).toHaveValue("linh@example.test");

    await user.click(screen.getByRole("button", { name: /Gửi liên kết/i }));

    await waitFor(() => {
      expect(
        screen.getByText(/Nếu email này thuộc tài khoản đủ điều kiện/i),
      ).toBeInTheDocument();
    });
    expect(requests).toBe(2);
  });

  it("keeps a reload of the acknowledgement neutral and offers a retry", () => {
    renderRecovery("/forgot-password/sent");

    expect(
      screen.getByText(
        /Nếu email này thuộc tài khoản đủ điều kiện, bạn sẽ nhận được liên kết đặt lại mật khẩu/i,
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        /Kiểm tra cả thư rác. Liên kết có hiệu lực trong 30 phút/i,
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: /Gửi lại yêu cầu/i }),
    ).toHaveAttribute("href", "/forgot-password");
  });

  it("issues a new request from the acknowledgement retry", async () => {
    const user = userEvent.setup();
    let requests = 0;
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery`, () => {
        requests += 1;
        return HttpResponse.json({ outcome: "accepted" }, { status: 202 });
      }),
    );
    renderRecovery("/forgot-password/sent");

    await user.click(screen.getByRole("link", { name: /Gửi lại yêu cầu/i }));
    await user.type(screen.getByLabelText(/^Email/i), "linh@example.test");
    await user.click(screen.getByRole("button", { name: /Gửi liên kết/i }));

    await waitFor(() => {
      expect(
        screen.getByText(/Nếu email này thuộc tài khoản đủ điều kiện/i),
      ).toBeInTheDocument();
    });
    expect(requests).toBe(1);
  });
});
