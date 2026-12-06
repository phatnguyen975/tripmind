import { http, HttpResponse } from "msw";
import { createElement } from "react";
import { useLocation } from "react-router";
import { server } from "./server.ts";
import { api, groupDetails, groupId, tripParticipants } from "./groups.ts";

export const joinToken = "example-invitation-token-000000000000000000";
export const otherJoinToken = "second-invitation-token-111111111111111111";
export const pendingKey = "tripmind-pending-invitation";

export const memberAccount = {
  id: "member-1",
  role: "member",
  displayName: "Minh",
  avatarUrl: null,
};

export const signedInPayload = (role = "member") => ({
  outcome: "signedIn" as const,
  accessToken: "test",
  expiresIn: 3600,
  account: { ...memberAccount, role },
});

/** Restores a session for the role, or no session when the role is null. */
export function serveSessionRestore(role: string | null) {
  server.use(
    http.post(`${api}/accounts/session/renewal`, () =>
      role === null
        ? HttpResponse.json({}, { status: 401 })
        : HttpResponse.json(signedInPayload(role)),
    ),
  );
}

/** Records every request URL so a test can prove what was and was not sent. */
export function recordRequests() {
  const urls: string[] = [];
  const listener = ({ request }: { request: Request }) => {
    urls.push(`${request.method} ${request.url}`);
  };
  server.events.on("request:start", listener);
  return {
    urls,
    stop: () => server.events.removeListener("request:start", listener),
  };
}

export function LocationProbe() {
  const location = useLocation();
  return createElement(
    "output",
    { "data-testid": "location" },
    `${location.pathname}${location.search}${location.hash}`,
  );
}

export const previewBody = { groupName: "Saigon Weekend", memberCount: 3 };

export function joinedGroup(myCapVnd: number | null = null) {
  const details = groupDetails({
    isOrganizer: false,
    limits: {
      groupBudgetVnd: 4000000,
      myCapVnd,
      effectiveCapVnd: myCapVnd,
    },
  });
  return { ...details, name: "Saigon Weekend", memberCount: 3 };
}

/**
 * A stand-in for the invitation operations and the pages that follow a join.
 * `previews` and `accepts` hold each request body exactly as it was sent.
 */
export function serveInvitationJoin(
  options: {
    preview?: (body: { token: string }) => Response | Promise<Response>;
    accept?: () => Response | Promise<Response>;
    group?: ReturnType<typeof joinedGroup>;
  } = {},
) {
  const group = options.group ?? joinedGroup();
  const state = {
    previews: [] as unknown[],
    accepts: [] as unknown[],
    lists: 0,
    joined: false,
  };
  server.use(
    http.post(`${api}/group-invitations/preview`, async ({ request }) => {
      const body = (await request.json()) as { token: string };
      state.previews.push(body);
      return options.preview
        ? options.preview(body)
        : HttpResponse.json(previewBody);
    }),
    http.post(`${api}/group-invitations/acceptance`, async ({ request }) => {
      state.accepts.push(await request.json());
      const response = options.accept
        ? await options.accept()
        : HttpResponse.json(group, {
            status: 201,
            headers: { Location: `/groups/${groupId}` },
          });
      if (response.status < 300) state.joined = true;
      return response;
    }),
    http.get(`${api}/groups/:id`, () => HttpResponse.json(group)),
    http.get(`${api}/groups/:id/trip-participants`, () =>
      HttpResponse.json(tripParticipants()),
    ),
    http.get(`${api}/groups`, () => {
      state.lists++;
      return HttpResponse.json({
        items: state.joined
          ? [
              {
                groupId,
                name: group.name,
                isOrganizer: false,
                memberCount: group.memberCount,
              },
            ]
          : [],
        nextCursor: null,
      });
    }),
  );
  return state;
}

export const secretDetail = "Internal detail that must never be shown";

/** A problem response whose text is never meant to reach the page. */
export function problemResponse(
  type: string,
  status: number,
  options: { pointer?: string; retryAfter?: string } = {},
) {
  return HttpResponse.json(
    {
      type: `urn:tripmind:problem:${type}`,
      title: secretDetail,
      status,
      detail: secretDetail,
      ...(options.pointer
        ? {
            errors: [
              {
                pointer: options.pointer,
                code: "invalid",
                message: secretDetail,
              },
            ],
          }
        : {}),
    },
    {
      status,
      headers: {
        "Content-Type": "application/problem+json",
        ...(options.retryAfter ? { "Retry-After": options.retryAfter } : {}),
      },
    },
  );
}
