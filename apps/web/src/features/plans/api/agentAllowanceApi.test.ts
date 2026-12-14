import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { server } from "../../../../tests/support/server";
import { agentAllowance, getAgentAllowance } from "./agentAllowanceApi";

const api = "http://127.0.0.1:8080";
const sessionId = "5b0e6c1f-2a3d-4e5f-8a9b-0c1d2e3f4a5b";
const signal = () => new AbortController().signal;

// A signed-in client, so a request that omits credentials is observable.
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
  return createHttpClient({ baseUrl: api, sessionManager });
}

// The examples of the contract.
const individualAvailable = {
  scope: "individual",
  status: "available",
  dailyLimit: 5,
  used: 3,
  remaining: 2,
  accountingDate: "2026-12-20",
  resetAt: "2026-12-21T00:00:00+07:00",
};
const groupExhausted = {
  ...individualAvailable,
  scope: "group",
  status: "exhausted",
  dailyLimit: 10,
  used: 10,
  remaining: 0,
};
const groupDisabled = {
  ...groupExhausted,
  status: "disabled",
  dailyLimit: 0,
  used: 0,
};

const without = (value: object, key: string) =>
  Object.fromEntries(Object.entries(value).filter(([name]) => name !== key));

describe("agentAllowance", () => {
  it.each([
    ["individualAvailable", individualAvailable],
    ["groupExhausted", groupExhausted],
    ["groupDisabled", groupDisabled],
  ])("accepts the contract example %s", (_name, example) => {
    expect(agentAllowance.parse(example)).toEqual(example);
  });

  it.each([
    "scope",
    "status",
    "dailyLimit",
    "used",
    "remaining",
    "accountingDate",
    "resetAt",
  ])("rejects a response without %s", (field) => {
    expect(
      agentAllowance.safeParse(without(individualAvailable, field)).success,
    ).toBe(false);
  });

  it.each([
    ["scope", "account"],
    ["status", "unknown"],
  ])("rejects an unknown %s", (field, value) => {
    expect(
      agentAllowance.safeParse({ ...individualAvailable, [field]: value })
        .success,
    ).toBe(false);
  });
});

describe("getAgentAllowance", () => {
  it.each(["vi", "en"] as const)(
    "reads the session's allowance with credentials and Accept-Language %s",
    async (locale) => {
      const seen: {
        method: string;
        path: string;
        language: string | null;
        auth: string | null;
      }[] = [];
      server.use(
        http.all(
          `${api}/planning-sessions/:id/agent-allowance`,
          ({ request }) => {
            seen.push({
              method: request.method,
              path: new URL(request.url).pathname,
              language: request.headers.get("Accept-Language"),
              auth: request.headers.get("Authorization"),
            });
            return HttpResponse.json(groupExhausted);
          },
        ),
      );

      const allowance = await getAgentAllowance(client(), sessionId, {
        locale,
        signal: signal(),
      });

      expect(allowance).toEqual(groupExhausted);
      expect(seen).toEqual([
        {
          method: "GET",
          path: `/planning-sessions/${sessionId}/agent-allowance`,
          language: locale,
          auth: "Bearer member-token",
        },
      ]);
    },
  );

  it("rejects a body that does not match the contract", async () => {
    server.use(
      http.get(`${api}/planning-sessions/:id/agent-allowance`, () =>
        HttpResponse.json({ ...individualAvailable, status: "unknown" }),
      ),
    );

    await expect(
      getAgentAllowance(client(), sessionId, {
        locale: "en",
        signal: signal(),
      }),
    ).rejects.toThrow();
  });

  it("forwards the abort signal", async () => {
    const controller = new AbortController();
    controller.abort();

    await expect(
      getAgentAllowance(client(), sessionId, {
        locale: "en",
        signal: controller.signal,
      }),
    ).rejects.toMatchObject({ name: "AbortError" });
  });
});
