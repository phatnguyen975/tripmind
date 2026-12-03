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
  setGoogleLinkingActive,
} from "./model/googleContinuationStore";
import { GoogleLinkPage } from "./pages/GoogleLinkPage";
import { SignInPage } from "./pages/SignInPage";

const API_BASE = "http://127.0.0.1:8080";
const server = setupServer();

beforeAll(() => server.listen());
afterEach(() => {
  server.resetHandlers();
  clearGoogleContinuation();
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

describe("Google Existing-Account Linking (FEAT-001-T09.4)", () => {
  it("guides user from /google/link to /signin in linking mode and links on sign-in", async () => {
    setGoogleContinuation({
      purpose: "linking",
      continuationToken: "cont-link-1",
      expiresAt: "2030-01-01T00:05:00Z",
    });

    server.use(
      http.post(`${API_BASE}/accounts/session`, () =>
        HttpResponse.json(
          {
            outcome: "signedIn",
            accessToken: "pw-acc-tok",
            expiresIn: 600,
            account: {
              id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
              role: "member",
              displayName: "Linh",
              avatarUrl: null,
            },
          },
          { status: 200 },
        ),
      ),
      http.put(
        `${API_BASE}/accounts/me/google-identity`,
        async ({ request }) => {
          expect(request.headers.get("Authorization")).toBe(
            "Bearer pw-acc-tok",
          );
          const body = (await request.json()) as { continuationToken: string };
          expect(body.continuationToken).toBe("cont-link-1");
          return new HttpResponse(null, { status: 204 });
        },
      ),
    );

    const onSignedIn = vi.fn();
    const client = makeClient();

    renderWithProviders(
      <Routes>
        <Route path="/google/link" element={<GoogleLinkPage />} />
        <Route
          path="/signin"
          element={<SignInPage httpClient={client} onSignedIn={onSignedIn} />}
        />
      </Routes>,
      "/google/link",
    );

    await userEvent.click(
      screen.getByRole("button", { name: /đăng nhập để liên kết/i }),
    );

    await screen.findByText(/đăng nhập bằng mật khẩu để hoàn tất liên kết/i);

    await userEvent.type(screen.getByLabelText(/email/i), "linh@example.test");
    await userEvent.type(
      screen.getByLabelText(/mật khẩu/i, { selector: "input" }),
      "Example1!",
    );
    await userEvent.click(screen.getByRole("button", { name: "Đăng nhập" }));

    await waitFor(() => expect(onSignedIn).toHaveBeenCalledTimes(1));
    expect(getGoogleContinuation("linking")).toBeNull();
    await screen.findByText(/google đã được liên kết/i);
  });

  it("handles 409 identity-link-conflict while preserving the authenticated session", async () => {
    setGoogleContinuation({
      purpose: "linking",
      continuationToken: "cont-link-conflict",
      expiresAt: "2030-01-01T00:05:00Z",
    });
    setGoogleLinkingActive(true);

    server.use(
      http.post(`${API_BASE}/accounts/session`, () =>
        HttpResponse.json(
          {
            outcome: "signedIn",
            accessToken: "pw-acc-tok-2",
            expiresIn: 600,
            account: {
              id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
              role: "member",
              displayName: "Linh",
              avatarUrl: null,
            },
          },
          { status: 200 },
        ),
      ),
      http.put(`${API_BASE}/accounts/me/google-identity`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:identity-link-conflict",
            title: "Google identity cannot be linked to this account",
            status: 409,
            detail: "Already linked to another member.",
          },
          { status: 409 },
        ),
      ),
    );

    const onSignedIn = vi.fn();
    const client = makeClient();

    renderWithProviders(
      <Routes>
        <Route
          path="/signin"
          element={<SignInPage httpClient={client} onSignedIn={onSignedIn} />}
        />
      </Routes>,
      "/signin",
    );

    await userEvent.type(screen.getByLabelText(/email/i), "linh@example.test");
    await userEvent.type(
      screen.getByLabelText(/mật khẩu/i, { selector: "input" }),
      "Example1!",
    );
    await userEvent.click(screen.getByRole("button", { name: "Đăng nhập" }));

    await waitFor(() => expect(onSignedIn).toHaveBeenCalledTimes(1));
    expect(getGoogleContinuation("linking")).toBeNull();
    await screen.findByText(/đã được liên kết với một thành viên khác/i);
  });
});
