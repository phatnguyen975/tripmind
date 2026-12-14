import { http, HttpResponse } from "msw";
import { api } from "./publishing.ts";
import { server } from "./server.ts";

export const historyUrl = `${api}/admin/agent-usage-limit-changes`;

/** One recorded change; `n` orders them, a larger `n` being older. */
export function change(n: number, scope: "individual" | "group") {
  return {
    changeId: `9a8b7c6d-5e4f-4a3b-8c2d-${String(n).padStart(12, "0")}`,
    scope,
    previousLimit: 20 + n,
    newLimit: 19 + n,
    revision: 30 - n,
    changedAt: `2026-12-${String(21 - n).padStart(2, "0")}T02:15:00Z`,
    changedBy: { accountId: "admin-1", displayName: `Admin ${n}` },
  };
}

export type Change = ReturnType<typeof change>;

export interface HistoryRequest {
  scope: string | null;
  cursor: string | null;
  limit: string | null;
  authorization: string | null;
}

/**
 * Serves `changes` filtered by scope, `limit` at a time: the cursor names the
 * index of the next change. `respond` may answer a request instead. Returns
 * the requests it received.
 */
export function serveHistory(
  changes: Change[] = [],
  respond?: (request: HistoryRequest) => Response | undefined,
) {
  const requests: HistoryRequest[] = [];
  server.use(
    http.get(historyUrl, ({ request }) => {
      const url = new URL(request.url);
      const received = {
        scope: url.searchParams.get("scope"),
        cursor: url.searchParams.get("cursor"),
        limit: url.searchParams.get("limit"),
        authorization: request.headers.get("Authorization"),
      };
      requests.push(received);
      const override = respond?.(received);
      if (override) return override;
      const matching = changes.filter(
        (item) => received.scope === null || item.scope === received.scope,
      );
      const start =
        received.cursor === null ? 0 : Number(received.cursor.slice(1));
      const end = start + Number(received.limit);
      return HttpResponse.json({
        items: matching.slice(start, end),
        nextCursor: end < matching.length ? `c${end}` : null,
      });
    }),
  );
  return requests;
}

export interface ChangeRequest {
  scope: string;
  body: { dailyLimit: number; revision: number };
  authorization: string | null;
}

/** Answers limit changes with `respond`. Returns the requests it received. */
export function serveLimitChange(
  respond: (request: ChangeRequest) => Response | Promise<Response>,
) {
  const requests: ChangeRequest[] = [];
  server.use(
    http.put(
      `${api}/admin/agent-usage-limits/:scope`,
      async ({ request, params }) => {
        const received = {
          scope: String(params.scope),
          body: (await request.json()) as ChangeRequest["body"],
          authorization: request.headers.get("Authorization"),
        };
        requests.push(received);
        return respond(received);
      },
    ),
  );
  return requests;
}
