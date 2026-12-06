import { ApiError } from "@/shared/api";

export type JoinFailure =
  | { kind: "unusable" }
  | { kind: "full" }
  | { kind: "ineligible" }
  | { kind: "expired" }
  | { kind: "rateLimited"; seconds: number | undefined }
  | { kind: "service" };

const problem = (name: string) => `urn:tripmind:problem:${name}`;

/**
 * Sorts a failed preview or join into the state the page shows. Only the
 * status, the problem type and the pointer decide it; the problem's own text
 * is never shown. Anything else, including a response that does not parse or
 * no response at all, is a service error.
 */
export function classifyJoinFailure(error: unknown): JoinFailure {
  if (!(error instanceof ApiError)) return { kind: "service" };
  const { status, problem: body } = error;
  if (status === 401) return { kind: "expired" };
  if (status === 403 && body.type === problem("access-denied"))
    return { kind: "ineligible" };
  if (status === 404 && body.type === problem("invitation-unusable"))
    return { kind: "unusable" };
  if (status === 409 && body.type === problem("group-full"))
    return { kind: "full" };
  if (
    status === 422 &&
    body.errors?.some((fieldError) => fieldError.pointer === "/token")
  )
    return { kind: "unusable" };
  if (status === 429)
    return { kind: "rateLimited", seconds: error.retryAfterSeconds };
  return { kind: "service" };
}
