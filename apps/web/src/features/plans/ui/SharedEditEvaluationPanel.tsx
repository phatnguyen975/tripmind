import { Button } from "@/shared/ui";
import type { SharedScheduleEvaluation } from "../api/scheduleSchemas";
import type { plansMessages } from "../locales/messages";

type PlansMessages = (typeof plansMessages)["vi"];

function formatVnd(amount: number | null): string {
  if (amount === null) return "—";
  return `${new Intl.NumberFormat("vi-VN").format(amount)} ₫`;
}

export interface SharedEditEvaluationPanelProps {
  copy: PlansMessages;
  evaluation: SharedScheduleEvaluation | null;
  isChecking: boolean;
  isUnavailable: boolean;
  hasStaleReview: boolean;
  issueSummaryRef: React.RefObject<HTMLHeadingElement | null>;
  onCheck: () => void;
  onOpenReview: () => void;
  onGoToStop: (stopId: string) => void;
}

export function SharedEditEvaluationPanel({
  copy,
  evaluation,
  isChecking,
  isUnavailable,
  hasStaleReview,
  issueSummaryRef,
  onCheck,
  onOpenReview,
  onGoToStop,
}: SharedEditEvaluationPanelProps) {
  return (
    <aside className="space-y-4 rounded-[var(--radius-surface)] border border-[var(--line)]/40 bg-[var(--surface)] p-5">
      <h2 className="text-xl font-bold">{copy.sharedEditChecksHeading}</h2>
      <p className="text-sm text-[var(--muted)]">
        {copy.sharedEditChecksPlaceholder}
      </p>

      <div aria-live="polite" className="sr-only">
        {isChecking ? copy.sharedEditChecking : ""}
      </div>

      {hasStaleReview && !evaluation && (
        <p className="rounded-[var(--radius-control)] border border-[var(--line)]/50 bg-[var(--soft)] p-3 text-sm">
          {copy.sharedEditStaleReviewNotice}
        </p>
      )}

      {isUnavailable && (
        <div
          role="alert"
          className="space-y-2 rounded-[var(--radius-control)] border border-[var(--danger)]/40 bg-[var(--surface)] p-3"
        >
          <h3 className="font-semibold">{copy.sharedEditUnavailableTitle}</h3>
          <p className="text-sm text-[var(--muted)]">
            {copy.sharedEditUnavailableBody}
          </p>
          <Button
            type="button"
            variant="secondary"
            disabled={isChecking}
            onClick={onCheck}
          >
            {copy.sharedEditRetry}
          </Button>
        </div>
      )}

      {evaluation && (
        <div className="space-y-3">
          <div className="space-y-1 rounded-[var(--radius-control)] bg-[var(--soft)] p-3 text-sm">
            <p className="font-semibold">
              {copy.sharedEditTotalLabel}: {formatVnd(evaluation.totalVnd)}
            </p>
            <p className="text-[var(--muted)]">
              {copy.sharedEditBudgetLabel}:{" "}
              {formatVnd(evaluation.currentGroupBudgetVnd)}
            </p>
            {evaluation.participants.length > 0 && (
              <ul className="mt-2 space-y-1">
                {evaluation.participants.map((p) => (
                  <li key={p.participantId} className="flex justify-between">
                    <span>{p.displayName}</span>
                    <span>{formatVnd(p.estimateVnd)}</span>
                  </li>
                ))}
              </ul>
            )}
          </div>

          {evaluation.violations.length > 0 && (
            <div
              role="region"
              aria-label={copy.sharedEditViolationsHeading}
              className="space-y-2 rounded-[var(--radius-control)] border border-[var(--danger)]/40 p-3"
            >
              <h3
                ref={issueSummaryRef}
                tabIndex={-1}
                className="font-semibold text-[var(--danger)]"
              >
                {copy.sharedEditViolationsHeading}
              </h3>
              <ul className="space-y-2 text-sm">
                {evaluation.violations.map((v, idx) => (
                  <li
                    key={`${v.code}-${v.stopId ?? idx}`}
                    className="flex flex-wrap items-center justify-between gap-2"
                  >
                    <span>{v.message}</span>
                    {v.stopId && (
                      <Button
                        type="button"
                        variant="secondary"
                        onClick={() => onGoToStop(v.stopId!)}
                      >
                        {copy.sharedEditGoToStop}
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
            </div>
          )}

          {evaluation.warnings.length > 0 && (
            <div
              role="region"
              aria-label={copy.sharedEditWarningsHeading}
              className="space-y-1 rounded-[var(--radius-control)] border border-[var(--line)]/50 p-3 text-sm"
            >
              <h3 className="font-semibold">
                {copy.sharedEditWarningsHeading}
              </h3>
              <ul className="list-disc space-y-1 pl-4">
                {evaluation.warnings.map((w, idx) => (
                  <li key={`${w.code}-${idx}`}>{w.message}</li>
                ))}
              </ul>
            </div>
          )}
        </div>
      )}

      <div className="flex flex-wrap gap-2 pt-2">
        <Button type="button" disabled={isChecking} onClick={onCheck}>
          {isChecking ? copy.sharedEditChecking : copy.sharedEditCheckAction}
        </Button>
        {evaluation?.reviewDigest && (
          <Button type="button" variant="secondary" onClick={onOpenReview}>
            {copy.sharedEditOpenReview}
          </Button>
        )}
      </div>
    </aside>
  );
}
