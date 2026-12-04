import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import toast, { Toaster } from "react-hot-toast";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { server } from "../../../tests/support/server";
import { PasswordResetPage } from "./pages/PasswordResetPage";

const BASE_URL = "http://127.0.0.1:8080";

function createTestClient() {
  const sessionManager = createSessionManager({ baseUrl: BASE_URL });
  const httpClient = createHttpClient({ baseUrl: BASE_URL, sessionManager });
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return { httpClient, queryClient };
}

function LocationDisplay() {
  const location = useLocation();
  return (
    <output data-testid="location">
      {location.pathname}
      {location.search}
    </output>
  );
}

function renderReset(initialEntry: string, onResetComplete = vi.fn()) {
  const { httpClient, queryClient } = createTestClient();
  render(
    <LocaleProvider>
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[initialEntry]}>
          <Routes>
            <Route
              path="/reset-password"
              element={
                <PasswordResetPage
                  httpClient={httpClient}
                  onResetComplete={onResetComplete}
                />
              }
            />
            <Route path="/forgot-password" element={<div>Request form</div>} />
            <Route path="/signin" element={<div>Sign-in destination</div>} />
          </Routes>
          <LocationDisplay />
          <Toaster />
        </MemoryRouter>
      </QueryClientProvider>
    </LocaleProvider>,
  );
  return { httpClient, onResetComplete };
}

afterEach(() => {
  toast.remove();
});

describe("password reset", () => {
  it("removes the token from the visible URL while keeping other parameters", async () => {
    renderReset("/reset-password?token=secret-token&locale=vi");

    await waitFor(() => {
      expect(screen.getByTestId("location")).toHaveTextContent(
        "/reset-password?locale=vi",
      );
    });
    expect(screen.getByLabelText(/^Mật khẩu mới/i)).toBeInTheDocument();
    expect(screen.queryByText(/secret-token/)).not.toBeInTheDocument();
  });

  it("shows the unusable-link state for a missing token", () => {
    renderReset("/reset-password");

    expect(
      screen.getByText(/Liên kết không còn hiệu lực/i),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: /Yêu cầu liên kết mới/i }),
    ).toHaveAttribute("href", "/forgot-password");
    expect(screen.queryByLabelText(/^Mật khẩu mới/i)).not.toBeInTheDocument();
  });

  it("shows the unusable-link state for an oversized token", () => {
    renderReset(`/reset-password?token=${"a".repeat(8193)}`);

    expect(
      screen.getByText(/Liên kết không còn hiệu lực/i),
    ).toBeInTheDocument();
  });

  it("blocks a password without a digit and focuses the field", async () => {
    const user = userEvent.setup();
    let requests = 0;
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery/completion`, () => {
        requests += 1;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderReset("/reset-password?token=example-token");

    const input = screen.getByLabelText(/^Mật khẩu mới/i);
    await user.type(input, "NoDigits!");
    await user.click(
      screen.getByRole("button", { name: /Cập nhật mật khẩu/i }),
    );

    expect(
      screen.getAllByText(
        /Dùng ít nhất 8 ký tự gồm chữ hoa, chữ thường, chữ số và ký tự đặc biệt/i,
      ).length,
    ).toBeGreaterThan(0);
    expect(input).toHaveAttribute("aria-invalid", "true");
    expect(input).toHaveFocus();
    expect(input).toHaveValue("NoDigits!");
    expect(requests).toBe(0);
  });

  it("maps a server password error while keeping the link usable", async () => {
    const user = userEvent.setup();
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery/completion`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:invalid-input",
            title: "Invalid request fields",
            status: 422,
            detail: "Correct the listed fields and try again.",
            errors: [
              {
                pointer: "/newPassword",
                code: "weakPassword",
                message: "Use a stronger password.",
              },
            ],
          },
          { status: 422 },
        ),
      ),
    );
    renderReset("/reset-password?token=example-token");

    const input = screen.getByLabelText(/^Mật khẩu mới/i);
    await user.type(input, "Replacement1!");
    await user.click(
      screen.getByRole("button", { name: /Cập nhật mật khẩu/i }),
    );

    expect(
      await screen.findByText("Use a stronger password."),
    ).toBeInTheDocument();
    expect(input).toHaveValue("Replacement1!");
    expect(input).toHaveFocus();
    expect(
      screen.queryByText(/Liên kết không còn hiệu lực/i),
    ).not.toBeInTheDocument();
  });

  it("shows the unusable-link state for a rejected recovery", async () => {
    const user = userEvent.setup();
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery/completion`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:recovery-rejected",
            title: "Recovery link cannot be used",
            status: 422,
            detail:
              "Request a new password reset link and open the latest email.",
          },
          { status: 422 },
        ),
      ),
    );
    const { onResetComplete } = renderReset(
      "/reset-password?token=stale-token",
    );

    await user.type(screen.getByLabelText(/^Mật khẩu mới/i), "Replacement1!");
    await user.click(
      screen.getByRole("button", { name: /Cập nhật mật khẩu/i }),
    );

    expect(
      await screen.findByText(/Liên kết không còn hiệu lực/i),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("status", { name: /Liên kết không còn hiệu lực/i }),
    ).toHaveFocus();
    expect(
      screen.getByRole("link", { name: /Yêu cầu liên kết mới/i }),
    ).toHaveAttribute("href", "/forgot-password");
    expect(onResetComplete).not.toHaveBeenCalled();
  });

  it("treats an invalid-input token problem as an unusable link", async () => {
    const user = userEvent.setup();
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery/completion`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:invalid-input",
            title: "Invalid request fields",
            status: 422,
            detail: "Correct the listed fields and try again.",
            errors: [
              {
                pointer: "/resetToken",
                code: "invalid",
                message: "Open the password reset form from your email.",
              },
            ],
          },
          { status: 422 },
        ),
      ),
    );
    renderReset("/reset-password?token=altered-token");

    await user.type(screen.getByLabelText(/^Mật khẩu mới/i), "Replacement1!");
    await user.click(
      screen.getByRole("button", { name: /Cập nhật mật khẩu/i }),
    );

    expect(
      await screen.findByText(/Liên kết không còn hiệu lực/i),
    ).toBeInTheDocument();
    expect(
      screen.queryByText("Open the password reset form from your email."),
    ).not.toBeInTheDocument();
  });

  it("keeps the link usable and shows the service error for an unmapped 422", async () => {
    const user = userEvent.setup();
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery/completion`, () =>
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
    renderReset("/reset-password?token=altered-token");

    const input = screen.getByLabelText(/^Mật khẩu mới/i);
    await user.type(input, "Replacement1!");
    await user.click(
      screen.getByRole("button", { name: /Cập nhật mật khẩu/i }),
    );

    expect(
      await screen.findByText(
        "Không thể hoàn tất yêu cầu. Vui lòng thử lại sau.",
      ),
    ).toBeInTheDocument();
    expect(input).toHaveValue("Replacement1!");
    expect(
      screen.queryByText(/Liên kết không còn hiệu lực/i),
    ).not.toBeInTheDocument();
  });

  it("submits once and completes the reset", async () => {
    const user = userEvent.setup();
    let requests = 0;
    server.use(
      http.post(
        `${BASE_URL}/accounts/password-recovery/completion`,
        async ({ request }) => {
          requests += 1;
          expect(await request.json()).toEqual({
            resetToken: "example-token",
            newPassword: "Replacement1!",
          });
          return new HttpResponse(null, { status: 204 });
        },
      ),
    );
    const { onResetComplete } = renderReset(
      "/reset-password?token=example-token",
    );

    await user.type(screen.getByLabelText(/^Mật khẩu mới/i), "Replacement1!");
    await user.click(
      screen.getByRole("button", { name: /Cập nhật mật khẩu/i }),
    );

    await waitFor(() => expect(onResetComplete).toHaveBeenCalledTimes(1));
    expect(requests).toBe(1);
  });

  it("sends a single completion when the form is submitted twice", async () => {
    const user = userEvent.setup();
    let requests = 0;
    server.use(
      http.post(
        `${BASE_URL}/accounts/password-recovery/completion`,
        async () => {
          requests += 1;
          await new Promise((resolve) => setTimeout(resolve, 25));
          return new HttpResponse(null, { status: 204 });
        },
      ),
    );
    const { onResetComplete } = renderReset(
      "/reset-password?token=example-token",
    );

    await user.type(screen.getByLabelText(/^Mật khẩu mới/i), "Replacement1!");
    const form = screen
      .getByRole("button", { name: /Cập nhật mật khẩu/i })
      .closest("form");
    fireEvent.submit(form!);
    fireEvent.submit(form!);

    await waitFor(() => expect(onResetComplete).toHaveBeenCalledTimes(1));
    expect(requests).toBe(1);
  });

  it("preserves the form for a retry after a 429", async () => {
    const user = userEvent.setup();
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery/completion`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:rate-limited",
            title: "Too many requests",
            status: 429,
            detail: "Try again later.",
          },
          { status: 429, headers: { "Retry-After": "30" } },
        ),
      ),
    );
    renderReset("/reset-password?token=example-token");

    const input = screen.getByLabelText(/^Mật khẩu mới/i);
    await user.type(input, "Replacement1!");
    await user.click(
      screen.getByRole("button", { name: /Cập nhật mật khẩu/i }),
    );

    expect(
      await screen.findByText(
        "Bạn đã yêu cầu quá nhiều lần. Thử lại sau 30 giây.",
      ),
    ).toBeInTheDocument();
    expect(input).toHaveValue("Replacement1!");
    expect(
      screen.queryByText(/Liên kết không còn hiệu lực/i),
    ).not.toBeInTheDocument();
  });

  it("keeps the token for a retry after a service error", async () => {
    const user = userEvent.setup();
    let requests = 0;
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery/completion`, () => {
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
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const { onResetComplete } = renderReset(
      "/reset-password?token=example-token",
    );

    const input = screen.getByLabelText(/^Mật khẩu mới/i);
    await user.type(input, "Replacement1!");
    await user.click(
      screen.getByRole("button", { name: /Cập nhật mật khẩu/i }),
    );

    expect(
      await screen.findByText(
        "Không thể hoàn tất yêu cầu. Vui lòng thử lại sau.",
      ),
    ).toBeInTheDocument();
    expect(input).toHaveValue("Replacement1!");

    await user.click(
      screen.getByRole("button", { name: /Cập nhật mật khẩu/i }),
    );

    await waitFor(() => expect(onResetComplete).toHaveBeenCalledTimes(1));
    expect(requests).toBe(2);
  });
});
