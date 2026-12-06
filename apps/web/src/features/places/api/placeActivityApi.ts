import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, type HttpClient } from "@/shared/api";
import {
  checkInResultSchema,
  myRatingSchema,
  placeActivitySchema,
  savedPlaceSchema,
  type CheckInResult,
  type MyRating,
  type PlaceActivity,
  type SavedPlace,
} from "../model/placeActivitySchema";

const PROBLEM_UNAUTHENTICATED = "urn:tripmind:problem:invalid-access-token";
const PROBLEM_FORBIDDEN = "urn:tripmind:problem:access-denied";
const PROBLEM_NOT_FOUND = "urn:tripmind:problem:place-not-found";
const PROBLEM_UNAVAILABLE = "urn:tripmind:problem:places-unavailable";
const PROBLEM_CHECK_IN_REQUIRED = "urn:tripmind:problem:check-in-required";
const PROBLEM_INVALID_INPUT = "urn:tripmind:problem:invalid-input";

export type PlaceActivityErrorKind =
  | "unauthenticated"
  | "forbidden"
  | "notFound"
  | "unavailable"
  | "checkInRequired"
  | "invalidInput"
  | "server"
  | "network"
  | "invalidResponse";

export class PlaceActivityError extends Error {
  readonly kind: PlaceActivityErrorKind;
  readonly status?: number;

  constructor(
    kind: PlaceActivityErrorKind,
    message: string,
    details: { status?: number; cause?: unknown } = {},
  ) {
    super(message, { cause: details.cause });
    this.name = "PlaceActivityError";
    this.kind = kind;
    this.status = details.status;
  }
}

export function decodePlaceActivityError(error: unknown): PlaceActivityError {
  if (error instanceof PlaceActivityError) return error;
  if (error instanceof ApiError) {
    const { status, problem } = error;
    if (status === 401 || problem.type === PROBLEM_UNAUTHENTICATED) {
      return new PlaceActivityError("unauthenticated", problem.detail, {
        status,
        cause: error,
      });
    }
    if (status === 403 || problem.type === PROBLEM_FORBIDDEN) {
      return new PlaceActivityError("forbidden", problem.detail, {
        status,
        cause: error,
      });
    }
    if (status === 404 || problem.type === PROBLEM_NOT_FOUND) {
      return new PlaceActivityError("notFound", problem.detail, {
        status,
        cause: error,
      });
    }
    if (status === 503 || problem.type === PROBLEM_UNAVAILABLE) {
      return new PlaceActivityError("unavailable", problem.detail, {
        status,
        cause: error,
      });
    }
    if (status === 409 || problem.type === PROBLEM_CHECK_IN_REQUIRED) {
      return new PlaceActivityError("checkInRequired", problem.detail, {
        status,
        cause: error,
      });
    }
    if (status === 422 || problem.type === PROBLEM_INVALID_INPUT) {
      return new PlaceActivityError("invalidInput", problem.detail, {
        status,
        cause: error,
      });
    }
    return new PlaceActivityError("server", problem.detail, {
      status,
      cause: error,
    });
  }
  return new PlaceActivityError("network", "Network request failed", {
    cause: error,
  });
}

export const placeActivityKeys = {
  all: ["places", "activity"] as const,
  detail: (accountKey: string, placeId: string) =>
    [...placeActivityKeys.all, accountKey, placeId] as const,
};

export function usePlaceActivity(
  httpClient: HttpClient,
  placeId: string,
  options: { enabled: boolean; accountKey: string },
) {
  return useQuery<PlaceActivity, PlaceActivityError>({
    queryKey: placeActivityKeys.detail(options.accountKey, placeId),
    enabled: options.enabled && placeId.length > 0,
    retry: false,
    queryFn: async ({ signal }) => {
      try {
        const raw = await httpClient.request<unknown>(
          `/places/${encodeURIComponent(placeId)}/my-activity`,
          { signal },
        );
        const parsed = placeActivitySchema.safeParse(raw);
        if (!parsed.success) {
          throw new PlaceActivityError(
            "invalidResponse",
            "Invalid place activity response",
          );
        }
        return parsed.data;
      } catch (error) {
        throw decodePlaceActivityError(error);
      }
    },
  });
}

export function useSavePlaceMutation(
  httpClient: HttpClient,
  placeId: string,
  accountKey: string,
) {
  const queryClient = useQueryClient();
  return useMutation<SavedPlace, PlaceActivityError>({
    mutationFn: async () => {
      try {
        const raw = await httpClient.request<unknown>(
          `/saved-places/${encodeURIComponent(placeId)}`,
          { method: "PUT" },
        );
        const parsed = savedPlaceSchema.safeParse(raw);
        if (!parsed.success) {
          throw new PlaceActivityError(
            "invalidResponse",
            "Invalid saved place response",
          );
        }
        return parsed.data;
      } catch (error) {
        throw decodePlaceActivityError(error);
      }
    },
    onSuccess: (saved) => {
      queryClient.setQueryData<PlaceActivity>(
        placeActivityKeys.detail(accountKey, placeId),
        (prev) => (prev ? { ...prev, savedAt: saved.savedAt } : prev),
      );
    },
  });
}

export function useRemoveSavedPlaceMutation(
  httpClient: HttpClient,
  placeId: string,
  accountKey: string,
) {
  const queryClient = useQueryClient();
  return useMutation<void, PlaceActivityError>({
    mutationFn: async () => {
      try {
        await httpClient.request<unknown>(
          `/saved-places/${encodeURIComponent(placeId)}`,
          { method: "DELETE" },
        );
      } catch (error) {
        throw decodePlaceActivityError(error);
      }
    },
    onSuccess: () => {
      queryClient.setQueryData<PlaceActivity>(
        placeActivityKeys.detail(accountKey, placeId),
        (prev) => (prev ? { ...prev, savedAt: null } : prev),
      );
    },
  });
}

export function useCheckInMutation(
  httpClient: HttpClient,
  placeId: string,
  accountKey: string,
) {
  const queryClient = useQueryClient();
  return useMutation<CheckInResult, PlaceActivityError>({
    mutationFn: async () => {
      try {
        const raw = await httpClient.request<unknown>(
          `/places/${encodeURIComponent(placeId)}/check-ins`,
          { method: "POST" },
        );
        const parsed = checkInResultSchema.safeParse(raw);
        if (!parsed.success) {
          throw new PlaceActivityError(
            "invalidResponse",
            "Invalid check-in response",
          );
        }
        return parsed.data;
      } catch (error) {
        throw decodePlaceActivityError(error);
      }
    },
    onSuccess: (result) => {
      queryClient.setQueryData<PlaceActivity>(
        placeActivityKeys.detail(accountKey, placeId),
        (prev) =>
          prev
            ? {
                ...prev,
                visitCount: result.visitCount,
                lastCheckedInAt: result.checkIn.checkedInAt,
                checkedInToday: true,
                canRate: prev.available,
              }
            : prev,
      );
    },
  });
}

export function useRatePlaceMutation(
  httpClient: HttpClient,
  placeId: string,
  accountKey: string,
) {
  const queryClient = useQueryClient();
  return useMutation<MyRating, PlaceActivityError, number>({
    mutationFn: async (stars) => {
      try {
        const raw = await httpClient.request<unknown>(
          `/places/${encodeURIComponent(placeId)}/my-rating`,
          {
            method: "PUT",
            body: { stars },
          },
        );
        const parsed = myRatingSchema.safeParse(raw);
        if (!parsed.success) {
          throw new PlaceActivityError(
            "invalidResponse",
            "Invalid rating response",
          );
        }
        return parsed.data;
      } catch (error) {
        throw decodePlaceActivityError(error);
      }
    },
    onSuccess: (rating) => {
      queryClient.setQueryData<PlaceActivity>(
        placeActivityKeys.detail(accountKey, placeId),
        (prev) => (prev ? { ...prev, myRating: rating } : prev),
      );
    },
  });
}
