import { useQuery } from "@tanstack/react-query";
import type { HttpClient } from "@/shared/api";
import {
  readBackendBuild,
  releaseRevisionQueryKeys,
  type BackendBuild,
} from "../api/versionApi";

/** How long a read waits for the backend before it counts as unavailable. */
const READ_TIMEOUT_MS = 10_000;

export type ReleaseParity = "matched" | "mismatch" | "unavailable";

export interface ReleaseRevision {
  /** Null while the backend has not answered yet. */
  status: ReleaseParity | null;
  /** Null until a read succeeds, and again when a later one fails. */
  backend: BackendBuild | null;
  /** Reads the backend again and resolves with the parity it then finds. */
  recheck: () => Promise<ReleaseParity | null>;
}

/** Reads the backend, giving up on a timeout or when the query cancels. */
async function readWithinTimeout(
  client: HttpClient,
  cancelled: AbortSignal,
): Promise<BackendBuild> {
  const request = new AbortController();
  const abort = () => request.abort();
  cancelled.addEventListener("abort", abort);
  const timer = setTimeout(abort, READ_TIMEOUT_MS);
  try {
    return await readBackendBuild(client, { signal: request.signal });
  } finally {
    clearTimeout(timer);
    cancelled.removeEventListener("abort", abort);
  }
}

function parityOf(
  isError: boolean,
  data: BackendBuild | undefined,
  webApiVersion: string,
): ReleaseParity | null {
  if (isError) return "unavailable";
  if (!data) return null;
  return data.apiVersion === webApiVersion ? "matched" : "mismatch";
}

/** Compares this web build's expected API version with the backend's. */
export function useReleaseRevision({
  client,
  webApiVersion,
}: {
  client: HttpClient;
  webApiVersion: string;
}): ReleaseRevision {
  const { data, isError, refetch } = useQuery({
    queryKey: releaseRevisionQueryKeys.version,
    queryFn: ({ signal }) => readWithinTimeout(client, signal),
    // A failed read is shown as unavailable until the user asks again.
    retry: false,
    // Offline is a failed read too; by default the query would pause instead.
    networkMode: "always",
  });
  // The cache keeps the last good answer after a failure; it is stale by then.
  const backend = isError ? null : (data ?? null);

  return {
    status: parityOf(isError, data, webApiVersion),
    backend,
    recheck: async () => {
      const result = await refetch();
      return parityOf(result.isError, result.data, webApiVersion);
    },
  };
}
