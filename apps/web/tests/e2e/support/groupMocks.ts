import type { Page } from "@playwright/test";

export const groupId = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";

export interface Limits {
  groupBudgetVnd: number | null;
  myCapVnd: number | null;
  effectiveCapVnd: number | null;
}

export const members = [
  {
    memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
    displayName: "Linh",
    isOrganizer: true,
    availableForTrips: true,
  },
  {
    memberId: "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13",
    displayName: "Minh",
    isOrganizer: false,
    availableForTrips: true,
  },
  {
    memberId: "c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57",
    displayName: "An",
    isOrganizer: false,
    availableForTrips: false,
  },
];

export function groupDetails(limits: Limits, isOrganizer = true) {
  return {
    groupId,
    name: "Cuối tuần Sài Gòn",
    isOrganizer,
    memberCount: members.length,
    members,
    limits,
  };
}

export async function mockSignedInMember(page: Page, role = "member") {
  await page.route("**/accounts/session/renewal", (route) =>
    route.fulfill({
      json: {
        outcome: "signedIn",
        accessToken: "test",
        expiresIn: 3600,
        account: {
          id: "member-1",
          role,
          displayName: "Linh",
          avatarUrl: null,
        },
      },
    }),
  );
}

export async function mockSignedOut(page: Page) {
  await page.route("**/accounts/session/renewal", (route) =>
    route.fulfill({
      status: 401,
      contentType: "application/problem+json",
      json: {
        type: "urn:tripmind:problem:renewal-rejected",
        title: "Sign in again",
        status: 401,
        detail: "No active session",
      },
    }),
  );
}

export const joinToken = "example-invitation-token-000000000000000000";

/** Records every request URL so a spec can prove what was and was not sent. */
export function recordRequestUrls(page: Page) {
  const urls: string[] = [];
  page.on("request", (request) => urls.push(request.url()));
  return urls;
}

export async function mockInvitationStatus(
  page: Page,
  status: () => unknown = () => ({ live: false, expiresAt: null }),
) {
  await page.route(`**/groups/${groupId}/invitation`, (route) =>
    route.fulfill({ json: status() }),
  );
}

export async function mockGroupDetails(
  page: Page,
  details: () => unknown,
  onRequest?: (method: string, body: unknown) => void,
) {
  // An organizer's page also reads the invitation status; a spec that cares
  // registers its own route afterwards, which takes precedence.
  await mockInvitationStatus(page);
  await page.route(`**/groups/${groupId}`, (route) => {
    if (route.request().resourceType() === "document") return route.fallback();
    const method = route.request().method();
    if (method !== "GET") onRequest?.(method, route.request().postDataJSON());
    return route.fulfill({ json: details() });
  });
}

export function tripParticipants(
  options: { unavailable?: boolean; limits?: Limits } = {},
) {
  return {
    eligibleParticipants: members
      .filter((member) => member.availableForTrips || !options.unavailable)
      .map(({ memberId, displayName, isOrganizer }) => ({
        memberId,
        displayName,
        isOrganizer,
        selectedByDefault: true,
      })),
    unavailableMembers: options.unavailable
      ? members
          .filter((member) => !member.availableForTrips)
          .map(({ memberId, displayName }) => ({ memberId, displayName }))
      : [],
    limits: options.limits ?? {
      groupBudgetVnd: null,
      myCapVnd: null,
      effectiveCapVnd: null,
    },
  };
}

export async function mockTripParticipants(
  page: Page,
  body: () => unknown = () => tripParticipants(),
) {
  await page.route(`**/groups/${groupId}/trip-participants`, (route) =>
    route.fulfill({ json: body() }),
  );
}

/** The group and invitation requests that went to the API, not to the dev server. */
export const groupApiUrls = (urls: string[]) =>
  urls.filter(
    (url) =>
      url.startsWith("http://127.0.0.1:8080/") &&
      /\/(group-invitations|groups)(\/|$)/.test(new URL(url).pathname),
  );
