import { z } from "zod";
import { ApiError, type HttpClient } from "@/shared/api";
import {
  toSearchParams,
  type DiscoveryQuery,
  type SearchParamOptions,
} from "../model/discoveryQuery";
import {
  placeFilterOptionsSchema,
  searchPlacesResponseSchema,
  type PlaceFilterOptions,
  type SearchPlacesResponse,
} from "../model/placeSchema";

const PROBLEM_INVALID_QUERY = "urn:tripmind:problem:invalid-place-query";
const PROBLEM_STALE_CURSOR = "urn:tripmind:problem:stale-place-cursor";
const PROBLEM_UNAVAILABLE = "urn:tripmind:problem:places-unavailable";

export type PlacesErrorKind =
  | "invalidQuery"
  | "staleCursor"
  | "unavailable"
  | "server"
  | "network"
  | "invalidResponse";

const invalidParametersSchema = z.array(
  z.object({ name: z.string(), code: z.string(), message: z.string() }),
);

export type InvalidQueryParameter = z.infer<
  typeof invalidParametersSchema
>[number];

/** A failed discovery request, decoded into the kinds the page recovers from. */
export class PlacesApiError extends Error {
  readonly kind: PlacesErrorKind;
  readonly status?: number;
  readonly invalidParameters: readonly InvalidQueryParameter[];

  constructor(
    kind: PlacesErrorKind,
    message: string,
    details: {
      status?: number;
      invalidParameters?: readonly InvalidQueryParameter[];
      cause?: unknown;
    } = {},
  ) {
    super(message, { cause: details.cause });
    this.name = "PlacesApiError";
    this.kind = kind;
    this.status = details.status;
    this.invalidParameters = details.invalidParameters ?? [];
  }
}

function decodeApiError(error: ApiError): PlacesApiError {
  const { problem, status } = error;

  if (status === 400 && problem.type === PROBLEM_INVALID_QUERY) {
    const parsed = invalidParametersSchema.safeParse(problem.invalidParameters);
    return new PlacesApiError("invalidQuery", problem.detail, {
      status,
      invalidParameters: parsed.success ? parsed.data : [],
      cause: error,
    });
  }
  if (status === 400 && problem.type === PROBLEM_STALE_CURSOR) {
    return new PlacesApiError("staleCursor", problem.detail, {
      status,
      cause: error,
    });
  }
  if (status === 503 && problem.type === PROBLEM_UNAVAILABLE) {
    return new PlacesApiError("unavailable", problem.detail, {
      status,
      cause: error,
    });
  }
  return new PlacesApiError("server", problem.detail, {
    status,
    cause: error,
  });
}

function isAbort(error: unknown, signal?: AbortSignal): boolean {
  return (
    signal?.aborted === true ||
    (typeof error === "object" &&
      error !== null &&
      "name" in error &&
      error.name === "AbortError")
  );
}

/**
 * Public read: no credentials are sent, so results never depend on a session.
 * Cancellation is passed through unchanged for the caller to ignore.
 */
async function requestPublic<T>(
  httpClient: HttpClient,
  path: string,
  schema: z.ZodType<T>,
  signal?: AbortSignal,
): Promise<T> {
  let body: unknown;
  try {
    body = await httpClient.request<unknown>(path, { signal });
  } catch (error) {
    if (isAbort(error, signal)) throw error;
    if (error instanceof ApiError) throw decodeApiError(error);
    throw new PlacesApiError("network", "The request could not be sent.", {
      cause: error,
    });
  }

  const parsed = schema.safeParse(body);
  if (!parsed.success) {
    throw new PlacesApiError(
      "invalidResponse",
      "The response does not match the contract.",
      { cause: parsed.error },
    );
  }
  return parsed.data;
}

export function searchPlaces(
  httpClient: HttpClient,
  query: DiscoveryQuery,
  options: SearchParamOptions & { signal?: AbortSignal },
): Promise<SearchPlacesResponse> {
  const { signal, ...paramOptions } = options;
  const search = toSearchParams(query, paramOptions).toString();
  return requestPublic(
    httpClient,
    `/places?${search}`,
    searchPlacesResponseSchema,
    signal,
  );
}

export function getPlaceFilterOptions(
  httpClient: HttpClient,
  options: { signal?: AbortSignal } = {},
): Promise<PlaceFilterOptions> {
  return requestPublic(
    httpClient,
    "/place-filter-options",
    placeFilterOptionsSchema,
    options.signal,
  );
}
