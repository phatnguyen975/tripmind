import { http, HttpResponse } from "msw";
import { createElement } from "react";
import { useLocation } from "react-router";
import { server } from "./server.ts";
import { api } from "./groups.ts";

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
