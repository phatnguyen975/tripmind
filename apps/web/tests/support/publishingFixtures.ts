// Contract-shaped publishing fixtures, shared by component tests and
// browser tests. They import nothing, so Playwright can load them.

export const lanMomentId = "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24";
export const minhMomentId = "6c8e0a2b-4d6f-4b8c-8e2a-3f5b7d9f1b35";

/** Post ids for generated feeds: post 1 is the newest. */
export function postUuid(n: number) {
  return `7d9f1b3c-5e7a-4c9d-9f3b-${String(n).padStart(12, "0")}`;
}

export const paragraph = (text: string) => ({
  type: "doc",
  content: [{ type: "paragraph", content: [{ type: "text", text }] }],
});

export interface PostFixture {
  postId?: string;
  author?: string;
  avatarUrl?: string | null;
  content?: Record<string, unknown>;
  publishedAt?: string;
  editedAt?: string | null;
  revision?: number;
  likeCount?: number;
  commentCount?: number;
  viewer?: {
    likedByMe: boolean;
    canEdit: boolean;
    canWithdraw: boolean;
  } | null;
}

/** A contract-shaped post. Lan's moment, published at 09:00 local time. */
export function post(fixture: PostFixture = {}) {
  return {
    postId: fixture.postId ?? lanMomentId,
    kind: "moment",
    revision: fixture.revision ?? 1,
    author: {
      displayName: fixture.author ?? "Lan",
      avatarUrl: fixture.avatarUrl ?? null,
    },
    content: fixture.content ?? paragraph("Bánh mì at dawn in District 1"),
    publishedAt: fixture.publishedAt ?? "2026-12-09T02:00:00Z",
    editedAt: fixture.editedAt ?? null,
    likeCount: fixture.likeCount ?? 3,
    commentCount: fixture.commentCount ?? 2,
    viewer: fixture.viewer ?? null,
  };
}

/** Minh's moment, published at 08:00 local time, before Lan's. */
export function minhPost(fixture: PostFixture = {}) {
  return post({
    postId: minhMomentId,
    author: "Minh",
    content: paragraph("Cà phê sữa đá ở chợ Bến Thành"),
    publishedAt: "2026-12-09T01:00:00Z",
    likeCount: 0,
    commentCount: 0,
    ...fixture,
  });
}

/** `count` generated moments, newest first, one minute apart. */
export function generatedPosts(count: number) {
  return Array.from({ length: count }, (_, index) =>
    post({
      postId: postUuid(index + 1),
      author: `Author ${index + 1}`,
      content: paragraph(`Moment ${index + 1}`),
      publishedAt: new Date(
        Date.UTC(2026, 11, 9, 3, 0) - index * 60_000,
      ).toISOString(),
      likeCount: index,
      commentCount: 0,
    }),
  );
}

/** A moment using every supported format, with a long link that must wrap. */
export const richMoment = post({
  editedAt: "2026-12-09T04:00:00Z",
  content: {
    type: "doc",
    content: [
      {
        type: "heading",
        attrs: { level: 2 },
        content: [{ type: "text", text: "Breakfast walk" }],
      },
      {
        type: "paragraph",
        content: [
          { type: "text", text: "Bánh mì at dawn, " },
          {
            type: "text",
            text: "best in District 1",
            marks: [{ type: "bold" }],
          },
        ],
      },
      {
        type: "bulletList",
        content: [
          {
            type: "listItem",
            content: [
              {
                type: "paragraph",
                content: [
                  {
                    type: "text",
                    text: "https://example.com/a-very-long-food-stall-map-address-that-must-wrap",
                    marks: [
                      {
                        type: "link",
                        attrs: { href: "https://example.com/food" },
                      },
                    ],
                  },
                ],
              },
            ],
          },
        ],
      },
      {
        type: "blockquote",
        content: [
          { type: "paragraph", content: [{ type: "text", text: "Worth it." }] },
        ],
      },
    ],
  },
});
