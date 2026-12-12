import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import type { AgentRun } from "../api/agentRunSchemas";
import { streamAgentRunProgress } from "../api/agentRunStream";
import { plansQueryKeys } from "../api/plansApi";
import { applyRunSnapshot } from "./applyRunSnapshot";
import { followAgentRun, isActiveRun } from "./followAgentRun";

interface Options {
  client: HttpClient;
  accountId: string;
  sessionId: string;
  runId: string | null;
  /** The run's read, which shows what following stores. */
  run: {
    data: AgentRun | undefined;
    refetch: () => Promise<{ data?: AgentRun; error: unknown }>;
  };
  isCurrent: () => boolean;
}

/**
 * Follows the saved progress of the shown run while it is queued or
 * processing. It recovers from lost streams and never starts work.
 */
export function useAgentProgress({
  client,
  accountId,
  sessionId,
  runId,
  run,
  isCurrent,
}: Options) {
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const active = run.data?.runId === runId && isActiveRun(run.data);
  // Every render brings new callbacks; following must not restart for them.
  const latest = useRef({ run, isCurrent });
  useEffect(() => {
    latest.current = { run, isCurrent };
  });
  const wake = useRef<(() => void) | null>(null);
  const [recovering, setRecovering] = useState(false);

  useEffect(() => {
    if (!active || runId === null) return;
    const controller = new AbortController();
    const key = plansQueryKeys.run(accountId, sessionId, runId, locale);
    void followAgentRun({
      controller,
      runId,
      revision: latest.current.run.data?.progressRevision ?? 0,
      connect: (onProgress) =>
        streamAgentRunProgress(client, sessionId, runId, {
          locale,
          signal: controller.signal,
          onProgress,
        }),
      apply: (next) =>
        void applyRunSnapshot(queryClient, key, next, () =>
          latest.current.isCurrent(),
        ),
      onRecovering: setRecovering,
      read: () => latest.current.run.refetch(),
      wake,
      isCurrent: () => latest.current.isCurrent(),
    });
    return () => {
      controller.abort();
      setRecovering(false);
    };
  }, [active, client, accountId, sessionId, runId, locale, queryClient]);

  return {
    /** Live updates are lost; the shown status is the last saved one. */
    paused: active && recovering,
    /** Reads the run at once and starts the poll schedule over. */
    checkNow: () => {
      if (wake.current) wake.current();
      else void latest.current.run.refetch();
    },
  };
}
