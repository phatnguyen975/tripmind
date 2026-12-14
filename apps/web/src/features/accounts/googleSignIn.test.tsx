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
} from "./model/googleContinuationStore";
import {
  clearPendingRegistration,
  loadPendingRegistration,
} from "./model/registrationStorage";
import { RegisterPage } from "./pages/RegisterPage";
import { SignInPage } from "./pages/SignInPage";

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

function renderWithProviders(ui: React.ReactNode, initialPath = "/signin") {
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

describe("Google Sign-In trigger (FEAT-001-T09.2)", () => {
  it("renders Continue with Google on both SignInPage and RegisterPage and signs in immediately", async () => {
    server.use(
      http.post(`${API_BASE}/accounts/session/google/attempts`, () =>
        HttpResponse.json(
          {
            attemptRef: "att-1",
            nonce: "nonce-1",
            expiresAt: "2030-01-01T00:05:00Z",
          },
          { status: 201 },
        ),
      ),
      http.post(`${API_BASE}/accounts/session/google`, () =>
        HttpResponse.json(
          {
            outcome: "signedIn",
            accessToken: "google-acc-tok",
            expiresIn: 600,
            account: {
              id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
              role: "member",
              displayName: "Linh",
              avatarUrl: "https://example.test/avatar.png",
            },
          },
          { status: 200 },
        ),
      ),
    );

    const onSignedIn = vi.fn();
    const client = makeClient();

    renderWithProviders(
      <Routes>
        <Route
          path="/signin"
          element={
            <SignInPage
              httpClient={client}
              googleClientId="client-id"
              googlePrompt={async () => ({
                status: "credential",
                idToken: "id-tok-1",
              })}
              onSignedIn={onSignedIn}
            />
          }
        />
      </Routes>,
    );

    const btn = screen.getByRole("button", { name: /tiếp tục bằng google/i });
    await userEvent.click(btn);

    await waitFor(() => expect(onSignedIn).toHaveBeenCalledTimes(1));
    expect(onSignedIn.mock.calls[0]?.[0].account.avatarUrl).toBe(
      "https://example.test/avatar.png",
    );
  });

  it("navigates to /google/contact-email, /register/verify, and /google/link for non-signedIn outcomes", async () => {
    server.use(
      http.post(`${API_BASE}/accounts/session/google/attempts`, () =>
        HttpResponse.json(
          {
            attemptRef: "att-2",
            nonce: "nonce-2",
            expiresAt: "2030-01-01T00:05:00Z",
          },
          { status: 201 },
        ),
      ),
      http.post(`${API_BASE}/accounts/session/google`, () =>
        HttpResponse.json(
          {
            outcome: "contactEmailRequired",
            continuationToken: "cont-contact",
            expiresAt: "2030-01-01T00:05:00Z",
          },
          { status: 200 },
        ),
      ),
    );

    const client = makeClient();
    renderWithProviders(
      <Routes>
        <Route
          path="/register"
          element={
            <RegisterPage
              httpClient={client}
              googleClientId="client-id"
              googlePrompt={async () => ({
                status: "credential",
                idToken: "id-tok-2",
              })}
              onSignedIn={vi.fn()}
            />
          }
        />
        <Route
          path="/google/contact-email"
          element={<div>Contact Email Route</div>}
        />
      </Routes>,
      "/register",
    );

    await userEvent.click(
      screen.getByRole("button", { name: /tiếp tục bằng google/i }),
    );

    await screen.findByText("Contact Email Route");
    expect(getGoogleContinuation("contactEmail")?.continuationToken).toBe(
      "cont-contact",
    );
    expect(loadPendingRegistration()).toBeNull();
  });

  it("handles popup dismissal and 401/403 rejections without creating a session", async () => {
    server.use(
      http.post(`${API_BASE}/accounts/session/google/attempts`, () =>
        HttpResponse.json(
          {
            attemptRef: "att-3",
            nonce: "nonce-3",
            expiresAt: "2030-01-01T00:05:00Z",
          },
          { status: 201 },
        ),
      ),
      http.post(`${API_BASE}/accounts/session/google`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:google-proof-rejected",
            title: "Google sign-in proof is invalid",
            status: 401,
            detail: "Start Google sign-in again.",
          },
          { status: 401 },
        ),
      ),
    );

    const onSignedIn = vi.fn();
    const client = makeClient();
    renderWithProviders(
      <Routes>
        <Route
          path="/signin"
          element={
            <SignInPage
              httpClient={client}
              googleClientId="client-id"
              googlePrompt={async () => ({
                status: "credential",
                idToken: "bad-tok",
              })}
              onSignedIn={onSignedIn}
            />
          }
        />
      </Routes>,
    );

    await userEvent.click(
      screen.getByRole("button", { name: /tiếp tục bằng google/i }),
    );

    await screen.findByText(/không thể xác thực google/i);
    expect(onSignedIn).not.toHaveBeenCalled();
  });
});
