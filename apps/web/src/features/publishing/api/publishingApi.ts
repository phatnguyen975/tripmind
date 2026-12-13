import type { HttpClient } from "@/shared/api";
import {
  likeStateSchema,
  commentPageSchema,
  commentWriteSchema,
  postPageSchema,
  postSchema,
  businessPromotionDetailSchema,
  businessPromotionPageSchema,
  adminPromotionDetailSchema,
  adminPromotionPageSchema,
  type LikeState,
  type CommentPage,
  type Comment,
  type Post,
  type PostPage,
  type RichTextDocument,
  type PromotionState,
  type BusinessPromotionDetail,
  type BusinessPromotionPage,
  type AdminPromotionDetail,
  type AdminPromotionPage,
} from "./publishingSchemas";

/** Posts per feed page, as the approved feed shows them. */
export const FEED_PAGE_SIZE = 10;

/**
 * Reads carry the viewer's `viewer` state, so each identity has its own
 * cache entries and a signed-out read is never shown to a member.
 */
export const publishingQueryKeys = {
  all: ["publishing"] as const,
  feed: (viewerKey: string) => ["publishing", viewerKey, "feed"] as const,
  post: (viewerKey: string, postId: string) =>
    ["publishing", viewerKey, "post", postId] as const,
  comments: (viewerKey: string, postId: string) =>
    ["publishing", viewerKey, "post", postId, "comments"] as const,
  promotions: (viewerKey: string, state: PromotionState | "all") =>
    ["publishing", viewerKey, "promotions", state] as const,
  promotion: (viewerKey: string, postId: string) =>
    ["publishing", viewerKey, "promotion", postId] as const,
  adminPromotions: (viewerKey: string, state: PromotionState | "all") =>
    ["publishing", viewerKey, "adminPromotions", state] as const,
  adminPromotion: (viewerKey: string, postId: string) =>
    ["publishing", viewerKey, "adminPromotion", postId] as const,
};

/** The cache identity of a reader: the account, or signed out. */
export function viewerKey(accountId: string | null | undefined): string {
  return accountId ? `account:${accountId}` : "signed-out";
}

const postPath = (postId: string) => `/posts/${encodeURIComponent(postId)}`;

export async function listComments(
  client: HttpClient,
  postId: string,
  {
    cursor = null,
    signal,
  }: { cursor?: string | null; signal?: AbortSignal } = {},
): Promise<CommentPage> {
  const params = new URLSearchParams({ limit: String(FEED_PAGE_SIZE) });
  if (cursor !== null) params.set("cursor", cursor);
  return commentPageSchema.parse(
    await client.request<unknown>(`${postPath(postId)}/comments?${params}`, {
      auth: true,
      signal,
    }),
  );
}

export async function addComment(
  client: HttpClient,
  postId: string,
  text: string,
  key: string,
): Promise<Comment> {
  return commentWriteSchema.parse(
    await client.request<unknown>(`${postPath(postId)}/comments`, {
      method: "POST",
      auth: true,
      headers: { "Idempotency-Key": key },
      body: { text },
    }),
  );
}

export async function deleteComment(
  client: HttpClient,
  postId: string,
  commentId: string,
): Promise<void> {
  await client.request<void>(
    `${postPath(postId)}/comments/${encodeURIComponent(commentId)}`,
    { method: "DELETE", auth: true },
  );
}

// Reads are public. The token is sent when a session exists, so an active
// account receives its `viewer` state; the server never rejects a read for
// its token.

export async function listPosts(
  client: HttpClient,
  { cursor = null, signal }: { cursor?: string | null; signal?: AbortSignal },
): Promise<PostPage> {
  const params = new URLSearchParams({ limit: String(FEED_PAGE_SIZE) });
  if (cursor !== null) params.set("cursor", cursor);
  return postPageSchema.parse(
    await client.request<unknown>(`/posts?${params}`, { auth: true, signal }),
  );
}

export async function getPost(
  client: HttpClient,
  postId: string,
  signal?: AbortSignal,
): Promise<Post> {
  return postSchema.parse(
    await client.request<unknown>(postPath(postId), { auth: true, signal }),
  );
}

export async function publishMoment(
  client: HttpClient,
  content: RichTextDocument,
  key: string,
  signal?: AbortSignal,
): Promise<Post> {
  return postSchema.parse(
    await client.request<unknown>("/moments", {
      method: "POST",
      auth: true,
      headers: { "Idempotency-Key": key },
      body: { content },
      signal,
    }),
  );
}

export async function withdrawMoment(
  client: HttpClient,
  postId: string,
  signal: AbortSignal,
): Promise<void> {
  await client.request<void>(`/moments/${encodeURIComponent(postId)}`, {
    method: "DELETE",
    auth: true,
    signal,
  });
}

export async function editMoment(
  client: HttpClient,
  postId: string,
  revision: number,
  content: RichTextDocument,
  signal: AbortSignal,
): Promise<Post> {
  return postSchema.parse(
    await client.request<unknown>(`/moments/${encodeURIComponent(postId)}`, {
      method: "PUT",
      auth: true,
      body: { revision, content },
      signal,
    }),
  );
}

/** Likes are idempotent, so a like or unlike can be retried freely. */
export async function likePost(
  client: HttpClient,
  postId: string,
): Promise<LikeState> {
  return likeStateSchema.parse(
    await client.request<unknown>(`${postPath(postId)}/my-like`, {
      method: "PUT",
      auth: true,
    }),
  );
}

export async function unlikePost(
  client: HttpClient,
  postId: string,
): Promise<LikeState> {
  return likeStateSchema.parse(
    await client.request<unknown>(`${postPath(postId)}/my-like`, {
      method: "DELETE",
      auth: true,
    }),
  );
}

export async function listMyPromotions(
  client: HttpClient,
  {
    state,
    cursor = null,
    signal,
  }: {
    state?: PromotionState | "all";
    cursor?: string | null;
    signal?: AbortSignal;
  } = {},
): Promise<BusinessPromotionPage> {
  const params = new URLSearchParams({ limit: String(FEED_PAGE_SIZE) });
  if (state && state !== "all") params.set("state", state);
  if (cursor !== null) params.set("cursor", cursor);
  return businessPromotionPageSchema.parse(
    await client.request<unknown>(`/promotions?${params}`, {
      auth: true,
      signal,
    }),
  );
}

export async function createPromotion(
  client: HttpClient,
  {
    content,
    images,
    key,
    signal,
  }: {
    content: RichTextDocument;
    images: readonly File[];
    key: string;
    signal?: AbortSignal;
  },
): Promise<BusinessPromotionDetail> {
  const formData = new FormData();
  formData.append("content", JSON.stringify(content));
  for (const file of images) {
    formData.append("images", file);
  }
  return businessPromotionDetailSchema.parse(
    await client.request<unknown>("/promotions", {
      method: "POST",
      auth: true,
      headers: { "Idempotency-Key": key },
      body: formData,
      signal,
    }),
  );
}

export async function getMyPromotion(
  client: HttpClient,
  postId: string,
  signal?: AbortSignal,
): Promise<BusinessPromotionDetail> {
  return businessPromotionDetailSchema.parse(
    await client.request<unknown>(`/promotions/${encodeURIComponent(postId)}`, {
      auth: true,
      signal,
    }),
  );
}

export async function editPromotion(
  client: HttpClient,
  {
    postId,
    revision,
    content,
    retainedImageIds,
    images,
    signal,
  }: {
    postId: string;
    revision: number;
    content: RichTextDocument;
    retainedImageIds: readonly string[];
    images: readonly File[];
    signal?: AbortSignal;
  },
): Promise<BusinessPromotionDetail> {
  const formData = new FormData();
  formData.append("revision", String(revision));
  formData.append("content", JSON.stringify(content));
  formData.append("retainedImageIds", JSON.stringify(retainedImageIds));
  for (const file of images) {
    formData.append("images", file);
  }
  return businessPromotionDetailSchema.parse(
    await client.request<unknown>(`/promotions/${encodeURIComponent(postId)}`, {
      method: "PUT",
      auth: true,
      body: formData,
      signal,
    }),
  );
}

export async function withdrawPromotion(
  client: HttpClient,
  postId: string,
): Promise<void> {
  await client.request<void>(`/promotions/${encodeURIComponent(postId)}`, {
    method: "DELETE",
    auth: true,
  });
}

export async function listAdminPromotions(
  client: HttpClient,
  {
    state = "pending_review",
    cursor = null,
    signal,
  }: {
    state?: PromotionState | "all";
    cursor?: string | null;
    signal?: AbortSignal;
  } = {},
): Promise<AdminPromotionPage> {
  const params = new URLSearchParams({
    limit: String(FEED_PAGE_SIZE),
    state,
  });
  if (cursor !== null) params.set("cursor", cursor);
  return adminPromotionPageSchema.parse(
    await client.request<unknown>(`/admin/promotions?${params}`, {
      auth: true,
      signal,
    }),
  );
}

export async function getAdminPromotion(
  client: HttpClient,
  postId: string,
  signal?: AbortSignal,
): Promise<AdminPromotionDetail> {
  return adminPromotionDetailSchema.parse(
    await client.request<unknown>(
      `/admin/promotions/${encodeURIComponent(postId)}`,
      {
        auth: true,
        signal,
      },
    ),
  );
}

export async function approvePromotion(
  client: HttpClient,
  {
    postId,
    revision,
    reason = null,
    signal,
  }: {
    postId: string;
    revision: number;
    reason?: string | null;
    signal?: AbortSignal;
  },
): Promise<AdminPromotionDetail> {
  return adminPromotionDetailSchema.parse(
    await client.request<unknown>(
      `/admin/promotions/${encodeURIComponent(postId)}/approval`,
      {
        method: "POST",
        auth: true,
        body: { revision, reason },
        signal,
      },
    ),
  );
}

export async function rejectPromotion(
  client: HttpClient,
  {
    postId,
    revision,
    reason,
    signal,
  }: {
    postId: string;
    revision: number;
    reason: string;
    signal?: AbortSignal;
  },
): Promise<AdminPromotionDetail> {
  return adminPromotionDetailSchema.parse(
    await client.request<unknown>(
      `/admin/promotions/${encodeURIComponent(postId)}/rejection`,
      {
        method: "POST",
        auth: true,
        body: { revision, reason },
        signal,
      },
    ),
  );
}

export async function removePromotion(
  client: HttpClient,
  {
    postId,
    revision,
    reason,
    signal,
  }: {
    postId: string;
    revision: number;
    reason: string;
    signal?: AbortSignal;
  },
): Promise<AdminPromotionDetail> {
  return adminPromotionDetailSchema.parse(
    await client.request<unknown>(
      `/admin/promotions/${encodeURIComponent(postId)}/removal`,
      {
        method: "POST",
        auth: true,
        body: { revision, reason },
        signal,
      },
    ),
  );
}
