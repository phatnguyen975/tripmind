import { ApiError } from "@/shared/api";
import {
  adminPromotionDetailSchema,
  postSchema,
  type AdminPromotionDetail,
  type Post,
} from "../api/publishingSchemas";

export type PublishingProblem =
  | { kind: "invalidListQuery" }
  | { kind: "unauthenticated" }
  | { kind: "accessDenied" }
  | { kind: "notAuthor" }
  | { kind: "postNotFound" }
  | { kind: "commentNotFound" }
  | { kind: "invalidContent"; code: "required" | "tooLong" | "invalid" }
  | { kind: "staleRevision"; current: Post }
  | { kind: "staleAdminPromotion"; current: AdminPromotionDetail }
  | { kind: "ownerSuspended" }
  | { kind: "stateConflict" }
  | { kind: "error" };

const problemType = (name: string) => `urn:tripmind:problem:${name}`;

/**
 * Decodes a failed publishing request into the outcome a screen recovers
 * from. Only the documented problems are recognized; anything else,
 * including a network failure or an unexpected body, is a service error.
 */
export function describePublishingProblem(error: unknown): PublishingProblem {
  if (!(error instanceof ApiError)) return { kind: "error" };
  const { status, problem } = error;
  if (status === 401) return { kind: "unauthenticated" };
  const is = (name: string, expected: number) =>
    status === expected && problem.type === problemType(name);
  if (is("invalid-post-list-query", 400)) return { kind: "invalidListQuery" };
  if (is("access-denied", 403)) return { kind: "accessDenied" };
  if (is("not-author", 403)) return { kind: "notAuthor" };
  if (is("post-not-found", 404)) return { kind: "postNotFound" };
  if (is("comment-not-found", 404)) return { kind: "commentNotFound" };
  if (is("post-revision-stale", 409)) {
    const current = postSchema.safeParse(problem.currentPost);
    if (
      current.success &&
      current.data.kind === "moment" &&
      current.data.content.type === "doc"
    ) {
      return { kind: "staleRevision", current: current.data };
    }
    const currentAdmin = adminPromotionDetailSchema.safeParse(
      problem.currentPromotion,
    );
    if (currentAdmin.success) {
      return { kind: "staleAdminPromotion", current: currentAdmin.data };
    }
  }
  if (is("promotion-owner-suspended", 409)) return { kind: "ownerSuspended" };
  if (is("promotion-state-conflict", 409)) return { kind: "stateConflict" };
  if (is("invalid-input", 422)) {
    const field = problem.errors?.find(
      ({ pointer }) =>
        pointer === "/text" ||
        pointer === "/content" ||
        pointer.startsWith("/content/"),
    );
    const code = field?.code;
    if (code === "required" || code === "tooLong" || code === "invalid")
      return { kind: "invalidContent", code };
  }
  return { kind: "error" };
}
