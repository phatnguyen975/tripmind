import type {
  PlanningDraft,
  PlanningEvaluation,
  PlanningSession,
  PlanningViolation,
  PlanningWarning,
} from "../api/planningSchemas";

// The backend computes every rule, amount, violation and warning. This model
// only arranges the returned evaluation for the planner's screens, and holds
// no cap value because the contract never gives one.

export type SaveBlocker = "closed" | "unavailable" | "problems";

export interface ReviewPerson {
  participantId: string;
  name: string;
  amountVnd: number;
  incomplete: boolean;
  overCap: boolean;
}

export interface ReviewTotal {
  amountVnd: number;
  budgetVnd: number;
  budgetKind: "individual" | "group";
  overBudget: boolean;
  /** The total, clamped to the budget for a meter. */
  meterValue: number;
}

/** A violation or warning to show, with where it belongs. */
export interface ReviewNote {
  code: string;
  message: string;
  stopId: string | null;
  date: string | null;
  civilDate: string | null;
  /** The stop to move focus to; only a violation on a draft stop has one. */
  goToStopId: string | null;
}

export interface StopNotes {
  violations: ReviewNote[];
  warnings: ReviewNote[];
}

export interface EvaluationReview {
  saveBlocker: SaveBlocker | null;
  people: ReviewPerson[];
  total: ReviewTotal | null;
  /** Every violation, in the order returned. */
  problems: ReviewNote[];
  /** Every warning, in the order returned. */
  warnings: ReviewNote[];
  problemCount: number;
  /** The notes of each draft stop that has any, keyed by `stopId`. */
  stopNotes: Record<string, StopNotes>;
  releaseVersion: string | null;
}

export interface ReviewInput {
  evaluationStatus: PlanningSession["evaluationStatus"];
  evaluation: PlanningEvaluation | null;
  draft: PlanningDraft;
}

function saveBlocker(
  status: ReviewInput["evaluationStatus"],
  problemCount: number,
): SaveBlocker | null {
  if (status === "closed") return "closed";
  if (status === "unavailable") return "unavailable";
  return problemCount > 0 ? "problems" : null;
}

/** Arranges an evaluation and the draft it evaluated for the planner. */
export function reviewEvaluation({
  evaluationStatus,
  evaluation,
  draft,
}: ReviewInput): EvaluationReview {
  const draftStops = new Set(
    draft.itinerary.flatMap(({ stops }) => stops.map(({ stopId }) => stopId)),
  );
  const note = (
    item: PlanningViolation | PlanningWarning,
    goToStop: boolean,
  ): ReviewNote => {
    const stopId = item.stopId ?? null;
    return {
      code: item.code,
      message: item.message,
      stopId,
      date: item.date ?? null,
      civilDate: item.civilDate ?? null,
      goToStopId:
        goToStop && stopId !== null && draftStops.has(stopId) ? stopId : null,
    };
  };

  const problems = (evaluation?.violations ?? []).map((item) =>
    note(item, true),
  );
  const warnings = (evaluation?.warnings ?? []).map((item) =>
    note(item, false),
  );

  const stopNotes: Record<string, StopNotes> = {};
  const notesOf = (stopId: string) =>
    (stopNotes[stopId] ??= { violations: [], warnings: [] });
  for (const item of problems) {
    if (item.stopId !== null && draftStops.has(item.stopId)) {
      notesOf(item.stopId).violations.push(item);
    }
  }
  for (const item of warnings) {
    if (item.stopId !== null && draftStops.has(item.stopId)) {
      notesOf(item.stopId).warnings.push(item);
    }
  }

  const total =
    evaluation === null
      ? null
      : {
          amountVnd: evaluation.totalVnd,
          budgetVnd: evaluation.budget.amountVnd,
          budgetKind: evaluation.budget.kind,
          overBudget: evaluation.totalVnd > evaluation.budget.amountVnd,
          meterValue: Math.min(
            evaluation.totalVnd,
            evaluation.budget.amountVnd,
          ),
        };

  return {
    saveBlocker: saveBlocker(evaluationStatus, problems.length),
    people: (evaluation?.participants ?? []).map((person) => ({
      participantId: person.participantId,
      name: person.displayName,
      amountVnd: person.estimateVnd,
      incomplete: !person.complete,
      overCap: person.exceedsApplicableCap,
    })),
    total,
    problems,
    warnings,
    problemCount: problems.length,
    stopNotes,
    releaseVersion: evaluation?.release.version ?? null,
  };
}
