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
