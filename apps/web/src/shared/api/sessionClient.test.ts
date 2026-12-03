import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { server } from "../../../tests/support/server";
import {
  ApiError,
  createHttpClient,
  createSessionManager,
  type SessionPayload,
} from "@/shared/api";

const BASE_URL = "http://127.0.0.1:8080";

const sampleSession: SessionPayload = {
  outcome: "signedIn",
  accessToken: "token-1",
  expiresIn: 600,
  account: {
    id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
    role: "member",
    displayName: "Linh",
    avatarUrl: null,
  },
};

describe("shared/api", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  afterEach(() => {
    server.resetHandlers();
  });

  it("decodes RFC 9457 application/problem+json with field errors and Retry-After", async () => {
    server.use(
      http.post(`${BASE_URL}/accounts/session`, () =>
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
          {
            status: 422,
            headers: {
              "Content-Type": "application/problem+json",
              "Retry-After": "60",
            },
          },
        ),
      ),
    );

    const manager = createSessionManager({ baseUrl: BASE_URL });
    const client = createHttpClient({
      baseUrl: BASE_URL,
      sessionManager: manager,
    });

    await expect(
      client.request("/accounts/session", {
        method: "POST",
        credentials: "include",
        body: { email: "bad", password: "x" },
      }),
    ).rejects.toMatchObject({
      name: "ApiError",
      status: 422,
      retryAfterSeconds: 60,
      problem: {
        type: "urn:tripmind:problem:invalid-input",
        detail: "Correct the listed fields and try again.",
        errors: [
          {
            pointer: "/email",
            code: "invalid",
            message: "Enter a valid email address.",
          },
        ],
      },
    });
  });

  it("serializes concurrent renewal calls into a single POST /accounts/session/renewal", async () => {
    let renewalCalls = 0;
    server.use(
      http.post(`${BASE_URL}/accounts/session/renewal`, async () => {
        renewalCalls += 1;
        return HttpResponse.json({
          ...sampleSession,
          accessToken: `renewed-${renewalCalls}`,
        });
      }),
    );

    const manager = createSessionManager({ baseUrl: BASE_URL });

    const [first, second] = await Promise.all([
      manager.renewSession(),
      manager.renewSession(),
    ]);

    expect(renewalCalls).toBe(1);
    expect(first?.accessToken).toBe("renewed-1");
    expect(second?.accessToken).toBe("renewed-1");
    expect(manager.getSnapshot().accessToken).toBe("renewed-1");
  });

  it("retries a protected request once after 401 when renewal succeeds", async () => {
    let protectedCalls = 0;
    server.use(
      http.get(`${BASE_URL}/accounts/me/interests`, ({ request }) => {
        protectedCalls += 1;
        const auth = request.headers.get("Authorization");
        if (auth === "Bearer token-1") {
          return HttpResponse.json(
            {
              type: "urn:tripmind:problem:unauthorized",
              title: "Unauthorized",
              status: 401,
              detail: "Expired token",
            },
            {
              status: 401,
              headers: { "Content-Type": "application/problem+json" },
            },
          );
        }
        return HttpResponse.json({ interests: ["coffee"] });
      }),
      http.post(`${BASE_URL}/accounts/session/renewal`, () =>
        HttpResponse.json({
          ...sampleSession,
          accessToken: "token-2",
        }),
      ),
    );

    const manager = createSessionManager({ baseUrl: BASE_URL });
    manager.setSession(sampleSession);
    const client = createHttpClient({
      baseUrl: BASE_URL,
      sessionManager: manager,
    });

    const result = await client.request<{ interests: string[] }>(
      "/accounts/me/interests",
      { auth: true },
    );

    expect(protectedCalls).toBe(2);
    expect(result.interests).toEqual(["coffee"]);
    expect(manager.getSnapshot().accessToken).toBe("token-2");
  });

  it("clears in-memory session and notifies onSessionLost when renewal returns 401", async () => {
    server.use(
      http.post(`${BASE_URL}/accounts/session/renewal`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:renewal-rejected",
            title: "Sign in again",
            status: 401,
            detail: "Your session could not be renewed. Sign in again.",
          },
          {
            status: 401,
            headers: { "Content-Type": "application/problem+json" },
          },
        ),
      ),
    );

    const onSessionLost = vi.fn();
    const manager = createSessionManager({
      baseUrl: BASE_URL,
      onSessionLost,
    });
    manager.setSession(sampleSession);

    const renewed = await manager.renewSession();
    expect(renewed).toBeNull();
    expect(manager.getSnapshot().accessToken).toBeNull();
    expect(manager.getSnapshot().account).toBeNull();
    expect(onSessionLost).toHaveBeenCalledTimes(1);
    expect(ApiError).toBeDefined();
  });
});
