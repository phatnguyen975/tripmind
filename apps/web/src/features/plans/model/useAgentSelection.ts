import { useQueryClient } from "@tanstack/react-query";
import { useState, type RefObject } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { replaceAgentSelection } from "../api/agentRunsApi";
import type { AgentProposal, AgentSelection } from "../api/agentRunSchemas";
import { plansQueryKeys } from "../api/plansApi";
import {
  describePlanningProblem,
  type PlanningProblem,
} from "./planningProblem";
import { chooseSelection, type SelectionChoice } from "./selectionChoice";

/** Why the last choice was not saved. */
export type SelectionNotice =
  | "stale"
  | "notEditable"
  | "inputsChanged"
  | "runLimit"
  | "sessionClosed"
  | "failed";

/** A choice that was not saved, on the card that made it. */
export interface SelectionFailure {
  runId: string;
  placeId: string;
  notice: SelectionNotice;
}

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
  /** Reads the run again after it refused a choice. */
  onRefused: () => Promise<unknown>;
  /** A choice was stored, which can change what the run allows. */
  onStored: () => void;
  /** The session or the run no longer exists. */
  onGone: () => void;
}

/**
 * Saves pins and removals. One write runs at a time across all candidates and
 * the confirmation, so two writes never go out over the same revision. The stored selection replaces
 * the shown one without another read.
 */
export function useAgentSelection({
  client,
  accountId,
  sessionId,
  runId,
  writingRef,
  isCurrent,
  onSessionProblem,
  onReload,
  onRefused,
  onStored,
  onGone,
}: Options) {
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState<SelectionFailure | null>(null);

  const report = async (
    problem: PlanningProblem,
    explain: (notice: SelectionNotice) => void,
  ) => {
    switch (problem.kind) {
      case "accessDenied":
      case "unauthenticated":
        onSessionProblem(problem);
        return;
      case "sessionNotFound":
      case "runNotFound":
        onGone();
        return;
    }
    const reloaded =
      problem.kind === "agentSelectionStale" ? await onReload() : true;
    // A refusal means the run may no longer allow what is shown.
    await onRefused();
    switch (problem.kind) {
      case "agentSelectionStale":
        explain(reloaded ? "stale" : "failed");
        break;
      case "agentSelectionNotEditable":
        explain("notEditable");
        break;
      case "agentInputRevisionStale":
        explain("inputsChanged");
        break;
      case "agentRunLimitReached":
        explain("runLimit");
        break;
      case "sessionClosed":
        explain("sessionClosed");
        break;
      default:
        explain("failed");
    }
  };

  const choose = async (
    choice: SelectionChoice,
    placeId: string,
    saved: AgentSelection,
  ) => {
    if (writingRef.current || runId === null) return;
    writingRef.current = true;
    setPending(true);
    setFailure(null);
    try {
      const stored = await replaceAgentSelection(
        client,
        sessionId,
        runId,
        {
          selectionRevision: saved.selectionRevision,
          ...chooseSelection(saved, choice, placeId),
        },
        locale,
      );
      // Signing out removes the reads; a late answer must not restore them.
      if (!isCurrent()) return;
      queryClient.setQueryData<AgentProposal>(
        plansQueryKeys.proposal(accountId, sessionId, runId),
        (shown) =>
          shown?.kind === "complete" ? { ...shown, selection: stored } : shown,
      );
      onStored();
    } catch (error) {
      if (isCurrent()) {
        await report(describePlanningProblem(error), (notice) =>
          setFailure({ runId, placeId, notice }),
        );
      }
    } finally {
      writingRef.current = false;
      setPending(false);
    }
  };

  return {
    choose,
    clear: () => setFailure(null),
    pending,
    failure: failure?.runId === runId ? failure : null,
  };
}

export type AgentSelectionControls = ReturnType<typeof useAgentSelection>;
