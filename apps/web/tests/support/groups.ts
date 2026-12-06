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

/**
 * A stateful stand-in for the Groups service: reads, budget updates, own-cap
 * replacements and trip participants all observe the same limits.
 */
export function serveGroupService(
  options: {
    locale?: "vi" | "en";
    isOrganizer?: boolean;
    limits?: Limits;
    othersCapVnd?: number | null;
  } = {},
) {
  const state = {
    limits: { ...(options.limits ?? noLimits) },
    reads: 0,
    patches: [] as unknown[],
    puts: [] as unknown[],
  };
  const lowest = () => {
    const caps = [state.limits.myCapVnd, options.othersCapVnd ?? null].filter(
      (cap): cap is number => cap !== null,
    );
    return caps.length === 0 ? null : Math.min(...caps);
  };
  serveGroupPage(options);
  server.use(
    http.get(`${api}/groups/:id`, () => {
      state.reads++;
      return HttpResponse.json(
        groupDetails({
          isOrganizer: options.isOrganizer,
          limits: state.limits,
        }),
      );
    }),
    http.patch(`${api}/groups/:id`, async ({ request }) => {
      const body = (await request.json()) as { groupBudgetVnd?: number };
      state.patches.push(body);
      if (body.groupBudgetVnd !== undefined)
        state.limits = { ...state.limits, groupBudgetVnd: body.groupBudgetVnd };
      return HttpResponse.json(
        groupDetails({
          isOrganizer: options.isOrganizer,
          limits: state.limits,
        }),
      );
    }),
    http.put(`${api}/groups/:id/my-cap`, async ({ request }) => {
      const body = (await request.json()) as { personalCapVnd: number | null };
      state.puts.push(body);
      state.limits = {
        ...state.limits,
        myCapVnd: body.personalCapVnd,
        effectiveCapVnd: null,
      };
      state.limits.effectiveCapVnd = lowest();
      return HttpResponse.json({ limits: state.limits });
    }),
    http.get(`${api}/groups/:id/trip-participants`, () =>
      HttpResponse.json(tripParticipants({ limits: state.limits })),
    ),
  );
  return state;
}

export function problemBody(type: string, status: number, pointer?: string) {
  return {
    type: `urn:tripmind:problem:${type}`,
    title: "Problem",
    status,
    detail: "Problem",
    ...(pointer
      ? { errors: [{ pointer, code: "invalid", message: "Invalid amount" }] }
      : {}),
  };
}

export function serveInvitationStatus(body: unknown, status = 200) {
  server.use(
    http.get(`${api}/groups/:id/invitation`, () =>
      HttpResponse.json(body as Record<string, unknown>, { status }),
    ),
  );
}

export const invitationToken = "example-invitation-token-000000000000000000";
export const issuedInvitation = {
  token: invitationToken,
  expiresAt: "2026-12-13T02:00:00Z",
};

/**
 * A stateful stand-in for the invitation operations. Issuing makes a link
 * live, revoking removes it and every read sees the current status.
 */
export function serveInvitationService(
  options: {
    live?: boolean;
    issue?: (body: unknown) => Response | Promise<Response>;
    revoke?: () => Response | Promise<Response>;
  } = {},
) {
  const state = {
    live: options.live ?? false,
    reads: 0,
    issued: [] as unknown[],
    revokes: [] as string[],
  };
  server.use(
    http.get(`${api}/groups/:id/invitation`, () => {
      state.reads++;
      return HttpResponse.json(
        state.live
          ? { live: true, expiresAt: issuedInvitation.expiresAt }
          : { live: false, expiresAt: null },
      );
    }),
    http.post(`${api}/groups/:id/invitation`, async ({ request }) => {
      const body = await request.json();
      state.issued.push(body);
      const response = options.issue
        ? await options.issue(body)
        : HttpResponse.json(issuedInvitation, { status: 201 });
      if (response.status === 201) state.live = true;
      return response;
    }),
    http.delete(`${api}/groups/:id/invitation`, async ({ request }) => {
      state.revokes.push(await request.text());
      const response = options.revoke
        ? await options.revoke()
        : new HttpResponse(null, { status: 204 });
      if (response.status === 204) state.live = false;
      return response;
    }),
  );
  return state;
}
