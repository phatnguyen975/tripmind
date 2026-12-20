import { useQuery } from "@tanstack/react-query";
import type { HttpClient } from "@/shared/api";
import {
  readBackendBuild,
  releaseRevisionQueryKeys,
  type BackendBuild,
} from "../api/versionApi";

export type ReleaseParity = "matched" | "mismatch" | "unavailable";

export interface ReleaseRevision {
  /** Null while the backend has not answered yet. */
  status: ReleaseParity | null;
  /** Null until a read succeeds, and again when a later one fails. */
  backend: BackendBuild | null;
  recheck: () => void;
}

/** Compares this web build's revision with the backend's. */
export function useReleaseRevision({
  client,
  webRevision,
}: {
  client: HttpClient;
  webRevision: string;
}): ReleaseRevision {
  const { data, isError, refetch } = useQuery({
    queryKey: releaseRevisionQueryKeys.version,
    queryFn: ({ signal }) => readBackendBuild(client, { signal }),
    // A failed read is shown as unavailable until the user asks again.
    retry: false,
  });
  // The cache keeps the last good answer after a failure; it is stale by then.
  const backend = isError ? null : (data ?? null);
  const parity =
    backend &&
    (backend.revision === webRevision
      ? ("matched" as const)
      : ("mismatch" as const));

  return {
    status: isError ? "unavailable" : parity,
    backend,
    recheck: () => void refetch(),
  };
}
