import type { Page } from "@playwright/test";
import { post } from "../../support/publishingFixtures.ts";

export type FeedPost = ReturnType<typeof post>;

/** Signs the browser out: session renewal is refused. */
export async function mockSignedOut(page: Page) {
  await page.route("**/accounts/session/renewal", (route) =>
    route.fulfill({
      status: 401,
      contentType: "application/problem+json",
      json: {
        type: "urn:tripmind:problem:renewal-rejected",
        title: "Sign in again",
        status: 401,
        detail: "Sign in again.",
      },
    }),
  );
}

/** Serves `posts` as the feed, ten at a time, or a server error. */
export async function mockFeed(page: Page, posts: FeedPost[] | "error") {
  await page.route("**/posts?*", (route) => {
    if (posts === "error") {
      return route.fulfill({
        status: 500,
        contentType: "application/problem+json",
        json: {
          type: "urn:tripmind:problem:internal-error",
          title: "Problem",
          status: 500,
          detail: "Problem",
        },
      });
    }
    const cursor = new URL(route.request().url()).searchParams.get("cursor");
    const start = cursor === null ? 0 : Number(cursor.slice(1));
    const end = start + 10;
    return route.fulfill({
      json: {
        items: posts.slice(start, end),
        nextCursor: end < posts.length ? `c${end}` : null,
      },
    });
  });
}

/** Signs the browser in as an active account of `role`. */
export async function mockSignedIn(page: Page, role = "member") {
  await page.route("**/accounts/session/renewal", (route) =>
    route.fulfill({
      json: {
        outcome: "signedIn",
        accessToken: "test",
        expiresIn: 3600,
        account: {
          id: `${role}-1`,
          role,
          displayName: "Minh",
          avatarUrl: null,
        },
      },
    }),
  );
}

/** Answers likes and unlikes from the counts in `posts`. */
export async function mockLikes(page: Page, posts: FeedPost[]) {
  const states = new Map(
    posts.map((item) => [
      item.postId,
      { likeCount: item.likeCount, likedByMe: item.viewer?.likedByMe ?? false },
    ]),
  );
  await page.route("**/posts/*/my-like", (route) => {
    const postId = route.request().url().split("/").at(-2)!;
    const like = route.request().method() === "PUT";
    const state = states.get(postId)!;
    if (state.likedByMe !== like) {
      state.likeCount += like ? 1 : -1;
      state.likedByMe = like;
    }
    return route.fulfill({ json: { postId, ...state } });
  });
}

/** Serves one post at /posts/{postId}, or the not-found problem. */
export async function mockPost(page: Page, item: FeedPost | "not-found") {
  await page.route("**/posts/*/comments?*", (route) =>
    route.fulfill({ json: { items: [], nextCursor: null } }),
  );
  await page.route("**/posts/*", (route) =>
    item === "not-found"
      ? route.fulfill({
          status: 404,
          contentType: "application/problem+json",
          json: {
            type: "urn:tripmind:problem:post-not-found",
            title: "Moment not found",
            status: 404,
            detail: "This moment is no longer shown.",
          },
        })
      : route.fulfill({ json: item }),
  );
}
