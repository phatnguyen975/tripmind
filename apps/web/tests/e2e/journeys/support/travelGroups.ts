import { randomUUID } from "node:crypto";
import type {
  Browser,
  BrowserContext,
  BrowserContextOptions,
  Page,
} from "@playwright/test";
import {
  getJourneyEnv,
  seedMember,
  uniqueEmail,
  uniquePassword,
} from "./journeyHarness.js";

const WEB_ORIGIN = "http://127.0.0.1:4173";

export type SyntheticRole = "member" | "business" | "admin";

export interface SyntheticAccount {
  accountId: string;
  email: string;
  password: string;
  displayName: string;
  role: SyntheticRole;
}

export interface ControlResponse<T> {
  status: number;
  body: T | null;
}

export async function controlRequest<T>(
  path: string,
  init?: RequestInit,
): Promise<ControlResponse<T>> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}${path}`, init);
  const text = await res.text();
  let body: T | null = null;
  if (text && res.headers.get("Content-Type")?.includes("application/json")) {
    body = JSON.parse(text) as T;
  }
  return { status: res.status, body };
}

/** Seeds an active synthetic account with a unique email and password. */
export async function seedAccount(
  displayName: string,
  role: SyntheticRole = "member",
): Promise<SyntheticAccount> {
  const email = uniqueEmail(displayName.toLowerCase().replace(/\W+/g, "-"));
  const password = uniquePassword();
  const { accountId } = await seedMember({
    email,
    displayName,
    password,
    role,
  });
  return { accountId, email, password, displayName, role };
}

export async function setAccountStatus(
  email: string,
  status: "active" | "suspended",
): Promise<ControlResponse<{ accountId: string; status: string }>> {
  return controlRequest("/accounts/status", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, status }),
  });
}

export interface GroupStateMember {
  accountId: string;
  email: string;
  personalCapVnd: number | null;
}

export interface GroupStateInvitation {
  tokenDigestHex: string;
  createdAt: string;
  expiresAt: string;
  revokedAt: string | null;
}

export interface GroupState {
  groupId: string;
  name: string;
  organizerAccountId: string;
  budgetVnd: number | null;
  members: GroupStateMember[];
  invitations: GroupStateInvitation[];
}

/** Reads a group's persisted rows. Invitations expose only the token digest. */
export async function readGroupState(
  groupId: string,
): Promise<ControlResponse<GroupState>> {
  return controlRequest(`/groups/state?groupId=${encodeURIComponent(groupId)}`);
}

/** Returns the current end of the captured backend log. */
export async function backendLogCursor(): Promise<number> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}/logs`);
  if (!res.ok) {
    throw new Error(`backendLogCursor failed with status ${res.status}`);
  }
  return Number(res.headers.get("X-Log-Offset") ?? Number.NaN);
}

/** Reads the backend log written after the given cursor. */
export async function readBackendLogsSince(cursor: number): Promise<string> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}/logs?since=${cursor}`);
  if (!res.ok) {
    throw new Error(`readBackendLogsSince failed with status ${res.status}`);
  }
  return await res.text();
}

/** Signs in over HTTP and returns the bearer access token. */
export async function apiAccessToken(
  account: Pick<SyntheticAccount, "email" | "password">,
): Promise<string> {
  const { apiUrl } = getJourneyEnv();
  const res = await fetch(`${apiUrl}/accounts/session`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Origin: WEB_ORIGIN,
      "X-Journey-Client-IP": uniqueClientIp(),
    },
    body: JSON.stringify({ email: account.email, password: account.password }),
  });
  if (res.status !== 200) {
    throw new Error(`apiAccessToken failed with status ${res.status}`);
  }
  const { accessToken } = (await res.json()) as { accessToken: string };
  return accessToken;
}

function uniqueClientIp(): string {
  const bytes = randomUUID().replace(/-/g, "").slice(0, 4);
  return `127.${parseInt(bytes.slice(0, 2), 16)}.${parseInt(bytes.slice(2, 4), 16)}.1`;
}

export interface MemberSession {
  account: SyntheticAccount;
  context: BrowserContext;
  page: Page;
}

/**
 * Opens a separate browser context for each member and signs in through
 * /signin, so one test can drive several real member sessions.
 */
export class MemberSessions {
  private readonly contexts: BrowserContext[] = [];

  constructor(private readonly browser: Browser) {}

  async open(
    account: SyntheticAccount,
    options: BrowserContextOptions = {},
  ): Promise<MemberSession> {
    const { context, page } = await this.openSignedOut(options);
    await page.goto("/signin");
    await fillSignIn(page, account);
    await page.waitForURL(/\/account$/);
    return { account, context, page };
  }

  /** Opens a separate browser context with no session yet. */
  async openSignedOut(
    options: BrowserContextOptions = {},
  ): Promise<{ context: BrowserContext; page: Page }> {
    const context = await this.browser.newContext(options);
    this.contexts.push(context);
    // A distinct client address per session keeps these sign-ins out of the
    // per-address sign-in limit that other journeys share on 127.0.0.1.
    const clientIp = uniqueClientIp();
    await context.route(`${getJourneyEnv().apiUrl}/**`, (route) =>
      route.continue({
        headers: {
          ...route.request().headers(),
          "X-Journey-Client-IP": clientIp,
        },
      }),
    );
    return { context, page: await context.newPage() };
  }

  async closeAll(): Promise<void> {
    await Promise.all(this.contexts.splice(0).map((c) => c.close()));
  }
}

/** Submits the /signin form for the account. */
export async function fillSignIn(
  page: Page,
  account: Pick<SyntheticAccount, "email" | "password">,
): Promise<void> {
  await page.locator("#signin-email").fill(account.email);
  await page.locator("#signin-password").fill(account.password);
  await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();
}

/** Sends a Travel Groups request over HTTP with a member's access token. */
export async function groupsApi<T = unknown>(
  token: string,
  method: string,
  path: string,
  body?: unknown,
): Promise<{ status: number; body: T }> {
  const { apiUrl } = getJourneyEnv();
  const res = await fetch(`${apiUrl}${path}`, {
    method,
    headers: {
      Authorization: `Bearer ${token}`,
      ...(body === undefined ? {} : { "Content-Type": "application/json" }),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const text = await res.text();
  return { status: res.status, body: (text ? JSON.parse(text) : null) as T };
}

/**
 * Prepares a group over HTTP: the organizer creates it, issues a link and
 * each other member joins with it. Journeys use it for setup only.
 */
export async function prepareGroup(
  name: string,
  organizer: SyntheticAccount,
  members: SyntheticAccount[] = [],
): Promise<{ groupId: string; tokens: Map<string, string> }> {
  const tokens = new Map<string, string>();
  for (const account of [organizer, ...members]) {
    tokens.set(account.accountId, await apiAccessToken(account));
  }
  const organizerToken = tokens.get(organizer.accountId) ?? "";
  const created = await groupsApi<{ groupId: string }>(
    organizerToken,
    "POST",
    "/groups",
    { name },
  );
  if (created.status !== 201) {
    throw new Error(`prepareGroup create failed with ${created.status}`);
  }
  const { groupId } = created.body;
  if (members.length > 0) {
    const issued = await groupsApi<{ token: string }>(
      organizerToken,
      "POST",
      `/groups/${groupId}/invitation`,
    );
    for (const member of members) {
      const joined = await groupsApi(
        tokens.get(member.accountId) ?? "",
        "POST",
        "/group-invitations/acceptance",
        { token: issued.body.token },
      );
      if (joined.status !== 201) {
        throw new Error(`prepareGroup join failed with ${joined.status}`);
      }
    }
  }
  return { groupId, tokens };
}
