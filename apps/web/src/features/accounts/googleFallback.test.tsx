import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { Toaster } from "react-hot-toast";
import { MemoryRouter, Route, Routes } from "react-router";
import {
  afterAll,
  afterEach,
  beforeAll,
  describe,
  expect,
  it,
  vi,
} from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { ThemeProvider } from "@/shared/ui";
import {
  clearGoogleContinuation,
  getGoogleContinuation,
  setGoogleContinuation,
} from "./model/googleContinuationStore";
import {
  clearPendingRegistration,
  loadPendingRegistration,
  savePendingRegistration,
} from "./model/registrationStorage";
import { GoogleContactEmailPage } from "./pages/GoogleContactEmailPage";
import { VerifyRegistrationPage } from "./pages/VerifyRegistrationPage";

const API_BASE = "http://127.0.0.1:8080";
const server = setupServer();

beforeAll(() => server.listen());
afterEach(() => {
  server.resetHandlers();
  clearGoogleContinuation();
  clearPendingRegistration();
  sessionStorage.clear();
});
afterAll(() => server.close());

function renderWithProviders(ui: React.ReactNode, initialPath: string) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <LocaleProvider>
          <MemoryRouter initialEntries={[initialPath]}>
            {ui}
            <Toaster />
          </MemoryRouter>
        </LocaleProvider>
      </ThemeProvider>
    </QueryClientProvider>,
  );
}

function makeClient() {
  const manager = createSessionManager({ baseUrl: API_BASE });
  return createHttpClient({ baseUrl: API_BASE, sessionManager: manager });
}

describe("Google Contact Email & Proof Renewal (FEAT-001-T09.3)", () => {
  it("submits contact email and transitions to /register/verify with method=google", async () => {
    setGoogleContinuation({
      purpose: "contactEmail",
      continuationToken: "cont-contact-1",
      expiresAt: "2030-01-01T00:05:00Z",
    });

    server.use(
      http.post(`${API_BASE}/accounts/session/google/contact-email`, () =>
        HttpResponse.json(
          {
            outcome: "verificationRequired",
            registrationRef: "reg-google-1",
            delivery: "queued",
            expiresAt: "2030-01-01T00:10:00Z",
            resendAvailableAt: "2030-01-01T00:01:00Z",
            continuationToken: "example-verify-proof",
            continuationExpiresAt: "2030-01-01T00:10:00Z",
          },
          { status: 202 },
        ),
      ),
    );

    const client = makeClient();
    renderWithProviders(
      <Routes>
        <Route
          path="/google/contact-email"
          element={<GoogleContactEmailPage httpClient={client} />}
        />
        <Route path="/register/verify" element={<div>Verify Route</div>} />
      </Routes>,
      "/google/contact-email",
    );

    await userEvent.type(screen.getByLabelText(/email/i), "linh@example.test");
    await userEvent.click(screen.getByRole("button", { name: /tiếp tục/i }));

    await screen.findByText("Verify Route");
    expect(loadPendingRegistration()?.method).toBe("google");
    expect(getGoogleContinuation("verification")?.continuationToken).toBe(
      "example-verify-proof",
    );
  });

  it("omits password field on /register/verify for google and renews proof after reload", async () => {
    savePendingRegistration({
      method: "google",
      registrationRef: "reg-google-reload",
      expiresAt: "2030-01-01T00:10:00Z",
      resendAvailableAt: "2030-01-01T00:01:00Z",
      delivery: "queued",
    });
    // Simulate reload: no in-memory continuationToken!

    server.use(
      http.post(`${API_BASE}/accounts/session/google/attempts`, () =>
        HttpResponse.json(
          {
            attemptRef: "att-renew",
            nonce: "nonce-renew",
            expiresAt: "2030-01-01T00:05:00Z",
          },
          { status: 201 },
        ),
      ),
      http.post(`${API_BASE}/accounts/session/google`, () =>
        HttpResponse.json(
          {
            outcome: "verificationRequired",
            registrationRef: "reg-google-reload",
            delivery: "queued",
            expiresAt: "2030-01-01T00:10:00Z",
            resendAvailableAt: "2030-01-01T00:01:00Z",
            continuationToken: "cont-verify-renewed",
            continuationExpiresAt: "2030-01-01T00:10:00Z",
          },
          { status: 202 },
        ),
      ),
      http.post(
        `${API_BASE}/accounts/registrations/verification`,
        async ({ request }) => {
          const body = (await request.json()) as {
            method: string;
            continuationToken?: string;
          };
          expect(body.method).toBe("google");
          expect(body.continuationToken).toBe("cont-verify-renewed");
          return HttpResponse.json(
            {
              outcome: "signedIn",
              accessToken: "acc-google-verified",
              expiresIn: 600,
              account: {
                id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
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

    const onSignedIn = vi.fn();
    const client = makeClient();

    renderWithProviders(
      <Routes>
        <Route
          path="/register/verify"
          element={
            <VerifyRegistrationPage
              httpClient={client}
              googleClientId="client-id"
              googlePrompt={async () => ({
                status: "credential",
                idToken: "renewed-id-tok",
              })}
              onSignedIn={onSignedIn}
            />
          }
        />
      </Routes>,
      "/register/verify",
    );

    expect(screen.queryByLabelText(/mật khẩu/i)).not.toBeInTheDocument();
    const renewBtn = screen.getByRole("button", {
      name: /xác thực lại với google/i,
    });
    await userEvent.click(renewBtn);

    await waitFor(() =>
      expect(getGoogleContinuation("verification")?.continuationToken).toBe(
        "cont-verify-renewed",
      ),
    );

    await userEvent.type(screen.getByLabelText(/mã xác thực/i), "123456");
    await userEvent.click(
      screen.getByRole("button", { name: /xác thực và tiếp tục/i }),
    );

    await waitFor(() => expect(onSignedIn).toHaveBeenCalledTimes(1));
  });
});
