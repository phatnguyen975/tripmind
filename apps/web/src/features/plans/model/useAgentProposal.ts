import { useQuery } from "@tanstack/react-query";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { getAgentProposal } from "../api/agentRunsApi";
import { plansQueryKeys } from "../api/plansApi";

interface Options {
  client: HttpClient;
  accountId: string;
  sessionId: string;
  /** The run whose proposal can be read; nothing is read without one. */
  runId: string | null;
}

/** Reads the checked proposal of a run. Reading changes no selection. */
export function useAgentProposal({
  client,
  accountId,
  sessionId,
  runId,
}: Options) {
  const { locale } = useLocale();
  return useQuery({
    queryKey: plansQueryKeys.proposal(accountId, sessionId, runId ?? ""),
    queryFn: ({ signal }) =>
      getAgentProposal(client, sessionId, runId!, { locale, signal }),
    enabled: runId !== null,
    retry: false,
    gcTime: 0,
    // Read on entry and on request, as the session is.
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
}
