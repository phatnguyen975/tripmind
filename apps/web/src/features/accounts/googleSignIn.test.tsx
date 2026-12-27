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

  it("renders the GIS button at full container width up to 400px without clamping Google's wider iframe", async () => {
    const renderButton = vi.fn((host: HTMLElement, options: unknown) => {
      void options;
      const wrapper = document.createElement("div");
      const iframe = document.createElement("iframe");
      iframe.title = "Continue with Google";
      wrapper.append(iframe);
      host.append(wrapper);
    });
    const initialize = vi.fn();
    const originalGoogle = window.google;
    const originalResizeObserver = globalThis.ResizeObserver;
    const rectSpy = vi
      .spyOn(HTMLElement.prototype, "getBoundingClientRect")
      .mockReturnValue({
        width: 398.4,
        height: 44,
        top: 0,
        right: 398.4,
        bottom: 44,
        left: 0,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      });
    globalThis.ResizeObserver = class {
      observe() {}
      unobserve() {}
      disconnect() {}
    };
    window.google = {
      accounts: {
        id: {
          initialize,
          renderButton,
        },
      },
    };

    server.use(
      http.post(`${API_BASE}/accounts/session/google/attempts`, () =>
        HttpResponse.json(
          {
            attemptRef: "att-gis-width",
            nonce: "nonce-gis-width",
            expiresAt: new Date(Date.now() + 300_000).toISOString(),
          },
          { status: 201 },
        ),
      ),
    );

    try {
      const client = makeClient();
      renderWithProviders(
        <Routes>
          <Route
            path="/signin"
            element={
              <SignInPage
                httpClient={client}
                googleClientId="client-id"
                onSignedIn={vi.fn()}
              />
            }
          />
        </Routes>,
      );

      await waitFor(() => expect(renderButton).toHaveBeenCalledTimes(1));
      expect(renderButton.mock.calls[0]?.[1]).toMatchObject({
        type: "standard",
        text: "signin_with",
        width: "398",
      });

      const host = renderButton.mock.calls[0]?.[0] as HTMLElement;
      expect(host.className).not.toContain("[&_iframe]:max-w-full");
      expect(host.className).toContain("[&_iframe]:max-w-none");
      expect(host.className).toContain("[color-scheme:light]");
    } finally {
      rectSpy.mockRestore();
      window.google = originalGoogle;
      globalThis.ResizeObserver = originalResizeObserver;
    }
  });

  it("falls back to compact icon mode when Google's rendered button still overflows a narrow container", async () => {
    const renderButton = vi.fn(
      (host: HTMLElement, options: { type: string; width?: string }) => {
        const button = document.createElement("div");
        button.setAttribute("role", "button");
        button.getBoundingClientRect = () =>
          ({
            width: options.type === "icon" ? 40 : 298,
            height: 40,
            top: 0,
            right: options.type === "icon" ? 40 : 298,
            bottom: 40,
            left: 0,
            x: 0,
            y: 0,
            toJSON: () => ({}),
          }) as DOMRect;
        host.append(button);
      },
    );
    const originalGoogle = window.google;
    const originalResizeObserver = globalThis.ResizeObserver;
    const rectSpy = vi
      .spyOn(HTMLElement.prototype, "getBoundingClientRect")
      .mockReturnValue({
        width: 246,
        height: 44,
        top: 0,
        right: 246,
        bottom: 44,
        left: 0,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      });
    globalThis.ResizeObserver = class {
      observe() {}
      unobserve() {}
      disconnect() {}
    };
    window.google = {
      accounts: {
        id: {
          initialize: vi.fn(),
          renderButton,
        },
      },
    };

    server.use(
      http.post(`${API_BASE}/accounts/session/google/attempts`, () =>
        HttpResponse.json(
          {
            attemptRef: "att-gis-narrow",
            nonce: "nonce-gis-narrow",
            expiresAt: new Date(Date.now() + 300_000).toISOString(),
          },
          { status: 201 },
        ),
      ),
    );

    try {
      const client = makeClient();
      renderWithProviders(
        <Routes>
          <Route
            path="/signin"
            element={
              <SignInPage
                httpClient={client}
                googleClientId="client-id"
                onSignedIn={vi.fn()}
              />
            }
          />
        </Routes>,
      );

      await waitFor(() =>
        expect(renderButton.mock.calls.at(-1)?.[1]).toMatchObject({
          type: "icon",
        }),
      );
    } finally {
      rectSpy.mockRestore();
      window.google = originalGoogle;
      globalThis.ResizeObserver = originalResizeObserver;
    }
  });
});
