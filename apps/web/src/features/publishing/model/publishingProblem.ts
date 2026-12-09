import { ApiError } from "@/shared/api";

export type PublishingProblem =
  | { kind: "invalidListQuery" }
  | { kind: "unauthenticated" }
  | { kind: "accessDenied" }
  | { kind: "postNotFound" }
  | { kind: "invalidContent"; code: "required" | "tooLong" | "invalid" }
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
  if (is("post-not-found", 404)) return { kind: "postNotFound" };
  if (is("invalid-input", 422)) {
    const field = problem.errors?.find(
      ({ pointer }) =>
        pointer === "/content" || pointer.startsWith("/content/"),
    );
    const code = field?.code;
    if (code === "required" || code === "tooLong" || code === "invalid")
      return { kind: "invalidContent", code };
  }
  return { kind: "error" };
}
