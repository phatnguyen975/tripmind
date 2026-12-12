import { useQuery } from "@tanstack/react-query";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { getAgentRunResult } from "../api/agentRunsApi";
import { plansQueryKeys } from "../api/plansApi";

interface Options {
  client: HttpClient;
  accountId: string;
  sessionId: string;
  /** The run whose result can be read; nothing is read without one. */
  runId: string | null;
}

/** Reads the latest result of a run. Reading changes no draft. */
export function useAgentResult({
  client,
  accountId,
  sessionId,
  runId,
}: Options) {
  const { locale } = useLocale();
  return useQuery({
    queryKey: plansQueryKeys.result(accountId, sessionId, runId ?? "", locale),
    queryFn: ({ signal }) =>
      getAgentRunResult(client, sessionId, runId!, { locale, signal }),
    enabled: runId !== null,
    retry: false,
    gcTime: 0,
    // Read on entry and on request, as the session is.
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
}
