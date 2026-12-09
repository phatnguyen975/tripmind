import { useCallback, useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import type {
  PlanningEvaluation,
  PlanningViolation,
} from "../api/planningSchemas";
import type { Schedule } from "../api/scheduleSchemas";
import { saveSchedule } from "../api/schedulesApi";
import {
  describePlanningProblem,
  type PlanningProblem,
} from "./planningProblem";

/** What the Save dialog shows: the evaluation the creator is reviewing. */
export interface SaveDialog {
  /** `changed` is the confirmation that follows a changed estimate. */
  stage: "review" | "changed";
  evaluation: PlanningEvaluation;
}

export type SaveStatus =
  "idle" | "saving" | "unavailable" | "error" | "keyReused";

interface Options {
  client: HttpClient;
  locale: SupportedLocale;
  sessionId: string;
  /** Makes the `Idempotency-Key` of one review dialog. */
  createKey: () => string;
  isCurrent: () => boolean;
  onSaved: (schedule: Schedule) => void;
  /** The evaluation a rejected Save returned replaces the shown one. */
  onEvaluation: (evaluation: PlanningEvaluation) => void;
  /** The schedule broke rules: the dialog is closed. */
  onInvalid: (
    violations: PlanningViolation[],
    evaluation: PlanningEvaluation,
  ) => void;
  /** A stale revision, a closed or missing session, a denial or an expiry. */
  onProblem: (problem: PlanningProblem) => void;
}

interface Reviewed {
  inputRevision: number;
  draftRevision: number;
  estimateDigest: string;
}

/**
 * The review dialog and its Save. Pressing Save opens the dialog with a new
 * key. The key is reused to retry the same submission after a service
 * failure and to confirm a changed estimate, and is replaced once the
 * server says an accepted Save used it for another submission.
 */
export function useScheduleSave({
  client,
  locale,
  sessionId,
  createKey,
  isCurrent,
  onSaved,
  onEvaluation,
  onInvalid,
  onProblem,
}: Options) {
  const [dialog, setDialog] = useState<SaveDialog | null>(null);
  const [status, setStatus] = useState<SaveStatus>("idle");
  const key = useRef("");
  const reviewed = useRef<Reviewed | null>(null);
  const saving = useRef(false);

  const open = useCallback(
    (evaluation: PlanningEvaluation) => {
      key.current = createKey();
      reviewed.current = {
        inputRevision: evaluation.inputRevision,
        draftRevision: evaluation.draftRevision,
        estimateDigest: evaluation.estimateDigest,
      };
      setStatus("idle");
      setDialog({ stage: "review", evaluation });
    },
    [createKey],
  );

  const close = useCallback(() => {
    if (!saving.current) setDialog(null);
  }, []);

  const confirm = useCallback(async () => {
    const submission = reviewed.current;
    if (saving.current || !submission) return;
    saving.current = true;
    setStatus("saving");
    try {
      const saved = await saveSchedule(
        client,
        { sessionId, ...submission },
        { idempotencyKey: key.current, locale },
      );
      if (!isCurrent()) return;
      setDialog(null);
      setStatus("idle");
      onSaved(saved);
    } catch (error) {
      if (!isCurrent()) return;
      const problem = describePlanningProblem(error);
      switch (problem.kind) {
        case "estimateChanged":
          // The confirmation saves the revised estimate under the same key,
          // because a rejected Save binds nothing.
          reviewed.current = {
            ...submission,
            estimateDigest: problem.evaluation.estimateDigest,
          };
          onEvaluation(problem.evaluation);
          setStatus("idle");
          setDialog({ stage: "changed", evaluation: problem.evaluation });
          break;
        case "scheduleInvalid":
          setDialog(null);
          setStatus("idle");
          onEvaluation(problem.evaluation);
          onInvalid(problem.violations, problem.evaluation);
          break;
        case "idempotencyKeyReused":
          key.current = createKey();
          setStatus("keyReused");
          break;
        case "unavailable":
          setStatus("unavailable");
          break;
        case "revisionStale":
        case "sessionClosed":
        case "sessionNotFound":
        case "accessDenied":
        case "unauthenticated":
          setDialog(null);
          setStatus("idle");
          onProblem(problem);
          break;
        default:
          setStatus("error");
      }
    } finally {
      saving.current = false;
    }
  }, [
    client,
    sessionId,
    locale,
    createKey,
    isCurrent,
    onSaved,
    onEvaluation,
    onInvalid,
    onProblem,
  ]);

  return { dialog, status, open, close, confirm };
}
