import { useQueryClient } from "@tanstack/react-query";
import { useState, type RefObject } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { confirmAgentSelection } from "../api/agentRunsApi";
import type { AgentProposal, AgentRun } from "../api/agentRunSchemas";
import { plansQueryKeys } from "../api/plansApi";
import {
  describePlanningProblem,
  type PlanningProblem,
} from "./planningProblem";

/** Why the selection was not confirmed. */
export type ConfirmNotice =
  | "stale"
  | "notConfirmable"
  | "inputsChanged"
  | "runLimit"
  | "sessionClosed"
  | "busy"
  | "failed";

interface Options {
  client: HttpClient;
  accountId: string;
  sessionId: string;
  runId: string | null;
  /** Set while any write of this run is in flight. */
  writingRef: RefObject<boolean>;
  isCurrent: () => boolean;
  onSessionProblem: (problem: PlanningProblem) => void;
  /** Reads the proposal again; false when that read failed. */
  onReload: () => Promise<boolean>;
  /** Reads the run again after it refused a confirmation. */
  onRefused: () => Promise<unknown>;
  /** The session or the run no longer exists. */
  onGone: () => void;
  /** The run accepted the confirmation, or had accepted it before. */
  onConfirmed: (run: AgentRun) => void;
}

/**
 * Confirms the saved selection, one request at a time. The server replays a
 * repeat of an accepted revision, so trying the same revision again is safe.
 */
export function useAgentConfirmation({
  client,
  accountId,
  sessionId,
  runId,
  writingRef,
  isCurrent,
  onSessionProblem,
  onReload,
  onRefused,
  onGone,
  onConfirmed,
}: Options) {
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const [pending, setPending] = useState(false);
  const [pressedRun, setPressedRun] = useState<string | null>(null);
  const [failure, setFailure] = useState<{
    runId: string;
    notice: ConfirmNotice;
  } | null>(null);

  const accept = async (next: AgentRun, sent: number, ran: string) => {
    const runKey = plansQueryKeys.run(accountId, sessionId, ran, locale);
    // A read sent before the confirmation must not replace its answer.
    await queryClient.cancelQueries({ queryKey: runKey });
    if (!isCurrent()) return;
    queryClient.setQueryData<AgentRun>(runKey, (shown) =>
      shown &&
      (shown.runId !== next.runId ||
        shown.progressRevision > next.progressRevision)
        ? shown
        : next,
    );
    if (next.selectionRevision !== sent) return;
    queryClient.setQueryData<AgentProposal>(
      plansQueryKeys.proposal(accountId, sessionId, ran),
      (shown) =>
        shown?.kind === "complete" && shown.selection.selectionRevision === sent
          ? { ...shown, selection: { ...shown.selection, confirmed: true } }
          : shown,
    );
  };

  /** The notice for a refusal, after reading what the refusal changed. */
  const refusal = async (
    problem: PlanningProblem,
  ): Promise<ConfirmNotice | null> => {
    switch (problem.kind) {
      case "accessDenied":
      case "unauthenticated":
        onSessionProblem(problem);
        return null;
      case "sessionNotFound":
      case "runNotFound":
        onGone();
        return null;
    }
    const reloaded =
      problem.kind === "agentSelectionStale" ? await onReload() : true;
    await onRefused();
    switch (problem.kind) {
      case "agentSelectionStale":
        return reloaded ? "stale" : "failed";
      case "agentSelectionNotConfirmable":
        return "notConfirmable";
      case "agentInputRevisionStale":
        return "inputsChanged";
      case "agentRunLimitReached":
        return "runLimit";
      case "sessionClosed":
        return "sessionClosed";
      case "agentQueueUnavailable":
        return "busy";
      default:
        return "failed";
    }
  };

  const confirm = async (selectionRevision: number) => {
    if (writingRef.current || runId === null) return;
    writingRef.current = true;
    setPending(true);
    setPressedRun(runId);
    setFailure(null);
    try {
      const next = await confirmAgentSelection(
        client,
        sessionId,
        runId,
        { selectionRevision },
        locale,
      );
      // Signing out removes the reads; a late answer must not restore them.
      if (!isCurrent()) return;
      await accept(next, selectionRevision, runId);
      if (isCurrent()) onConfirmed(next);
    } catch (error) {
      if (isCurrent()) {
        const notice = await refusal(describePlanningProblem(error));
        if (notice) setFailure({ runId, notice });
      }
    } finally {
      writingRef.current = false;
      setPending(false);
    }
  };

  return {
    confirm,
    clear: () => setFailure(null),
    pending,
    /** Confirm was used on this run, so its control stays in place. */
    pressed: runId !== null && pressedRun === runId,
    notice: failure?.runId === runId ? failure.notice : null,
  };
}

export type AgentConfirmationControls = ReturnType<typeof useAgentConfirmation>;
