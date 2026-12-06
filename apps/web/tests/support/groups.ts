import { http, HttpResponse } from "msw";
import { server } from "./server.ts";

export const api = "http://127.0.0.1:8080";
export const groupId = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";

export interface Limits {
  groupBudgetVnd: number | null;
  myCapVnd: number | null;
  effectiveCapVnd: number | null;
}

export const noLimits: Limits = {
  groupBudgetVnd: null,
  myCapVnd: null,
  effectiveCapVnd: null,
};

export function groupDetails(
  overrides: { isOrganizer?: boolean; limits?: Limits } = {},
) {
  return {
    groupId,
    name: "Cuối tuần Sài Gòn",
    isOrganizer: overrides.isOrganizer ?? true,
    memberCount: 2,
    members: [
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
    ],
    limits: overrides.limits ?? noLimits,
  };
}

/** Signs a member in and serves group details for the page under test. */
export function serveGroupPage(
  options: {
    locale?: "vi" | "en";
    isOrganizer?: boolean;
    limits?: Limits;
  } = {},
) {
  localStorage.clear();
  if (options.locale) localStorage.setItem("tripmind-locale", options.locale);
  server.use(
    http.post(`${api}/accounts/session/renewal`, () =>
      HttpResponse.json({
        outcome: "signedIn",
        accessToken: "test",
        expiresIn: 3600,
        account: {
          id: "member-1",
          role: "member",
          displayName: "Linh",
          avatarUrl: null,
        },
      }),
    ),
    http.get(`${api}/groups/:id`, () =>
      HttpResponse.json(groupDetails(options)),
    ),
  );
}

export const linh = {
  memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
  displayName: "Linh",
  isOrganizer: true,
  selectedByDefault: true,
};
export const minh = {
  memberId: "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13",
  displayName: "Minh",
  isOrganizer: false,
  selectedByDefault: true,
};
export const an = {
  memberId: "c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57",
  displayName: "An",
};

export function tripParticipants(
  overrides: {
    eligibleParticipants?: unknown[];
    unavailableMembers?: unknown[];
    limits?: Limits;
  } = {},
) {
  return {
    eligibleParticipants: overrides.eligibleParticipants ?? [linh, minh],
    unavailableMembers: overrides.unavailableMembers ?? [],
    limits: overrides.limits ?? noLimits,
  };
}

export function serveTripParticipants(body: unknown, status = 200) {
  server.use(
    http.get(`${api}/groups/:id/trip-participants`, () =>
      HttpResponse.json(body as Record<string, unknown>, { status }),
    ),
  );
}
