import { useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale, type SupportedLocale } from "@/shared/i18n";
import { startAgentRun } from "../api/agentRunsApi";
import type { AgentRun } from "../api/agentRunSchemas";
import type { PlanningSession } from "../api/planningSchemas";
import {
  describePlanningProblem,
  type AllowanceRefusal,
  type PlanningProblem,
} from "./planningProblem";

/** Why the last Start did not admit a run. */
export type StartNotice =
  | "groupBudget"
  | "invalidInputs"
  | "unavailable"
  | "busy"
  | "unconfirmed"
  | "stale"
  | "rejected";

/** A Start refused by the daily allowance. */
export interface StartRefusal {
  status: "exhausted" | "disabled";
  scope: AllowanceRefusal["scope"];
  resetAt: string;
}

interface Attempt {
  key: string;
  language: SupportedLocale;
  inputRevision: number;
  /** The session's run when the attempt was first sent. */
  runId: string | null;
}

/** Why a Start failed, with the run of an attempt that can still be resent. */
interface Failure {
  notice: StartNotice;
  retryRunId?: string | null;
}

interface Options {
  client: HttpClient;
  session: PlanningSession;
  createKey: () => string;
  isCurrent: () => boolean;
  /** A run was admitted, or the replay of an accepted key returned it. */
  onStarted: (run: AgentRun) => void;
  /** Reads the session again. */
  onRefresh: () => Promise<unknown>;
  /** Reads the daily allowance again. */
  onAllowanceRefresh: () => Promise<unknown>;
  onClosed: (state: "saved" | "cancelled", scheduleId: string | null) => void;
  onSessionProblem: (problem: PlanningProblem) => void;
}

/**
 * Starts Agent Mode work, one request at a time. When a Start may or may not
 * have been admitted, or the queue was full, the next Start resends the same
 * request with the same key. Any other answer ends that attempt, and so does
 * a session that shows another run: the next Start is then a new request.
 */
export function useAgentStart({
  client,
  session,
  createKey,
  isCurrent,
  onStarted,
  onRefresh,
  onAllowanceRefresh,
  onClosed,
  onSessionProblem,
}: Options) {
  const { locale } = useLocale();
  const attempt = useRef<Attempt | null>(null);
  const sending = useRef(false);
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState<Failure | null>(null);
  const [refusal, setRefusal] = useState<StartRefusal | null>(null);
  const runId = session.currentRunId ?? null;
  const setNotice = (notice: StartNotice, retryRunId?: string | null) =>
    setFailure({ notice, retryRunId });
  const notice =
    failure &&
    (failure.retryRunId === undefined || failure.retryRunId === runId)
      ? failure.notice
      : null;

  const report = async (problem: PlanningProblem, sent: Attempt) => {
    switch (problem.kind) {
      case "error":
        setNotice("unconfirmed", sent.runId);
        break;
      case "agentQueueUnavailable":
        setNotice("busy", sent.runId);
        break;
      case "groupBudgetRequired":
        setNotice("groupBudget");
        break;
      case "agentTripInputsInvalid":
        setNotice("invalidInputs");
        break;
      case "unavailable":
        setNotice("unavailable");
        break;
      case "revisionStale":
        await onRefresh();
        setNotice("stale");
        break;
      case "agentAllowanceExhausted":
      case "agentAllowanceDisabled":
        // The answer is final, so say why at once. The shown counts are out of
        // date, and Start stays held until they are read again.
        setRefusal({
          status:
            problem.kind === "agentAllowanceExhausted"
              ? "exhausted"
              : "disabled",
          scope: problem.scope,
          resetAt: problem.resetAt,
        });
        await onAllowanceRefresh();
        break;
      case "sessionClosed":
        onClosed(problem.state, problem.scheduleId);
        break;
      case "accessDenied":
      case "unauthenticated":
      case "sessionNotFound":
        onSessionProblem(problem);
        break;
      default:
        setNotice("rejected");
    }
  };

  const start = async () => {
    if (sending.current) return;
    const kept = attempt.current;
    // Changed trip inputs make a different request, which needs its own key.
    // Another run means the kept request was answered or overtaken.
    const next =
      kept &&
      kept.inputRevision === session.inputRevision &&
      kept.runId === runId
        ? kept
        : {
            key: createKey(),
            language: locale,
            inputRevision: session.inputRevision,
            runId,
          };
    attempt.current = next;
    sending.current = true;
    setPending(true);
    setFailure(null);
    setRefusal(null);
    try {
      const run = await startAgentRun(
        client,
        session.sessionId,
        { inputRevision: next.inputRevision, language: next.language },
        { idempotencyKey: next.key, locale },
      );
      attempt.current = null;
      if (isCurrent()) onStarted(run);
    } catch (error) {
      const problem = describePlanningProblem(error);
      if (
        problem.kind !== "error" &&
        problem.kind !== "agentQueueUnavailable"
      ) {
        attempt.current = null;
      }
      if (isCurrent()) await report(problem, next);
    } finally {
      sending.current = false;
      setPending(false);
    }
  };

  const dismissRefusal = () => setRefusal(null);

  return { start, pending, notice, refusal, dismissRefusal };
}
