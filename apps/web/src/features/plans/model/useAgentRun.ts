import { useQuery } from "@tanstack/react-query";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { getAgentRun } from "../api/agentRunsApi";
import type { AgentRun } from "../api/agentRunSchemas";
import { plansQueryKeys } from "../api/plansApi";

interface Options {
  client: HttpClient;
  accountId: string;
  sessionId: string;
  /** The session's current run; nothing is read without one. */
  runId: string | null;
  /** A snapshot already received, shown until the read lands. */
  initial?: AgentRun | null;
}

/** Reads the saved snapshot of a run. Reading starts no work. */
export function useAgentRun({
  client,
  accountId,
  sessionId,
  runId,
  initial,
}: Options) {
  // The outcome message follows the language, so each language is its own read.
  const { locale } = useLocale();
  return useQuery({
    queryKey: plansQueryKeys.run(accountId, sessionId, runId ?? "", locale),
    queryFn: ({ signal }) =>
      getAgentRun(client, sessionId, runId!, { locale, signal }),
    enabled: runId !== null,
    initialData: initial && initial.runId === runId ? initial : undefined,
    placeholderData: (previous) =>
      previous?.runId === runId ? previous : undefined,
    retry: false,
    gcTime: 0,
  });
}
