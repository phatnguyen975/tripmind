import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { server } from "../../../../tests/support/server";
import {
  agentUsageLimit,
  agentUsageLimitChangePage,
  agentUsageLimitPair,
  changeAgentUsageLimit,
  getAgentUsageLimits,
  listAgentUsageLimitChanges,
} from "./agentUsageLimitsApi";

const api = "http://127.0.0.1:8080";
const signal = () => new AbortController().signal;

// A signed-in client, so a request that omits credentials is observable.
function client() {
  const sessionManager = createSessionManager({ baseUrl: api });
  sessionManager.setSession({
    outcome: "signedIn",
    accessToken: "admin-token",
    expiresIn: 3600,
    account: {
      id: "admin-1",
      role: "admin",
      displayName: "TripMind Admin",
      avatarUrl: null,
    },
  });
  return createHttpClient({ baseUrl: api, sessionManager });
}

// The examples of the contract.
const individual = {
  scope: "individual",
  dailyLimit: 5,
  defaultLimit: 5,
  isDefault: true,
  revision: 1,
  lastChangedAt: null,
};
const group = {
  ...individual,
  scope: "group",
  dailyLimit: 10,
  defaultLimit: 10,
};
const changed = {
  ...individual,
  dailyLimit: 8,
  isDefault: false,
  revision: 2,
  lastChangedAt: "2026-12-20T02:15:00Z",
};
const change = {
  changeId: "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d",
  scope: "group",
  previousLimit: 10,
  newLimit: 12,
  revision: 2,
  changedAt: "2026-12-20T03:00:00Z",
  changedBy: {
    accountId: "0c1d2e3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f",
    displayName: "TripMind Admin",
  },
};

const without = (value: object, key: string) =>
  Object.fromEntries(Object.entries(value).filter(([name]) => name !== key));

describe("agent usage limit schemas", () => {
  it("accepts a setting and rejects one with a missing field or unknown scope", () => {
    for (const value of [individual, changed]) {
      expect(agentUsageLimit.safeParse(value).data).toEqual(value);
    }
    for (const key of Object.keys(individual)) {
      expect(
        agentUsageLimit.safeParse(without(individual, key)).success,
        key,
      ).toBe(false);
    }
    expect(
      agentUsageLimit.safeParse({ ...individual, scope: "business" }).success,
    ).toBe(false);
  });

  it("accepts the limit pair and rejects a pair missing one scope", () => {
    const pair = { individual, group };
    expect(agentUsageLimitPair.safeParse(pair).data).toEqual(pair);
    for (const key of ["individual", "group"]) {
      expect(
        agentUsageLimitPair.safeParse(without(pair, key)).success,
        key,
      ).toBe(false);
    }
  });

  it("accepts history pages and rejects missing fields or an unknown scope", () => {
    const page = { items: [change], nextCursor: "next" };
    expect(agentUsageLimitChangePage.safeParse(page).success).toBe(true);
    expect(
      agentUsageLimitChangePage.safeParse({ items: [], nextCursor: null })
        .success,
    ).toBe(true);
    const rejected = (items: unknown[]) =>
      !agentUsageLimitChangePage.safeParse({ ...page, items }).success;
    for (const key of Object.keys(change)) {
      expect(rejected([without(change, key)]), key).toBe(true);
    }
    expect(
      rejected([
        { ...change, changedBy: without(change.changedBy, "displayName") },
      ]),
    ).toBe(true);
    expect(rejected([{ ...change, scope: "business" }])).toBe(true);
    for (const key of ["items", "nextCursor"]) {
      expect(
        agentUsageLimitChangePage.safeParse(without(page, key)).success,
        key,
      ).toBe(false);
    }
  });
});

describe("agent usage limit calls", () => {
  it("reads both limits with the access token", async () => {
    let authorization: string | null = null;
    server.use(
      http.get(`${api}/admin/agent-usage-limits`, ({ request }) => {
        authorization = request.headers.get("Authorization");
        return HttpResponse.json({ individual, group });
      }),
    );

    await expect(getAgentUsageLimits(client(), signal())).resolves.toEqual({
      individual,
      group,
    });
    expect(authorization).toBe("Bearer admin-token");
  });

  it("sends exactly the new value and revision to the scope", async () => {
    let body: unknown;
    server.use(
      http.put(
        `${api}/admin/agent-usage-limits/individual`,
        async ({ request }) => {
          body = await request.json();
          return HttpResponse.json(changed);
        },
      ),
    );
    const input = { dailyLimit: 8, revision: 1, scope: "individual" };

    await expect(
      changeAgentUsageLimit(client(), "individual", input, signal()),
    ).resolves.toEqual(changed);
    expect(body).toEqual({ dailyLimit: 8, revision: 1 });
  });

  it.each([
    [{}, { limit: "5" }],
    [{ scope: null, cursor: null }, { limit: "5" }],
    [{ scope: "group" as const }, { limit: "5", scope: "group" }],
    [
      { scope: "individual" as const, cursor: "a+b=" },
      { limit: "5", scope: "individual", cursor: "a+b=" },
    ],
  ])("reads history %o with only the needed query", async (options, query) => {
    let sent: Record<string, string> | undefined;
    server.use(
      http.get(`${api}/admin/agent-usage-limit-changes`, ({ request }) => {
        sent = Object.fromEntries(new URL(request.url).searchParams);
        return HttpResponse.json({ items: [change], nextCursor: null });
      }),
    );

    const page = await listAgentUsageLimitChanges(client(), {
      ...options,
      signal: signal(),
    });

    expect(sent).toEqual(query);
    expect(page).toMatchObject({ nextCursor: null });
  });

  it.each([
    ["read", (s: AbortSignal) => getAgentUsageLimits(client(), s)],
    [
      "change",
      (s: AbortSignal) =>
        changeAgentUsageLimit(
          client(),
          "group",
          { dailyLimit: 1, revision: 1 },
          s,
        ),
    ],
    [
      "history",
      (s: AbortSignal) => listAgentUsageLimitChanges(client(), { signal: s }),
    ],
  ])("forwards the abort signal of the %s call", async (_name, call) => {
    const controller = new AbortController();
    controller.abort();

    await expect(call(controller.signal)).rejects.toMatchObject({
      name: "AbortError",
    });
  });
});
