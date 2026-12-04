import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { Toaster } from "react-hot-toast";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager, ApiError } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { server } from "../../../tests/support/server";
import {
  completePasswordRecovery,
  requestPasswordRecovery,
} from "./api/accountsApi";
import { SignInPage } from "./index";

const BASE_URL = "http://127.0.0.1:8080";

function createTestClient() {
  const sessionManager = createSessionManager({ baseUrl: BASE_URL });
  const httpClient = createHttpClient({ baseUrl: BASE_URL, sessionManager });
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return { httpClient, queryClient };
}

describe("password recovery API", () => {
  it("requests recovery with a trimmed address and parses the acknowledgement", async () => {
    const { httpClient } = createTestClient();
    server.use(
      http.post(
        `${BASE_URL}/accounts/password-recovery`,
        async ({ request }) => {
          expect(await request.json()).toEqual({ email: "linh@example.test" });
          return HttpResponse.json({ outcome: "accepted" }, { status: 202 });
        },
      ),
    );

    await expect(
      requestPasswordRecovery(httpClient, { email: " linh@example.test " }),
    ).resolves.toEqual({ outcome: "accepted" });
  });

  it("completes recovery with the opaque token and replacement password", async () => {
    const { httpClient } = createTestClient();
    server.use(
      http.post(
        `${BASE_URL}/accounts/password-recovery/completion`,
        async ({ request }) => {
          expect(await request.json()).toEqual({
            resetToken: "example-recovery-token",
            newPassword: "Replacement1!",
          });
          return new HttpResponse(null, { status: 204 });
        },
      ),
    );

    await expect(
      completePasswordRecovery(httpClient, {
        resetToken: "example-recovery-token",
        newPassword: "Replacement1!",
      }),
    ).resolves.toBeUndefined();
  });

  it("propagates a 422 invalid-input problem with its field error", async () => {
    const { httpClient } = createTestClient();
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

    const error = await requestPasswordRecovery(httpClient, {
      email: "linh@example.test",
    }).catch((caught: unknown) => caught);

    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).status).toBe(422);
    expect((error as ApiError).problem.errors?.[0]?.pointer).toBe("/email");
  });

  it("propagates a 429 problem with Retry-After seconds", async () => {
    const { httpClient } = createTestClient();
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

    const error = await requestPasswordRecovery(httpClient, {
      email: "linh@example.test",
    }).catch((caught: unknown) => caught);

    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).status).toBe(429);
    expect((error as ApiError).retryAfterSeconds).toBe(42);
  });

  it("propagates a 500 problem for the completion call", async () => {
    const { httpClient } = createTestClient();
    server.use(
      http.post(`${BASE_URL}/accounts/password-recovery/completion`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:internal-error",
            title: "Internal error",
            status: 500,
            detail: "Try again later.",
          },
          { status: 500 },
        ),
      ),
    );

    const error = await completePasswordRecovery(httpClient, {
      resetToken: "example-recovery-token",
      newPassword: "Replacement1!",
    }).catch((caught: unknown) => caught);

    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).status).toBe(500);
  });
});

describe("password recovery notices", () => {
  it("announces a successful password reset on the sign-in screen", async () => {
    const { httpClient, queryClient } = createTestClient();

    render(
      <LocaleProvider>
        <QueryClientProvider client={queryClient}>
          <MemoryRouter>
            <SignInPage
              httpClient={httpClient}
              notice="passwordReset"
              onSignedIn={vi.fn()}
            />
            <Toaster />
          </MemoryRouter>
        </QueryClientProvider>
      </LocaleProvider>,
    );

    await waitFor(() => {
      expect(
        screen.getByText(/Mật khẩu đã được cập nhật/i),
      ).toBeInTheDocument();
    });
  });
});
