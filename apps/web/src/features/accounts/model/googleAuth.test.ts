import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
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
import {
  linkMyGoogleIdentity,
  prepareGoogleSignIn,
  signInWithGoogle,
  submitGoogleContactEmail,
  verifyRegistration,
} from "../api/accountsApi";
import {
  clearGoogleContinuation,
  getGoogleContinuation,
  setGoogleContinuation,
} from "./googleContinuationStore";
import { requestGooglePopupCredential } from "./googleIdentityClient";
import {
  clearPendingRegistration,
  loadPendingRegistration,
  savePendingRegistration,
} from "./registrationStorage";

const API_BASE = "http://127.0.0.1:8080";

const server = setupServer();

beforeAll(() => server.listen());
afterEach(() => {
  server.resetHandlers();
  clearGoogleContinuation();
  clearPendingRegistration();
  sessionStorage.clear();
  localStorage.clear();
});
afterAll(() => server.close());

function makeClient() {
  const manager = createSessionManager({ baseUrl: API_BASE });
  return {
    manager,
    client: createHttpClient({ baseUrl: API_BASE, sessionManager: manager }),
  };
}

describe("googleContinuationStore", () => {
  it("stores continuation in memory only and respects expiry", () => {
    const future = new Date(Date.now() + 60_000).toISOString();
    setGoogleContinuation({
      purpose: "contactEmail",
      continuationToken: "tok-contact",
      expiresAt: future,
    });

    expect(getGoogleContinuation("contactEmail")?.continuationToken).toBe(
      "tok-contact",
    );
    expect(getGoogleContinuation("linking")).toBeNull();
    expect(sessionStorage.length).toBe(0);
    expect(localStorage.length).toBe(0);

    const past = new Date(Date.now() - 1000).toISOString();
    setGoogleContinuation({
      purpose: "linking",
      continuationToken: "tok-expired",
      expiresAt: past,
    });
    expect(getGoogleContinuation("linking")).toBeNull();
  });
});

describe("registrationStorage method metadata", () => {
  it("defaults method to password for backward compatibility and preserves google method", () => {
    sessionStorage.setItem(
      "tripmind-pending-registration",
      JSON.stringify({
        registrationRef: "reg-legacy",
        expiresAt: "2030-01-01T00:10:00Z",
        resendAvailableAt: "2030-01-01T00:01:00Z",
      }),
    );
    expect(loadPendingRegistration()?.method).toBe("password");

    savePendingRegistration({
      method: "google",
      registrationRef: "reg-google",
      expiresAt: "2030-01-01T00:10:00Z",
      resendAvailableAt: "2030-01-01T00:01:00Z",
      delivery: "queued",
    });
    expect(loadPendingRegistration()?.method).toBe("google");
  });
});

describe("googleIdentityClient", () => {
  it("requests attempt nonce, invokes GIS popup adapter, and returns credential", async () => {
    server.use(
      http.post(`${API_BASE}/accounts/session/google/attempts`, () =>
        HttpResponse.json(
          {
            attemptRef: "attempt-123",
            nonce: "nonce-xyz",
            expiresAt: "2030-01-01T00:05:00Z",
          },
          { status: 201 },
        ),
      ),
    );

    const { client } = makeClient();
    const promptFn = vi.fn(
      async ({ nonce }: { clientId: string; nonce: string }) => {
        expect(nonce).toBe("nonce-xyz");
        return { status: "credential" as const, idToken: "google-id-token" };
      },
    );

    const result = await requestGooglePopupCredential(client, {
      googleClientId: "client-id-123",
      promptForCredential: promptFn,
    });

    expect(result).toEqual({
      status: "credential",
      attemptRef: "attempt-123",
      idToken: "google-id-token",
    });
  });

  it("handles popup dismissal without creating a session", async () => {
    server.use(
      http.post(`${API_BASE}/accounts/session/google/attempts`, () =>
        HttpResponse.json(
          {
            attemptRef: "attempt-123",
            nonce: "nonce-xyz",
            expiresAt: "2030-01-01T00:05:00Z",
          },
          { status: 201 },
        ),
      ),
    );

    const { client, manager } = makeClient();
    const result = await requestGooglePopupCredential(client, {
      googleClientId: "client-id-123",
      promptForCredential: async () => ({ status: "dismissed" }),
    });

    expect(result).toEqual({ status: "dismissed" });
    expect(manager.getSnapshot().accessToken).toBeNull();
  });

  it("returns unconfigured when VITE_GOOGLE_CLIENT_ID is missing", async () => {
    const { client } = makeClient();
    const result = await requestGooglePopupCredential(client, {
      googleClientId: undefined,
    });
    expect(result).toEqual({ status: "unconfigured" });
  });
});

describe("Google accountsApi contracts", () => {
  it("validates prepareGoogleSignIn, signInWithGoogle outcomes, contact email, verification, and linking", async () => {
    server.use(
      http.post(`${API_BASE}/accounts/session/google/attempts`, () =>
        HttpResponse.json(
          {
            attemptRef: "att-1",
            nonce: "non-1",
            expiresAt: "2030-01-01T00:05:00Z",
          },
          { status: 201 },
        ),
      ),
      http.post(`${API_BASE}/accounts/session/google`, () =>
        HttpResponse.json(
          {
            outcome: "contactEmailRequired",
            continuationToken: "cont-email-1",
            expiresAt: "2030-01-01T00:05:00Z",
          },
          { status: 200 },
        ),
      ),
      http.post(`${API_BASE}/accounts/session/google/contact-email`, () =>
        HttpResponse.json(
          {
            outcome: "verificationRequired",
            registrationRef: "reg-g-1",
            delivery: "queued",
            expiresAt: "2030-01-01T00:10:00Z",
            resendAvailableAt: "2030-01-01T00:01:00Z",
            continuationToken: "example-verify-proof",
            continuationExpiresAt: "2030-01-01T00:10:00Z",
          },
          { status: 202 },
        ),
      ),
      http.post(`${API_BASE}/accounts/registrations/verification`, () =>
        HttpResponse.json(
          {
            outcome: "signedIn",
            accessToken: "acc-tok",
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
        () => new HttpResponse(null, { status: 204 }),
      ),
    );

    const { client, manager } = makeClient();
    const attempt = await prepareGoogleSignIn(client);
    expect(attempt.attemptRef).toBe("att-1");

    const sessionRes = await signInWithGoogle(client, {
      attemptRef: "att-1",
      idToken: "id-tok",
    });
    expect(sessionRes.outcome).toBe("contactEmailRequired");

    const contactRes = await submitGoogleContactEmail(client, {
      email: "linh@example.test",
      continuationToken: "cont-email-1",
    });
    expect(contactRes.outcome).toBe("verificationRequired");

    const verified = await verifyRegistration(client, {
      method: "google",
      registrationRef: "reg-g-1",
      code: "012345",
      continuationToken: "example-verify-proof",
    });
    expect(verified.outcome).toBe("signedIn");

    manager.setSession(verified);
    await expect(
      linkMyGoogleIdentity(client, "cont-link-1"),
    ).resolves.toBeUndefined();
  });
});
