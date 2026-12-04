import { z } from "zod";

export const fieldErrorSchema = z.object({
  pointer: z.string(),
  code: z.enum(["required", "invalid", "tooLong", "weakPassword"]),
  message: z.string(),
});

/**
 * RFC 9457 problem. Extension members that an operation adds, such as the
 * search problem's `invalidParameters`, are preserved for the owning feature
 * to decode.
 */
export const problemDetailsSchema = z.looseObject({
  type: z.string(),
  title: z.string(),
  status: z.number().int(),
  detail: z.string(),
  errors: z.array(fieldErrorSchema).optional(),
});

export type FieldError = z.infer<typeof fieldErrorSchema>;
export type ProblemDetails = z.infer<typeof problemDetailsSchema>;

/**
 * Typed HTTP API error carrying decoded RFC 9457 Problem Details.
 */
export class ApiError extends Error {
  readonly status: number;
  readonly problem: ProblemDetails;
  readonly retryAfterSeconds?: number;

  constructor(problem: ProblemDetails, retryAfterSeconds?: number) {
    super(problem.detail);
    this.name = "ApiError";
    this.status = problem.status;
    this.problem = problem;
    this.retryAfterSeconds = retryAfterSeconds;
  }
}

export function parseRetryAfterHeader(
  headerValue: string | null,
): number | undefined {
  if (!headerValue) return undefined;
  const trimmed = headerValue.trim();
  if (/^\d+$/.test(trimmed)) {
    const seconds = Number.parseInt(trimmed, 10);
    return Number.isFinite(seconds) ? seconds : undefined;
  }
  return undefined;
}

export async function parseProblemResponse(
  response: Response,
): Promise<ApiError> {
  const retryAfterSeconds = parseRetryAfterHeader(
    response.headers.get("Retry-After"),
  );
  try {
    const json: unknown = await response.json();
    const parsed = problemDetailsSchema.safeParse(json);
    if (parsed.success) {
      return new ApiError(parsed.data, retryAfterSeconds);
    }
  } catch {
    // Fall through to generic problem synthesis when body is not JSON
  }

  return new ApiError(
    {
      type: "about:blank",
      title: response.statusText || "Request failed",
      status: response.status,
      detail: response.statusText || "Request failed",
    },
    retryAfterSeconds,
  );
}
