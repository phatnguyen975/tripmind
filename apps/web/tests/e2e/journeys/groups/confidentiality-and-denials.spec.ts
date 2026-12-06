import { createHash } from "node:crypto";
import { expect, test } from "@playwright/test";
import { getJourneyEnv } from "../support/journeyHarness.js";
import {
  apiAccessToken,
  backendLogCursor,
  prepareGroup,
  readBackendLogsSince,
  readGroupState,
  seedAccount,
  setAccountStatus,
  type GroupState,
  type SyntheticAccount,
} from "../support/travelGroups.js";

interface Exchange {
  label: string;
  status: number;
  cacheControl: string | null;
  headers: Headers;
  text: string;
}

/** Sends a request and keeps everything a confidentiality check needs. */
async function send(
  label: string,
  token: string,
  method: string,
  path: string,
  body?: unknown,
): Promise<Exchange> {
  const { apiUrl } = getJourneyEnv();
  const res = await fetch(`${apiUrl}${path}`, {
    method,
    headers: {
      Authorization: `Bearer ${token}`,
      ...(body === undefined ? {} : { "Content-Type": "application/json" }),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  return {
    label,
    status: res.status,
    cacheControl: res.headers.get("Cache-Control"),
    headers: res.headers,
    text: await res.text(),
  };
}

function problemType(exchange: Exchange): string {
  return (JSON.parse(exchange.text) as { type: string }).type;
}

/** Lists every key under which a number appears in a JSON body. */
function keysHolding(text: string, value: number): string[] {
  const keys: string[] = [];
  const visit = (node: unknown, key: string) => {
    if (node === value) keys.push(key);
    if (node && typeof node === "object") {
      for (const [k, v] of Object.entries(node)) visit(v, k);
    }
  };
  visit(JSON.parse(text), "");
  return keys;
}

async function stateOf(groupId: string): Promise<GroupState> {
  const state = await readGroupState(groupId);
  expect(state.status).toBe(200);
  return state.body as GroupState;
}

test.describe("Cap and link confidentiality and direct API denials (FEAT-003-T09.5)", () => {
  let linh: SyntheticAccount;
  let minh: SyntheticAccount;
  let an: SyntheticAccount;
  let groupId: string;
  let tokens: Map<string, string>;
  const tokenOf = (account: SyntheticAccount) =>
    tokens.get(account.accountId) ?? "";

  test.beforeEach(async () => {
    [linh, minh, an] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
      seedAccount("An"),
    ]);
    ({ groupId, tokens } = await prepareGroup("Saigon Weekend", linh, [
      minh,
      an,
    ]));
    for (const [account, cap] of [
      [minh, 800000],
      [an, 600000],
    ] as const) {
      const set = await send(
        "set cap",
        tokenOf(account),
        "PUT",
        `/groups/${groupId}/my-cap`,
        { personalCapVnd: cap },
      );
      expect(set.status).toBe(200);
    }
  });

  test("T09.5-AC-01 & AC-02: member and organizer responses carry only the requester's cap and are never stored", async () => {
    const exchanges: Exchange[] = [];
    for (const account of [linh, minh, an]) {
      const token = tokenOf(account);
      exchanges.push(
        await send(
          `${account.displayName} details`,
          token,
          "GET",
          `/groups/${groupId}`,
        ),
        await send(`${account.displayName} list`, token, "GET", "/groups"),
        await send(
          `${account.displayName} participants`,
          token,
          "GET",
          `/groups/${groupId}/trip-participants`,
        ),
      );
    }
    const own = new Map([
      [linh.displayName, null],
      [minh.displayName, 800000],
      [an.displayName, 600000],
    ]);
    for (const exchange of exchanges) {
      expect(exchange.status, exchange.label).toBe(200);
      expect(exchange.cacheControl, exchange.label).toBe("no-store");
      const requester = exchange.label.split(" ")[0];
      const mine = own.get(requester);
      // Minh's cap is never the lowest, so it appears only as his own cap.
      expect(keysHolding(exchange.text, 800000), exchange.label).toEqual(
        mine === 800000 && !exchange.label.endsWith("list") ? ["myCapVnd"] : [],
      );
      expect(exchange.text, exchange.label).not.toMatch(
        /personalCap|memberCap|capSetBy/i,
      );
      if (!exchange.label.endsWith("list")) {
        const expected600 =
          mine === 600000
            ? ["myCapVnd", "effectiveCapVnd"]
            : ["effectiveCapVnd"];
        expect(
          keysHolding(exchange.text, 600000).sort(),
          exchange.label,
        ).toEqual(expected600.sort());
      }
    }
  });

  test("T09.5-AC-02 & AC-04: direct denials change nothing and are never stored", async () => {
    const [bao, admin, business] = await Promise.all([
      seedAccount("Bao"),
      seedAccount("Groups Admin", "admin"),
      seedAccount("Business Bao", "business"),
    ]);
    const [baoToken, adminToken, businessToken] = await Promise.all(
      [bao, admin, business].map((a) => apiAccessToken(a)),
    );
    const before = await stateOf(groupId);
    const minhToken = tokenOf(minh);
    const group = `/groups/${groupId}`;

    const denials: Array<[Exchange, number, string]> = [
      [
        await send("Minh renames", minhToken, "PATCH", group, {
          name: "Taken",
        }),
        403,
        "organizer-required",
      ],
      [
        await send("Minh changes budget", minhToken, "PATCH", group, {
          groupBudgetVnd: 5000000,
        }),
        403,
        "organizer-required",
      ],
      [
        await send(
          "Minh issues link",
          minhToken,
          "POST",
          `${group}/invitation`,
        ),
        403,
        "organizer-required",
      ],
      [
        await send("Minh reads link", minhToken, "GET", `${group}/invitation`),
        403,
        "organizer-required",
      ],
      [
        await send(
          "Minh revokes link",
          minhToken,
          "DELETE",
          `${group}/invitation`,
        ),
        403,
        "organizer-required",
      ],
      [
        await send(
          "Linh names Minh's cap",
          tokenOf(linh),
          "PUT",
          `${group}/my-cap`,
          { personalCapVnd: 2000000, memberId: minh.accountId },
        ),
        422,
        "invalid-input",
      ],
      [
        await send(
          "An names Minh's cap",
          tokenOf(an),
          "PUT",
          `${group}/my-cap`,
          { personalCapVnd: 2000000, accountId: minh.accountId },
        ),
        422,
        "invalid-input",
      ],
      [
        await send(
          "Admin changes a cap",
          adminToken,
          "PUT",
          `${group}/my-cap`,
          { personalCapVnd: 2000000 },
        ),
        403,
        "access-denied",
      ],
      [
        await send("Business reads group", businessToken, "GET", group),
        403,
        "access-denied",
      ],
      [
        await send("Bao reads group", baoToken, "GET", group),
        404,
        "group-not-found",
      ],
      [
        await send(
          "Bao reads participants",
          baoToken,
          "GET",
          `${group}/trip-participants`,
        ),
        404,
        "group-not-found",
      ],
      [
        await send("Bao reads link", baoToken, "GET", `${group}/invitation`),
        404,
        "group-not-found",
      ],
      [
        await send(
          "Bao reads missing group",
          baoToken,
          "GET",
          "/groups/00000000-0000-4000-8000-000000000000",
        ),
        404,
        "group-not-found",
      ],
    ];
    expect((await setAccountStatus(minh.email, "suspended")).status).toBe(200);
    denials.push([
      await send("Suspended Minh reads group", minhToken, "GET", group),
      403,
      "access-denied",
    ]);
    expect((await setAccountStatus(minh.email, "active")).status).toBe(200);

    for (const [exchange, status, type] of denials) {
      expect(exchange.status, exchange.label).toBe(status);
      expect(exchange.cacheControl, exchange.label).toBe("no-store");
      expect(exchange.headers.get("Content-Type"), exchange.label).toContain(
        "application/problem+json",
      );
      expect(problemType(exchange), exchange.label).toMatch(
        new RegExp(`${type}$`),
      );
      expect(exchange.text, exchange.label).not.toContain("Saigon Weekend");
      expect(exchange.text, exchange.label).not.toMatch(/800000|600000/);
    }
    const missing = denials.find(
      ([e]) => e.label === "Bao reads missing group",
    );
    const outsider = denials.find(([e]) => e.label === "Bao reads group");
    // The request path differs, so compare the problems without instance.
    const strip = (e: Exchange) => {
      const problem = JSON.parse(e.text) as Record<string, unknown>;
      delete problem.instance;
      return problem;
    };
    expect(strip(outsider![0])).toEqual(strip(missing![0]));
    expect(await stateOf(groupId)).toEqual(before);
  });

  test("T09.5-AC-03: no usable link appears in later responses, stored rows or server logs", async () => {
    const cursor = await backendLogCursor();
    const linhToken = tokenOf(linh);
    const bao = await seedAccount("Bao");
    const baoToken = await apiAccessToken(bao);
    const group = `/groups/${groupId}`;

    const issued = await send(
      "issue",
      linhToken,
      "POST",
      `${group}/invitation`,
      { expiresInDays: 1 },
    );
    expect(issued.status).toBe(201);
    const { token } = JSON.parse(issued.text) as { token: string };
    const link = `http://127.0.0.1:4173/join#${token}`;

    const later: Exchange[] = [
      await send("status", linhToken, "GET", `${group}/invitation`),
      await send("preview", baoToken, "POST", "/group-invitations/preview", {
        token,
      }),
      await send("join", baoToken, "POST", "/group-invitations/acceptance", {
        token,
      }),
      await send("details", linhToken, "GET", group),
      await send("list", linhToken, "GET", "/groups"),
      await send("revoke", linhToken, "DELETE", `${group}/invitation`),
      await send(
        "status after revoke",
        linhToken,
        "GET",
        `${group}/invitation`,
      ),
      await send(
        "preview after revoke",
        baoToken,
        "POST",
        "/group-invitations/preview",
        { token },
      ),
    ];
    expect(later.map((e) => e.status)).toEqual([
      200, 200, 201, 200, 200, 204, 200, 404,
    ]);
    for (const exchange of later) {
      expect(exchange.text, exchange.label).not.toContain(token);
      for (const [name, value] of exchange.headers) {
        expect(value, `${exchange.label} ${name}`).not.toContain(token);
      }
      expect(exchange.cacheControl, exchange.label).toBe("no-store");
    }

    const stored = await stateOf(groupId);
    const digest = createHash("sha256").update(token).digest("hex");
    // prepareGroup issued the first link; issuing again revoked it.
    expect(stored.invitations).toHaveLength(2);
    expect(stored.invitations.map((i) => i.tokenDigestHex)).toContain(digest);
    for (const invitation of stored.invitations) {
      expect(invitation.revokedAt).not.toBeNull();
    }
    expect(JSON.stringify(stored)).not.toContain(token);

    const logs = await readBackendLogsSince(cursor);
    expect(logs).toContain("/group-invitations/acceptance");
    expect(logs).not.toContain(token);
    expect(logs).not.toContain(link);
    expect(logs).not.toMatch(/800000|600000/);
  });
});
