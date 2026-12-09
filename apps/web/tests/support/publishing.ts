import { http, HttpResponse } from "msw";
import { post } from "./publishingFixtures.ts";
import { server } from "./server.ts";

export * from "./publishingFixtures.ts";

export const api = "http://127.0.0.1:8080";

export type Role = "member" | "business" | "admin";

export function problem(type: string, status: number, extra = {}) {
  return HttpResponse.json(
    {
      type: `urn:tripmind:problem:${type}`,
      title: "Problem",
      status,
      detail: "Problem",
      ...extra,
    },
    { status, headers: { "Cache-Control": "no-store" } },
  );
}

/** Restores a session for the account, or none when `role` is null. */
export function serveSession(
  role: Role | null,
  account: { id?: string; displayName?: string } = {},
) {
  server.use(
    http.post(`${api}/accounts/session/renewal`, () =>
      role === null
        ? problem("renewal-rejected", 401)
        : HttpResponse.json({
            outcome: "signedIn",
            accessToken: `${role}-token`,
            expiresIn: 3600,
            account: {
              id: account.id ?? `${role}-1`,
              role,
              displayName: account.displayName ?? "Minh",
              avatarUrl: null,
            },
          }),
    ),
  );
}

export interface FeedRequest {
  cursor: string | null;
  limit: string | null;
  authorization: string | null;
}

/**
 * Serves `posts` as the feed, `pageSize` at a time: the cursor names the
 * index of the next post. Returns the requests it received.
 */
export function serveFeed(
  posts: ReturnType<typeof post>[],
  { pageSize = 10 }: { pageSize?: number } = {},
) {
  const requests: FeedRequest[] = [];
  server.use(
    http.get(`${api}/posts`, ({ request }) => {
      const url = new URL(request.url);
      const cursor = url.searchParams.get("cursor");
      requests.push({
        cursor,
        limit: url.searchParams.get("limit"),
        authorization: request.headers.get("Authorization"),
      });
      const start = cursor === null ? 0 : Number(cursor.slice(1));
      const end = start + pageSize;
      return HttpResponse.json(
        {
          items: posts.slice(start, end),
          nextCursor: end < posts.length ? `c${end}` : null,
        },
        { headers: { "Cache-Control": "no-store" } },
      );
    }),
  );
  return requests;
}

/** Serves one post by id, or `respond`'s answer. Returns the requests. */
export function servePost(respond: ReturnType<typeof post> | (() => Response)) {
  const requests: { postId: string; authorization: string | null }[] = [];
  server.use(
    http.get(`${api}/posts/:postId`, ({ params, request }) => {
      requests.push({
        postId: String(params.postId),
        authorization: request.headers.get("Authorization"),
      });
      return typeof respond === "function"
        ? respond()
        : HttpResponse.json(respond, {
            headers: { "Cache-Control": "no-store" },
          });
    }),
  );
  return requests;
}
