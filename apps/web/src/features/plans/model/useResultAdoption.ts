import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useState, type RefObject } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { adoptAgentRunResult } from "../api/agentRunsApi";
import type { AdoptAgentResultRequest } from "../api/agentRunsApi";
import type { AgentResult } from "../api/agentRunSchemas";
import type { PlanningSession } from "../api/planningSchemas";
import { plansQueryKeys } from "../api/plansApi";
import {
  describePlanningProblem,
  type PlanningProblem,
} from "./planningProblem";

/** What the route says after an adoption was sent. */
export type AdoptNotice =
  | "applied"
  | "draftChanged"
  | "resultChanged"
  | "notEditable"
  | "sessionClosed"
  | "failed"
  | "unconfirmed";

interface Reread<T> {
  data?: T;
  error: unknown;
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
  /** The session or the run no longer exists. */
  onGone: () => void;
  rereadSession: () => Promise<Reread<PlanningSession>>;
  rereadRun: () => Promise<unknown>;
  rereadResult: () => Promise<Reread<AgentResult>>;
  /** The draft now holds the result. */
  onApplied: () => void;
}

interface Outcome {
  runId: string;
  notice: AdoptNotice;
  /** The request whose outcome is told. */
  sent: AdoptAgentResultRequest;
}

/**
 * Replaces the draft with a reviewed result, one request at a time and only
 * when asked. An answer that was lost is settled by reading, never by
 * sending the same request again.
 */
export function useResultAdoption({
  client,
  accountId,
  sessionId,
  runId,
  writingRef,
  isCurrent,
  onSessionProblem,
  onGone,
  rereadSession,
  rereadRun,
  rereadResult,
  onApplied,
}: Options) {
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const [pending, setPending] = useState(false);
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const sessionReads = plansQueryKeys.sessionReads(accountId, sessionId);

  /** A read sent before the change must not bring the old draft back. */
  const store = async (change: (shown: PlanningSession) => PlanningSession) => {
    await queryClient.cancelQueries({ queryKey: sessionReads });
    if (!isCurrent()) return;
    queryClient.setQueriesData<PlanningSession>(
      { queryKey: sessionReads },
      (shown) => shown && change(shown),
    );
  };

  /** Reads whether a request without an answer changed the draft. */
  const settle = async (
    sent: AdoptAgentResultRequest,
  ): Promise<AdoptNotice> => {
    const [session, result] = await Promise.all([
      rereadSession(),
      rereadResult(),
    ]);
    await rereadRun();
    if (session.error || result.error) return "unconfirmed";
    // The marker outlives its adoption, so only one that writes a later draft
    // than the sent one belongs to this request.
    if (
      result.data?.resultRevision === sent.resultRevision &&
      (result.data.appliedDraftRevision ?? 0) > sent.draftRevision
    ) {
      return "applied";
    }
    return "failed";
  };

  /** The notice for a refusal, after reading what the refusal changed. */
  const refusal = async (
    problem: PlanningProblem,
    sent: AdoptAgentResultRequest,
  ): Promise<AdoptNotice | null> => {
    switch (problem.kind) {
      case "accessDenied":
      case "unauthenticated":
        onSessionProblem(problem);
        return null;
      case "sessionNotFound":
      case "runNotFound":
        onGone();
        return null;
      case "revisionStale": {
        const { currentInputRevision, currentDraft } = problem;
        await store((shown) => ({
          ...shown,
          inputRevision: currentInputRevision,
          draft: currentDraft,
          // The shown evaluation belongs to the replaced revisions.
          evaluation: null,
          evaluationStatus: "unavailable",
        }));
        await rereadSession();
        return "draftChanged";
      }
      case "agentResultStale":
        await rereadRun();
        await rereadResult();
        return "resultChanged";
      case "agentResultNotEditable":
        await rereadRun();
        return "notEditable";
      case "sessionClosed":
        await Promise.all([rereadSession(), rereadRun()]);
        return "sessionClosed";
      default:
        return settle(sent);
    }
  };

  const adopt = async (request: AdoptAgentResultRequest) => {
    if (writingRef.current || runId === null) return;
    writingRef.current = true;
    setPending(true);
    setOutcome(null);
    try {
      const next = await adoptAgentRunResult(
        client,
        sessionId,
        runId,
        request,
        locale,
      );
      // Signing out removes the reads; a late answer must not restore them.
      if (!isCurrent()) return;
      await store(() => next);
      if (!isCurrent()) return;
      setOutcome({ runId, notice: "applied", sent: request });
      onApplied();
      void rereadRun();
    } catch (error) {
      if (!isCurrent()) return;
      const notice = await refusal(describePlanningProblem(error), request);
      if (!notice || !isCurrent()) return;
      setOutcome({ runId, notice, sent: request });
      if (notice === "applied") onApplied();
    } finally {
      writingRef.current = false;
      setPending(false);
    }
  };

  const shown = outcome?.runId === runId ? outcome : null;
  const clear = useCallback(() => setOutcome(null), []);

  /** Reads again what an earlier check could not. */
  const check = async () => {
    if (writingRef.current || !shown) return;
    writingRef.current = true;
    setPending(true);
    try {
      const notice = await settle(shown.sent);
      if (!isCurrent()) return;
      setOutcome({ ...shown, notice });
      if (notice === "applied") onApplied();
    } finally {
      writingRef.current = false;
      setPending(false);
    }
  };

  return {
    adopt,
    check,
    /** Drops what was said about an earlier request. */
    clear,
    pending,
    notice: shown?.notice ?? null,
    /** The result revision that is now in the draft, when known. */
    adopted: shown?.notice === "applied" ? shown.sent.resultRevision : null,
  };
}

export type ResultAdoptionControls = ReturnType<typeof useResultAdoption>;
