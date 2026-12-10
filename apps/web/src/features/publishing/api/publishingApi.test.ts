import { http, HttpResponse, type JsonBodyType } from "msw";
import { describe, expect, it } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import {
  api,
  lanMomentId,
  minhPost,
  paragraph,
  post,
  problem,
} from "../../../../tests/support/publishing";
import { server } from "../../../../tests/support/server";
import { describePublishingProblem } from "../model/publishingProblem";
import {
  getPost,
  likePost,
  listPosts,
  listComments,
  publishMoment,
  publishingQueryKeys,
  unlikePost,
  viewerKey,
} from "./publishingApi";

function client(token: string | null = null) {
  const sessionManager = createSessionManager({ baseUrl: api });
  if (token !== null) {
    sessionManager.setSession({
      outcome: "signedIn",
      accessToken: token,
      expiresIn: 3600,
      account: {
        id: "member-1",
        role: "member",
        displayName: "Minh",
        avatarUrl: null,
      },
    });
  }
  return createHttpClient({ baseUrl: api, sessionManager });
}

/** Records each request and answers with `body`. */
function capture(
  method: "get" | "put" | "delete",
  path: string,
  body: JsonBodyType,
) {
  const requests: Request[] = [];
  server.use(
    http[method](`${api}${path}`, ({ request }) => {
      requests.push(request);
      return HttpResponse.json(body, {
        headers: { "Cache-Control": "no-store" },
      });
    }),
  );
  return requests;
}

const liked = { likedByMe: true, canEdit: false, canWithdraw: false };

it("publishes authenticated content with the caller's idempotency key", async () => {
  const content = paragraph("A day in town");
  const saved = post({ content });
  const received: Array<{
    token: string | null;
    key: string | null;
    body: unknown;
  }> = [];
  server.use(
    http.post(`${api}/moments`, async ({ request }) => {
      received.push({
        token: request.headers.get("Authorization"),
        key: request.headers.get("Idempotency-Key"),
        body: await request.json(),
      });
      return HttpResponse.json(saved, { status: 201 });
    }),
  );
  const key = "moment-publish-request-1";
  await expect(
    publishMoment(client("member-token"), content, key),
  ).resolves.toEqual(saved);
  expect(received).toEqual([
    { token: "Bearer member-token", key, body: { content: saved.content } },
  ]);
});

describe("publishing schemas", () => {
  it("reads a feed page with signed-out and viewer posts, keeping their content", async () => {
    capture("get", "/posts", {
      items: [post({ viewer: liked }), minhPost()],
      nextCursor: "eyJwIjoiMjAyNi0xMi0wOVQwMjowMDowMFoifQ",
    });
    const page = await listPosts(client(), {});
    expect(page.nextCursor).toBe("eyJwIjoiMjAyNi0xMi0wOVQwMjowMDowMFoifQ");
    expect(page.items.map((item) => item.author.displayName)).toEqual([
      "Lan",
      "Minh",
    ]);
    expect(page.items[0]!.viewer).toEqual(liked);
    expect(page.items[1]!.viewer).toBeNull();
    expect(page.items[0]!.content).toEqual(post().content);
  });

  it("accepts a post whose content has a node outside the supported subset", async () => {
    const content = {
      type: "doc",
      content: [{ type: "image", attrs: { src: "https://example.com/x.png" } }],
    };
    capture("get", `/posts/${lanMomentId}`, post({ content }));
    expect((await getPost(client(), lanMomentId)).content).toEqual(content);
  });

  it("falls back to the default avatar for an address that is not http(s)", async () => {
    capture("get", `/posts/${lanMomentId}`, {
      ...post(),
      author: { displayName: "Lan", avatarUrl: "javascript:alert(1)" },
    });
    expect((await getPost(client(), lanMomentId)).author.avatarUrl).toBeNull();
  });

  it("keeps other fields of a real body from causing a rejection", async () => {
    capture("get", `/posts/${lanMomentId}`, { ...post(), extra: true });
    await expect(getPost(client(), lanMomentId)).resolves.toMatchObject({
      postId: lanMomentId,
      editedAt: null,
    });
  });

  it("rejects a body without the documented envelope", async () => {
    capture("get", `/posts/${lanMomentId}`, { ...post(), likeCount: -1 });
    await expect(getPost(client(), lanMomentId)).rejects.toThrow();
  });
});

describe("publishing calls", () => {
  it("reads comment pages with an encoded post ID, cursor and viewer auth", async () => {
    const requests = capture("get", `/posts/a%2Fb/comments`, {
      items: [],
      nextCursor: null,
    });
    await listComments(client("member-token"), "a/b", { cursor: "a+b/c=" });
    const url = new URL(requests[0]!.url);
    expect(url.pathname).toBe("/posts/a%2Fb/comments");
    expect(url.searchParams.get("cursor")).toBe("a+b/c=");
    expect(url.searchParams.get("limit")).toBe("10");
    expect(requests[0]!.headers.get("Authorization")).toBe(
      "Bearer member-token",
    );
  });
  it("reads the first feed page with ten posts and no cursor", async () => {
    const requests = capture("get", "/posts", { items: [], nextCursor: null });
    await listPosts(client(), {});
    const url = new URL(requests[0]!.url);
    expect(Object.fromEntries(url.searchParams)).toEqual({ limit: "10" });
    expect(requests[0]!.headers.get("Authorization")).toBeNull();
  });

  it("follows the cursor unchanged and sends the token when signed in", async () => {
    const requests = capture("get", "/posts", { items: [], nextCursor: null });
    await listPosts(client("member-token"), { cursor: "a+b/c=" });
    const url = new URL(requests[0]!.url);
    expect(url.searchParams.get("cursor")).toBe("a+b/c=");
    expect(url.searchParams.get("limit")).toBe("10");
    expect(requests[0]!.headers.get("Authorization")).toBe(
      "Bearer member-token",
    );
  });

  it("reads one post by its encoded identifier", async () => {
    const requests = capture("get", "/posts/:id", post());
    await expect(getPost(client("member-token"), "a/b")).resolves.toBeTruthy();
    expect(new URL(requests[0]!.url).pathname).toBe("/posts/a%2Fb");
    expect(requests[0]!.headers.get("Authorization")).toBe(
      "Bearer member-token",
    );
  });

  it("likes and unlikes through my-like and yields the like state", async () => {
    const puts = capture("put", `/posts/${lanMomentId}/my-like`, {
      postId: lanMomentId,
      likeCount: 3,
      likedByMe: true,
    });
    const deletes = capture("delete", `/posts/${lanMomentId}/my-like`, {
      postId: lanMomentId,
      likeCount: 2,
      likedByMe: false,
    });
    await expect(
      likePost(client("member-token"), lanMomentId),
    ).resolves.toEqual({ postId: lanMomentId, likeCount: 3, likedByMe: true });
    await expect(
      unlikePost(client("member-token"), lanMomentId),
    ).resolves.toEqual({ postId: lanMomentId, likeCount: 2, likedByMe: false });
    expect(puts[0]!.headers.get("Authorization")).toBe("Bearer member-token");
    expect(deletes[0]!.headers.get("Authorization")).toBe(
      "Bearer member-token",
    );
  });

  it("keys reads by the viewer, so signed-out and member reads never share a cache entry", () => {
    expect(viewerKey(null)).toBe("signed-out");
    expect(viewerKey("member-1")).toBe("account:member-1");
    expect(publishingQueryKeys.feed(viewerKey(null))).not.toEqual(
      publishingQueryKeys.feed(viewerKey("member-1")),
    );
    expect(
      publishingQueryKeys.post(viewerKey("member-1"), lanMomentId),
    ).toEqual(["publishing", "account:member-1", "post", lanMomentId]);
  });
});

describe("publishing problems", () => {
  async function failure(response: () => Response) {
    server.use(http.put(`${api}/posts/:id/my-like`, response));
    return likePost(client("member-token"), lanMomentId).then(
      () => {
        throw new Error("Expected the like to fail.");
      },
      (error: unknown) => describePublishingProblem(error),
    );
  }

  it.each([
    ["invalid-post-list-query", 400, "invalidListQuery"],
    ["access-denied", 403, "accessDenied"],
    ["post-not-found", 404, "postNotFound"],
    ["internal-error", 500, "error"],
  ])("maps %s (%i) to %s", async (type, status, kind) => {
    expect(await failure(() => problem(type, status))).toEqual({ kind });
  });

  it("maps a 401 to unauthenticated after the renewal fails", async () => {
    server.use(
      http.post(`${api}/accounts/session/renewal`, () =>
        problem("renewal-rejected", 401),
      ),
    );
    expect(await failure(() => problem("invalid-access-token", 401))).toEqual({
      kind: "unauthenticated",
    });
  });

  it.each([
    ["an undocumented type", () => problem("not-author", 404)],
    [
      "a body that is not a problem",
      () => HttpResponse.text("", { status: 502 }),
    ],
    ["a network failure", () => HttpResponse.error()],
  ])("treats %s as a service error", async (_, response) => {
    expect(await failure(response)).toEqual({ kind: "error" });
  });

  it("treats a response that breaks the like-state shape as a service error", async () => {
    server.use(
      http.put(`${api}/posts/:id/my-like`, () =>
        HttpResponse.json({ postId: lanMomentId, likeCount: 1 }),
      ),
    );
    const error = await likePost(client("member-token"), lanMomentId).catch(
      (caught: unknown) => caught,
    );
    expect(describePublishingProblem(error)).toEqual({ kind: "error" });
  });
});
