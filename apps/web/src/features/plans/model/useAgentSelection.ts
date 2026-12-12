import { useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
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
  isCurrent: () => boolean;
  onSessionProblem: (problem: PlanningProblem) => void;
  /** Reads the proposal again; false when that read failed. */
  onReload: () => Promise<boolean>;
  /** The session or the run no longer exists. */
  onGone: () => void;
}

/**
 * Saves pins and removals, one write at a time across all candidates, so two
 * choices never go out over the same revision. The stored selection replaces
 * the shown one without another read.
 */
export function useAgentSelection({
  client,
  accountId,
  sessionId,
  runId,
  isCurrent,
  onSessionProblem,
  onReload,
  onGone,
}: Options) {
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const sending = useRef(false);
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState<SelectionFailure | null>(null);

  const report = async (
    problem: PlanningProblem,
    explain: (notice: SelectionNotice) => void,
  ) => {
    switch (problem.kind) {
      case "agentSelectionStale":
        explain((await onReload()) ? "stale" : "failed");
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
      case "accessDenied":
      case "unauthenticated":
        onSessionProblem(problem);
        break;
      case "sessionNotFound":
      case "runNotFound":
        onGone();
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
    if (sending.current || runId === null) return;
    sending.current = true;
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
      queryClient.setQueryData<AgentProposal>(
        plansQueryKeys.proposal(accountId, sessionId, runId),
        (shown) =>
          shown?.kind === "complete" ? { ...shown, selection: stored } : shown,
      );
    } catch (error) {
      if (isCurrent()) {
        await report(describePlanningProblem(error), (notice) =>
          setFailure({ runId, placeId, notice }),
        );
      }
    } finally {
      sending.current = false;
      setPending(false);
    }
  };

  return {
    choose,
    pending,
    failure: failure?.runId === runId ? failure : null,
  };
}

export type AgentSelectionControls = ReturnType<typeof useAgentSelection>;
