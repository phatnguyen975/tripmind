import type { QueryClient, QueryKey } from "@tanstack/react-query";
import type { AgentRun } from "../api/agentRunSchemas";

/**
 * Stores a snapshot that a write or the progress stream brought, unless the
 * shown one is another run's or is as new. A read sent before it is cancelled,
 * so it cannot bring the older state back.
 */
export async function applyRunSnapshot(
  queryClient: QueryClient,
  queryKey: QueryKey,
  next: AgentRun,
  isCurrent: () => boolean,
) {
  const supersedes = (shown: AgentRun | undefined) =>
    !shown ||
    (shown.runId === next.runId &&
      next.progressRevision > shown.progressRevision);
  if (!supersedes(queryClient.getQueryData<AgentRun>(queryKey))) return;
  await queryClient.cancelQueries({ queryKey, exact: true });
  // Signing out removes the reads; a late snapshot must not restore them.
  if (!isCurrent()) return;
  queryClient.setQueryData<AgentRun>(queryKey, (shown) =>
    supersedes(shown) ? next : shown,
  );
}
