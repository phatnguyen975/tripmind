import { useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale, type SupportedLocale } from "@/shared/i18n";
import { startAgentRun } from "../api/agentRunsApi";
import type { AgentRun } from "../api/agentRunSchemas";
import type { PlanningSession } from "../api/planningSchemas";
import {
  describePlanningProblem,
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

interface Attempt {
  key: string;
  language: SupportedLocale;
  inputRevision: number;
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
  onClosed: (state: "saved" | "cancelled", scheduleId: string | null) => void;
  onSessionProblem: (problem: PlanningProblem) => void;
}

/**
 * Starts Agent Mode work, one request at a time. When a Start may or may not
 * have been admitted, or the queue was full, the next Start resends the same
 * request with the same key. Any other answer ends that attempt.
 */
export function useAgentStart({
  client,
  session,
  createKey,
  isCurrent,
  onStarted,
  onRefresh,
  onClosed,
  onSessionProblem,
}: Options) {
  const { locale } = useLocale();
  const attempt = useRef<Attempt | null>(null);
  const sending = useRef(false);
  const [pending, setPending] = useState(false);
  const [notice, setNotice] = useState<StartNotice | null>(null);

  const report = async (problem: PlanningProblem) => {
    switch (problem.kind) {
      case "error":
        setNotice("unconfirmed");
        break;
      case "agentQueueUnavailable":
        setNotice("busy");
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
    const next =
      kept && kept.inputRevision === session.inputRevision
        ? kept
        : {
            key: createKey(),
            language: locale,
            inputRevision: session.inputRevision,
          };
    attempt.current = next;
    sending.current = true;
    setPending(true);
    setNotice(null);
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
      if (isCurrent()) await report(problem);
    } finally {
      sending.current = false;
      setPending(false);
    }
  };

  return { start, pending, notice };
}
