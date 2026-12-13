import { useQuery } from "@tanstack/react-query";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { getAgentRunResult } from "../api/agentRunsApi";
import type { AgentRun } from "../api/agentRunSchemas";
import { plansQueryKeys } from "../api/plansApi";
import { isActiveRun } from "./followAgentRun";

interface Options {
  client: HttpClient;
  accountId: string;
  sessionId: string;
  /** The shown run; nothing is read before it is known. */
  run: AgentRun | undefined;
}

/**
 * Reads the latest result of a run and reads it again once a later generation
 * ends. The earlier result stays while the next one is built or read. Reading
 * changes no draft.
 */
export function useAgentResult({ client, accountId, sessionId, run }: Options) {
  const { locale } = useLocale();
  const runId = run?.runId ?? "";
  const progress = run?.progressRevision ?? 0;
  const working = isActiveRun(run);
  // While work runs the revision only counts its steps, so it is left out.
  const revision = working ? 0 : progress;
  const query = useQuery({
    queryKey: plansQueryKeys.result(
      accountId,
      sessionId,
      runId,
      locale,
      revision,
    ),
    queryFn: ({ signal }) =>
      getAgentRunResult(client, sessionId, runId, { locale, signal }),
    enabled: run?.resultAvailable ?? false,
    placeholderData: (previous, previousQuery) =>
      previousQuery?.queryKey[4] === runId ? previous : undefined,
    retry: false,
    gcTime: 0,
    // Read on entry and on request, as the session is.
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
  // A run that ended without a result has none, whatever it had before.
  const data = run?.resultAvailable || working ? query.data : undefined;

  return {
    data,
    /** The shown result belongs to an earlier generation or language. */
    outdated: working || query.isPlaceholderData,
    error: query.error,
    loading: query.isLoading,
    refetch: query.refetch,
  };
}
