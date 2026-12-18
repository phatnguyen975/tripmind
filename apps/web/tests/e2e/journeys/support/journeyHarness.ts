import { randomUUID } from "node:crypto";
import type { Page } from "@playwright/test";

export interface JourneyEnv {
  apiUrl: string;
  controlUrl: string;
  googleClientId: string;
  logFile: string;
}

export function getJourneyEnv(): JourneyEnv {
  const apiUrl = process.env.JOURNEY_API_URL;
  const controlUrl = process.env.JOURNEY_CONTROL_URL;
  const googleClientId = process.env.JOURNEY_GOOGLE_CLIENT_ID;
  const logFile = process.env.JOURNEY_LOG_FILE ?? "";
  if (!apiUrl || !controlUrl || !googleClientId) {
    throw new Error(
      "Journey environment variables are not set. Run via `npm run e2e:journeys`.",
    );
  }
  return { apiUrl, controlUrl, googleClientId, logFile };
}

export function uniqueEmail(prefix: string): string {
  return `${prefix}-${randomUUID().slice(0, 8)}@example.test`;
}

export function uniquePassword(): string {
  return `Tp!${randomUUID().slice(0, 10)}a1`;
}

export async function seedMember(input: {
  email: string;
  displayName: string;
  password?: string;
  role?: "member" | "business" | "admin";
  avatarUrl?: string | null;
  googleSub?: string;
}): Promise<{ accountId: string; email: string }> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}/accounts/seed-member`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  if (!res.ok) {
    throw new Error(`seedMember failed with status ${res.status}`);
  }
  return (await res.json()) as { accountId: string; email: string };
}

export async function seedBackdatedFailures(
  email: string,
  minutesAgo = 40,
  failureCount = 5,
): Promise<void> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}/accounts/seed-backdated-failures`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, minutesAgo, failureCount }),
  });
  if (!res.ok) {
    throw new Error(`seedBackdatedFailures failed with status ${res.status}`);
  }
}

export async function backdateLatestChallenge(
  email: string,
  secondsAgo = 90,
): Promise<void> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}/accounts/backdate-latest-challenge`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, secondsAgo }),
  });
  if (!res.ok) {
    throw new Error(`backdateLatestChallenge failed with status ${res.status}`);
  }
}

export interface CapturedEmail {
  code?: string;
  recoveryLink?: string;
  businessInvitationLink?: string;
  messageCount?: number;
  lastBody?: string;
}

export async function waitForEmailCount(
  email: string,
  minCount: number,
  timeoutMs = 10_000,
): Promise<CapturedEmail> {
  const { controlUrl } = getJourneyEnv();
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const res = await fetch(
      `${controlUrl}/emails/latest?email=${encodeURIComponent(email)}`,
    );
    if (res.ok) {
      const data = (await res.json()) as CapturedEmail;
      if ((data.messageCount ?? 0) >= minCount) {
        return data;
      }
    }
    await new Promise((r) => setTimeout(r, 150));
  }
  throw new Error(`Timed out waiting for ${minCount} emails for ${email}`);
}

export async function waitForLatestEmail(
  email: string,
  expectField: "code" | "recoveryLink" | "businessInvitationLink",
  timeoutMs = 10_000,
): Promise<CapturedEmail> {
  const { controlUrl } = getJourneyEnv();
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const res = await fetch(
      `${controlUrl}/emails/latest?email=${encodeURIComponent(email)}`,
    );
    if (res.ok) {
      const data = (await res.json()) as CapturedEmail;
      if (data[expectField]) {
        return data;
      }
    }
    await new Promise((r) => setTimeout(r, 150));
  }
  throw new Error(`Timed out waiting for ${expectField} email`);
}

export interface DbAccountCheck {
  exists: boolean;
  id?: string;
  role?: string;
  status?: string;
  avatarUrl?: string | null;
  interestTags?: string[];
  googleLinked?: boolean;
}

export async function setEmailRejection(
  email: string,
  reject: boolean,
): Promise<void> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}/emails/reject`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, reject }),
  });
  if (!res.ok) {
    throw new Error(`setEmailRejection failed: ${res.status}`);
  }
}

export async function checkDbAccount(email: string): Promise<DbAccountCheck> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(
    `${controlUrl}/accounts/db-check?email=${encodeURIComponent(email)}`,
  );
  if (!res.ok) {
    throw new Error(`checkDbAccount failed with status ${res.status}`);
  }
  return (await res.json()) as DbAccountCheck;
}

export async function runAdminSetup(
  administrators: Array<{
    email: string;
    displayName: string;
    password: string;
  }>,
): Promise<{ provisioned: boolean }> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}/admin/run-setup`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ administrators }),
  });
  if (!res.ok) {
    throw new Error(`runAdminSetup failed with status ${res.status}`);
  }
  return (await res.json()) as { provisioned: boolean };
}

export async function readBackendLogs(): Promise<string> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}/logs`);
  if (!res.ok) {
    throw new Error(`readBackendLogs failed with status ${res.status}`);
  }
  return await res.text();
}

export interface GoogleTokenSpec {
  profile: "verified" | "no-picture" | "no-email" | "unverified";
  subject?: string;
  email?: string;
  name?: string;
  picture?: string;
}

/**
 * Intercepts Google's GIS script and replaces it with a controlled stand-in
 * that obtains RS256 ID tokens signed by the harness's loopback JWKS server.
 */
export async function installGoogleScriptStub(
  page: Page,
  getSpec: () => GoogleTokenSpec,
): Promise<void> {
  const { controlUrl } = getJourneyEnv();

  await page.exposeFunction(
    "__tripmindJourneySignGoogleToken",
    async (nonce: string) => {
      const spec = getSpec();
      const res = await fetch(`${controlUrl}/google/sign-token`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ...spec, nonce }),
      });
      if (!res.ok) {
        throw new Error(`sign-token failed with status ${res.status}`);
      }
      const data = (await res.json()) as { idToken: string };
      return data.idToken;
    },
  );

  await page.route(
    /^https:\/\/accounts\.google\.com\/gsi\/client(?:\?|$)/,
    async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/javascript",
        body: `
        window.google = {
          accounts: {
            id: {
              _config: null,
              initialize(config) {
                this._config = config;
              },
              renderButton(host, options) {
                const cfg = this._config;
                const button = document.createElement("button");
                button.type = "button";
                button.textContent = options.locale === "vi" ? "Tiếp tục bằng Google" : "Continue with Google";
                button.onclick = () => window.__tripmindJourneySignGoogleToken(cfg.nonce)
                  .then((credential) => cfg.callback({ credential }))
                  .catch(() => cfg.callback({}));
                host.append(button);
              }
            }
          }
        };
      `,
      });
    },
  );
}

async function postPlaceControl(path: string, body?: unknown): Promise<void> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}${path}`, {
    method: "POST",
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!res.ok) {
    throw new Error(`${path} failed with status ${res.status}`);
  }
}

export async function restoreHcmR1(): Promise<void> {
  await postPlaceControl("/places/restore-hcm-r1");
}

export async function activateHcmR2(): Promise<void> {
  await postPlaceControl("/places/activate-hcm-r2");
}

export async function deactivateReleases(): Promise<void> {
  await postPlaceControl("/places/deactivate-releases");
}

export async function setMediaFailure(
  objectKey: string,
  status = 404,
): Promise<void> {
  await postPlaceControl("/places/media-failure", { objectKey, status });
}

export async function clearMediaFailures(): Promise<void> {
  await postPlaceControl("/places/media-failure", { clear: true });
}

export interface PlaceActivityState {
  saved: boolean;
  savedAt?: string | null;
  visitCount: number;
  latestCheckInAt?: string | null;
  checkedInToday: boolean;
  rating: { stars: number; ratedAt: string } | null;
}

export async function getPlaceActivityState(
  accountId: string,
  placeId: string,
): Promise<PlaceActivityState> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(
    `${controlUrl}/places/activity-state?accountId=${encodeURIComponent(accountId)}&placeId=${encodeURIComponent(placeId)}`,
  );
  if (!res.ok) {
    throw new Error(`getPlaceActivityState failed with status ${res.status}`);
  }
  return (await res.json()) as PlaceActivityState;
}

export async function activateRetiredFixture(placeId = "p001"): Promise<void> {
  await postPlaceControl("/places/activate-retired-fixture", { placeId });
}

const STAND_IN_OSM_TILE =
  '<svg xmlns="http://www.w3.org/2000/svg" width="256" height="256"><rect width="256" height="256" fill="#e8e0d0"/><path d="M0 128H256M128 0V256" stroke="#fff" stroke-width="8"/></svg>';

export async function installOsmTileStub(page: Page): Promise<void> {
  await page.route("https://tile.openstreetmap.org/**", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "image/svg+xml",
      body: STAND_IN_OSM_TILE,
    });
  });
}

async function readControlJson<T>(
  path: string,
  allowNotFound = false,
): Promise<T | null> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}${path}`);
  if (allowNotFound && res.status === 404) {
    return null;
  }
  if (!res.ok) {
    throw new Error(`${path} failed with status ${res.status}`);
  }
  return (await res.json()) as T;
}

export interface PlanningReleaseState {
  activeRelease: string | null;
  appliedMigrations: number[];
  calendars: Array<{ version: string; year: number; active: boolean }>;
}

/** Returns the active checked release, applied migrations and published holiday calendars. */
export async function getPlanningReleaseState(): Promise<PlanningReleaseState> {
  return (await readControlJson<PlanningReleaseState>(
    "/planning/release-state",
  )) as PlanningReleaseState;
}

export interface OpenMeteoRequest {
  scheme: string;
  host: string;
  latitude: string;
  longitude: string;
  /** "forwarded" reached the provider; "outage" was failed by the simulated outage. */
  outcome: "forwarded" | "outage";
  /** The provider's HTTP status, or 0 when the request got no answer. */
  status: number;
  at: string;
}

export interface OpenMeteoState {
  outage: boolean;
  /**
   * The 0.1° cells, as "latitude,longitude", whose successful forecast the
   * backend may still serve from its 60-minute cache. A simulated outage does
   * not reach them, so an outage scenario uses a place in another cell.
   */
  cachedCells: string[];
  requests: OpenMeteoRequest[];
}

/** Switches the simulated Open-Meteo outage on or off. Only that host fails. */
export async function setOpenMeteoOutage(enabled: boolean): Promise<void> {
  await postPlaceControl("/planning/open-meteo-outage", { enabled });
}

/** Returns the outage switch, the cached cells and every Open-Meteo request the backend made. */
export async function getOpenMeteoState(): Promise<OpenMeteoState> {
  return (await readControlJson<OpenMeteoState>(
    "/planning/open-meteo",
  )) as OpenMeteoState;
}

export interface PlanningEventRow {
  mode: string;
  sequenceNo: number;
  kind: string;
  occurredAt: string;
  inputRevision: number;
  draftRevision: number;
  detail: Record<string, unknown>;
}

export interface SavedScheduleParticipantRow {
  accountId: string;
  personalCapVnd: number | null;
  estimatedSpendVnd: number;
}

export interface SavedScheduleStopRow {
  stopId: string;
  dayDate: string;
  position: number;
  startsAt: string;
  endsAt: string;
  placeId: string;
}

export interface SavedScheduleRevisionRow {
  revisionNo: number;
  acceptedBy: string;
  acceptedAt: string;
  releaseVersion: string;
  originPlaceId: string;
  startDate: string;
  endDate: string;
  budgetVnd: number;
  warnings: Array<Record<string, unknown>>;
  /** The Agent run that supplied the material; null for a manual schedule. */
  originatingRunId: string | null;
  participants: SavedScheduleParticipantRow[];
  stops: SavedScheduleStopRow[];
}

export interface SavedScheduleRow {
  scheduleId: string;
  creatorId: string;
  groupId: string | null;
  mode: string;
  currentRevisionNo: number;
  createdAt: string;
  updatedAt: string;
  revisions: SavedScheduleRevisionRow[];
}

export interface AgentRunState {
  runId: string;
  stage: string;
  state: string;
  outcome: string | null;
  toolAttempts: number;
  repairRounds: number;
  processingMs: number;
  inputRevision: number;
  selectionRevision: number | null;
  admittedAt: string;
}

export interface PlanningState {
  /** The session's Agent runs, oldest first. */
  runs: AgentRunState[];
  session: {
    sessionId: string;
    creatorId: string;
    groupId: string | null;
    mode: string;
    state: "open" | "saved" | "cancelled";
    inputRevision: number;
    draftRevision: number;
    request: Record<string, unknown>;
    draft: Record<string, unknown> | null;
    createdAt: string;
    updatedAt: string;
  };
  /** Schedules saved from this session. */
  scheduleCount: number;
  /** Stored Save replay mappings of this session's schedules. */
  saveRequestCount: number;
  schedules: SavedScheduleRow[];
  /** The session's planning_events by sequence number, with server times. */
  events: PlanningEventRow[];
}

/** Returns a planning session's persisted state, or null for an unknown session. */
export async function getPlanningSessionState(
  sessionId: string,
): Promise<PlanningState | null> {
  return await readControlJson<PlanningState>(
    `/planning/sessions/state?sessionId=${encodeURIComponent(sessionId)}`,
    true,
  );
}

/** Returns the persisted state of the session a schedule was saved from, or null for an unknown schedule. */
export async function getPlanningScheduleState(
  scheduleId: string,
): Promise<PlanningState | null> {
  return await readControlJson<PlanningState>(
    `/planning/schedules/state?scheduleId=${encodeURIComponent(scheduleId)}`,
    true,
  );
}

/** Updates a checked option price in the active release for mid-flight estimate-change journeys (AC-010). */
export async function setCheckedOptionPrice(input: {
  placeId: string;
  optionId: string;
  priceVnd: number;
}): Promise<void> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}/planning/checked-option-price`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  if (!res.ok) {
    throw new Error(
      `setCheckedOptionPrice failed (${res.status}): ${await res.text()}`,
    );
  }
}

export interface ManagedAccountSeedInput {
  email: string;
  displayName: string;
  role?: "member" | "business" | "admin";
  status?: "active" | "pending_activation" | "suspended";
  activated?: boolean;
  password?: string;
  googleSub?: string;
  interestTags?: string[];
  savePlace?: boolean;
  personalCapVnd?: number;
  openBusinessInvitation?: boolean;
}

export async function seedManagedAccount(
  input: ManagedAccountSeedInput,
): Promise<{ accountId: string; email: string }> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}/accounts/seed-managed-account`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  if (!res.ok) {
    throw new Error(
      `seedManagedAccount failed: ${res.status} ${await res.text()}`,
    );
  }
  return (await res.json()) as { accountId: string; email: string };
}

export interface AdminAccountState {
  exists: boolean;
  id?: string;
  email?: string;
  role?: string;
  status?: string;
  activatedAt?: string | null;
  authVersion?: number;
  interestTags?: string[];
  googleLinked?: boolean;
  activeRefreshGrantCount?: number;
  openInvitationCount?: number;
  openChallengeCount?: number;
  savedPlaceCount?: number;
  personalCapVnd?: number | null;
  statusActions?: Array<{
    action: string;
    reason?: string;
    actorAccountId: string;
    deliveryState: string;
    deliveryErrorCode?: string;
    createdAt: string;
  }>;
}

export async function getAdminAccountState(
  email: string,
): Promise<AdminAccountState> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(
    `${controlUrl}/accounts/admin-state?email=${encodeURIComponent(email)}`,
  );
  if (!res.ok) {
    throw new Error(
      `getAdminAccountState failed: ${res.status} ${await res.text()}`,
    );
  }
  return (await res.json()) as AdminAccountState;
}
