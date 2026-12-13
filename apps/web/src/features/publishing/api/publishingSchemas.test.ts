import { describe, expect, it } from "vitest";
import { postSchema } from "./publishingSchemas";

const basePost = {
  postId: "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24",
  kind: "promotion" as const,
  revision: 1,
  author: { displayName: "Saigon Bites", avatarUrl: null },
  content: { type: "doc", content: [{ type: "paragraph" }] },
  publishedAt: "2026-12-13T07:30:00Z",
  editedAt: null,
  likeCount: 2,
  commentCount: 1,
  viewer: null,
};

describe("postSchema", () => {
  it("accepts a promotion post with 0 to 4 valid images", () => {
    const parsed = postSchema.parse({
      ...basePost,
      images: [
        {
          imageId: "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b01",
          url: "https://media.example.test/promotions/1.jpg",
        },
        {
          imageId: "3d9e5b21-0f4c-4e8d-9b23-6a7f8e9d0c12",
          url: "https://media.example.test/promotions/2.webp",
        },
      ],
    });

    expect(parsed.images).toHaveLength(2);
    expect(parsed.images?.[0]?.imageId).toBe(
      "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b01",
    );
  });

  it("remains backward-compatible when images is omitted on a moment", () => {
    const parsed = postSchema.parse({
      ...basePost,
      kind: "moment",
    });

    expect(parsed.images).toBeUndefined();
  });

  it("rejects more than 4 images", () => {
    const fiveImages = Array.from({ length: 5 }, (_, index) => ({
      imageId: `2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b0${index}`,
      url: `https://media.example.test/promotions/${index}.jpg`,
    }));

    expect(() =>
      postSchema.parse({ ...basePost, images: fiveImages }),
    ).toThrow();
  });
});
