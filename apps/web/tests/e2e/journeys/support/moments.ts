import { randomUUID } from "node:crypto";
import { getJourneyEnv } from "./journeyHarness.js";

export interface MomentsResponse<T> {
  status: number;
  headers: Headers;
  body: T;
}

/**
 * Sends a publishing request over HTTP, with a member's access token when
 * one is given. Writes that need it get a fresh `Idempotency-Key` unless the
 * caller passes one.
 */
export async function momentsApi<T = unknown>(
  token: string | null,
  method: string,
  path: string,
  options: { body?: unknown; idempotencyKey?: string } = {},
): Promise<MomentsResponse<T>> {
  const { apiUrl } = getJourneyEnv();
  const headers: Record<string, string> = {};
  if (token) headers.Authorization = `Bearer ${token}`;
  if (options.body !== undefined) headers["Content-Type"] = "application/json";
  if (options.idempotencyKey) {
    headers["Idempotency-Key"] = options.idempotencyKey;
  }
  const res = await fetch(`${apiUrl}${path}`, {
    method,
    headers,
    body: options.body === undefined ? undefined : JSON.stringify(options.body),
  });
  const text = await res.text();
  return {
    status: res.status,
    headers: res.headers,
    body: (text ? JSON.parse(text) : null) as T,
  };
}

export interface MomentPost {
  postId: string;
  kind: "moment" | "promotion";
  revision: number;
  author: { displayName: string; avatarUrl: string | null };
  content: Record<string, unknown>;
  publishedAt: string;
  editedAt: string | null;
  likeCount: number;
  commentCount: number;
  viewer: { likedByMe: boolean; canEdit: boolean; canWithdraw: boolean } | null;
}

export interface MomentComment {
  commentId: string;
  author: { displayName: string; avatarUrl: string | null };
  text: string;
  createdAt: string;
  viewer: { canDelete: boolean } | null;
}

/** A single-paragraph rich-text document. */
export function paragraphDocument(text: string): Record<string, unknown> {
  return {
    type: "doc",
    content: [{ type: "paragraph", content: [{ type: "text", text }] }],
  };
}

/** Publishes a plain moment over HTTP for setup and returns it. */
export async function publishMomentOverHttp(
  token: string,
  text: string,
): Promise<MomentPost> {
  const res = await momentsApi<MomentPost>(token, "POST", "/moments", {
    body: { content: paragraphDocument(text) },
    idempotencyKey: randomUUID(),
  });
  if (res.status !== 201) {
    throw new Error(`publishMomentOverHttp failed with status ${res.status}`);
  }
  return res.body;
}

/** Likes a post over HTTP for setup. */
export async function likeOverHttp(
  token: string,
  postId: string,
): Promise<void> {
  const res = await momentsApi(token, "PUT", `/posts/${postId}/my-like`);
  if (res.status !== 200) {
    throw new Error(`likeOverHttp failed with status ${res.status}`);
  }
}

/** Comments on a post over HTTP for setup and returns the comment. */
export async function commentOverHttp(
  token: string,
  postId: string,
  text: string,
): Promise<MomentComment> {
  const res = await momentsApi<MomentComment>(
    token,
    "POST",
    `/posts/${postId}/comments`,
    { body: { text }, idempotencyKey: randomUUID() },
  );
  if (res.status !== 201) {
    throw new Error(`commentOverHttp failed with status ${res.status}`);
  }
  return res.body;
}
