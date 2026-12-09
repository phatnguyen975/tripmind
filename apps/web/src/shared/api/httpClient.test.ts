import { describe, expect, it, vi } from "vitest";
import { createHttpClient } from "./httpClient";
import type { SessionManager } from "./sessionStore";

function createStubSessionManager(): SessionManager {
  return {
    getSnapshot: () => ({
      accessToken: null,
      expiresAt: null,
      account: null,
      generation: 0,
    }),
    subscribe: () => () => {},
    setSession: () => {},
    clearSession: () => {},
    renewSession: async () => null,
    destroy: () => {},
  };
}

describe("createHttpClient", () => {
  it("passes FormData bodies directly without setting Content-Type", async () => {
    const fetchImpl = vi.fn<typeof fetch>().mockResolvedValue(
      new Response(JSON.stringify({ ok: true }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );

    const client = createHttpClient({
      baseUrl: "https://api.example.test",
      sessionManager: createStubSessionManager(),
      fetchImpl,
    });

    const formData = new FormData();
    formData.append("token", "opaque-token");
    formData.append("password", "Craft#2026!");

    const result = await client.request<{ ok: boolean }>(
      "/business-invitations/activation",
      {
        method: "POST",
        body: formData,
        credentials: "include",
      },
    );

    expect(result).toEqual({ ok: true });
    expect(fetchImpl).toHaveBeenCalledTimes(1);

    const [url, init] = fetchImpl.mock.calls[0];
    expect(url).toBe(
      "https://api.example.test/business-invitations/activation",
    );
    expect(init?.body).toBe(formData);
    expect(init?.credentials).toBe("include");
    const headers = new Headers(init?.headers);
    expect(headers.has("Content-Type")).toBe(false);
  });
});
