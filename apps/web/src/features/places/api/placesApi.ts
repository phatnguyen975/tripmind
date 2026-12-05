import {
  useInfiniteQuery,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { z } from "zod";
import { ApiError, type HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import {
  toSearchParams,
  type DiscoveryQuery,
  type SearchParamOptions,
} from "../model/discoveryQuery";
import {
  placeFilterOptionsSchema,
  searchPlacesResponseSchema,
  placeDetailsSchema,
  type PlaceDetails,
  type PlaceFilterOptions,
  type SearchPlacesResponse,
} from "../model/placeSchema";

const PROBLEM_INVALID_QUERY = "urn:tripmind:problem:invalid-place-query";
const PROBLEM_STALE_CURSOR = "urn:tripmind:problem:stale-place-cursor";
const PROBLEM_NOT_FOUND = "urn:tripmind:problem:place-not-found";
const PROBLEM_UNAVAILABLE = "urn:tripmind:problem:places-unavailable";

export type PlacesErrorKind =
  | "invalidQuery"
  | "staleCursor"
  | "notFound"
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
  if (status === 404 && problem.type === PROBLEM_NOT_FOUND) {
    return new PlacesApiError("notFound", problem.detail, {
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

/** One place of the active release. The ID is encoded, so `/` is sent as `%2F`. */
export function getPlace(
  httpClient: HttpClient,
  placeId: string,
  options: { signal?: AbortSignal } = {},
): Promise<PlaceDetails> {
  return requestPublic(
    httpClient,
    `/places/${encodeURIComponent(placeId)}`,
    placeDetailsSchema,
    options.signal,
  );
}

export const PLACE_PAGE_SIZE = 20;

export const placesQueryKeys = {
  all: ["places"] as const,
  filterOptions: ["places", "filter-options"] as const,
  detail: (placeId: string) => ["places", "detail", placeId] as const,
  search: (query: DiscoveryQuery, lang: SupportedLocale) =>
    ["places", "search", lang, query] as const,
};

/**
 * Pages of search results for one keyword, filter set and language. A page
 * list is never refetched as a whole: its cursors are only valid while the
 * release of the first page stays active, so recovery starts a new list.
 */
export function usePlaceSearch(
  httpClient: HttpClient,
  query: DiscoveryQuery,
  lang: SupportedLocale,
  /** Pages restored by Back to results, used only for the query they belong to. */
  restoredPages?: readonly SearchPlacesResponse[],
) {
  return useInfiniteQuery({
    queryKey: placesQueryKeys.search(query, lang),
    initialPageParam: null as string | null,
    queryFn: ({ pageParam, signal }) =>
      searchPlaces(httpClient, query, {
        lang,
        limit: PLACE_PAGE_SIZE,
        cursor: pageParam,
        signal,
      }),
    getNextPageParam: (lastPage) => lastPage.nextCursor,
    initialData: restoredPages && {
      pages: [...restoredPages],
      pageParams: [
        null,
        ...restoredPages.slice(0, -1).map((page) => page.nextCursor),
      ],
    },
    staleTime: Infinity,
    gcTime: 0,
  });
}

/** The answers that say the place is no longer served. */
function isUnserved(error: unknown): boolean {
  return (
    error instanceof PlacesApiError &&
    (error.kind === "notFound" || error.kind === "unavailable")
  );
}

/**
 * One place of the active release. Its facts do not depend on the language.
 *
 * The latest read decides. A `404` or `503` means the place is no longer
 * served, so `data` is empty from then until a read succeeds. A `500`, a
 * network failure or an invalid response is transient and keeps the last
 * checked facts. Once a place was answered as not served, a transient failure
 * of the next read does not bring the facts back. The answered read is dropped
 * when the page closes, so opening the place again starts from loading.
 */
export function usePlace(httpClient: HttpClient, placeId: string) {
  const queryClient = useQueryClient();
  const queryKey = placesQueryKeys.detail(placeId);
  const query = useQuery({
    queryKey,
    queryFn: async ({ signal }) => {
      try {
        return await getPlace(httpClient, placeId, { signal });
      } catch (error) {
        // A failed read keeps the error of the read before it only while facts
        // exist, so a transient failure cannot hide a not served answer.
        const before = queryClient.getQueryState(queryKey);
        if (
          before?.data !== undefined &&
          isUnserved(before.error) &&
          !isUnserved(error) &&
          !isAbort(error, signal)
        ) {
          throw before.error;
        }
        throw error;
      }
    },
  });

  const unserved = query.isError && isUnserved(query.error);
  const unservedRef = useRef(unserved);
  useEffect(() => {
    unservedRef.current = unserved;
  }, [unserved]);
  useEffect(
    () => () => {
      if (unservedRef.current) {
        queryClient.removeQueries({
          queryKey: placesQueryKeys.detail(placeId),
          exact: true,
        });
      }
    },
    [queryClient, placeId],
  );

  return unserved ? { ...query, data: undefined } : query;
}

/** Filter values of the active release. */
export function usePlaceFilterOptions(httpClient: HttpClient) {
  return useQuery({
    queryKey: placesQueryKeys.filterOptions,
    queryFn: ({ signal }) => getPlaceFilterOptions(httpClient, { signal }),
    staleTime: Infinity,
  });
}

export type PlacesFailureKind = "stale" | "unavailable" | "error";

/** Which notice a failed request calls for. Cancellation is not a failure. */
export function describePlacesFailure(error: unknown): PlacesFailureKind {
  if (error instanceof PlacesApiError) {
    if (error.kind === "staleCursor") return "stale";
    if (error.kind === "unavailable") return "unavailable";
  }
  return "error";
}

export type PlaceDetailsFailureKind = "notFound" | "unavailable" | "error";

/** Which screen a failed place details request calls for. */
export function describeDetailsFailure(
  error: unknown,
): PlaceDetailsFailureKind {
  if (error instanceof PlacesApiError) {
    if (error.kind === "notFound") return "notFound";
    if (error.kind === "unavailable") return "unavailable";
  }
  return "error";
}
