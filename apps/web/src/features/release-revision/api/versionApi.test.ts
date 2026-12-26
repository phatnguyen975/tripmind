import { http, HttpResponse, type JsonBodyType } from "msw";
import { describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { server } from "../../../../tests/support/server";
import { readBackendBuild } from "./versionApi";

const api = "http://127.0.0.1:8080";
const build = {
  apiVersion: "0.1.0",
  revision: "07f990eff2e17a8e1ce24cb2ddcb896e39bc8903",
  shortRevision: "07f990ef",
  builtAt: "2026-12-19T12:20:00Z",
};

function answer(body: JsonBodyType) {
  server.use(http.get(`${api}/version`, () => HttpResponse.json(body)));
}

/** A client of a signed-in member, with its fetch calls recorded. */
function client() {
  const sessionManager = createSessionManager({ baseUrl: api });
  sessionManager.setSession({
    outcome: "signedIn",
    accessToken: "member-token",
    expiresIn: 3600,
    account: {
      id: "member-1",
      role: "member",
      displayName: "Linh",
      avatarUrl: null,
    },
  });
  const fetchImpl = vi.fn<typeof fetch>((...args) => fetch(...args));
  return {
    fetchImpl,
    http: createHttpClient({ baseUrl: api, sessionManager, fetchImpl }),
  };
}

describe("readBackendBuild", () => {
  it("reads /version uncached and without credentials", async () => {
    answer(build);
    const { http: httpClient, fetchImpl } = client();
    const { signal } = new AbortController();

    await expect(readBackendBuild(httpClient, { signal })).resolves.toEqual(
      build,
    );

    expect(fetchImpl).toHaveBeenCalledTimes(1);
    const [url, init] = fetchImpl.mock.calls[0];
    expect(url).toBe(`${api}/version`);
    expect(init?.cache).toBe("no-store");
    expect(init?.signal).toBe(signal);
    expect(new Headers(init?.headers).has("Authorization")).toBe(false);
  });

  it("accepts an unbuilt backend", async () => {
    const unbuilt = {
      apiVersion: "0.1.0",
      revision: "dev",
      shortRevision: "dev",
      builtAt: null,
    };
    answer(unbuilt);

    await expect(readBackendBuild(client().http)).resolves.toEqual(unbuilt);
  });

  it.each<[string, JsonBodyType]>([
    [
      "a missing apiVersion",
      { revision: "dev", shortRevision: "dev", builtAt: null },
    ],
    ["a malformed apiVersion", { ...build, apiVersion: "v0.1" }],
    [
      "a missing builtAt",
      { apiVersion: "0.1.0", revision: "dev", shortRevision: "dev" },
    ],
    ["an extra property", { ...build, host: "internal" }],
    ["a short revision field", { ...build, revision: "07f990ef" }],
    ["an uppercase revision", { ...build, revision: "A".repeat(40) }],
    ["a long shortRevision", { ...build, shortRevision: build.revision }],
    [
      "a build time with an offset",
      { ...build, builtAt: "2026-12-19T19:20:00+07:00" },
    ],
  ])("rejects a body with %s", async (_case, body) => {
    answer(body);

    await expect(readBackendBuild(client().http)).rejects.toThrow();
  });
});
