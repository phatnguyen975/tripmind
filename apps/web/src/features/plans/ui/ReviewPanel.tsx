import { useEffect, useId, useRef, useState } from "react";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  FeedbackBanner,
  LiveAnnouncer,
  Panel,
  type Announcement,
} from "@/shared/ui";
import { plansMessages } from "../locales/messages";
import type { EvaluationReview } from "../model/evaluationReview";
import { NoteItem } from "./NoteList";
import { ReviewFigures } from "./ReviewFigures";

/** What a read of the session came to. */
export type RecheckResult =
  /** `problemCount` is null when the checks are unavailable or closed. */
  | { kind: "checked"; problemCount: number | null }
  | { kind: "failed" }
  | { kind: "skipped" };

interface Props {
  review: EvaluationReview;
  /** An Agent draft's stops with an unknown amount, by participant. */
  unknownCostStops?: Record<string, string[]>;
  /** The name of a stop in the shown draft, for Go to stop. */
  stopName: (stopId: string) => string;
  /** Why the writes lock the panel: a draft write runs or the plan is stale. */
  blocked: "writing" | "stale" | null;
  onGoToStop: (stopId: string) => void;
  onRecheck: () => Promise<RecheckResult>;
  /** Opens the review dialog of Save. */
  onSave?: () => void;
}

/** The Spending and checks panel of an open session. */
export function ReviewPanel({
  review,
  unknownCostStops,
  stopName,
  blocked,
  onGoToStop,
  onRecheck,
  onSave,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const headingId = useId();
  const hintId = useId();
  const root = useRef<HTMLElement>(null);
  const checking = useRef(false);
  const counter = useRef(0);
  const [failed, setFailed] = useState(false);
  const [announcement, setAnnouncement] = useState<Announcement | null>(null);
  const [focusRetry, setFocusRetry] = useState(0);

  const focus = (key: string) =>
    root.current
      ?.querySelector<HTMLElement>(`[data-focus-key="${key}"]`)
      ?.focus();

  useEffect(() => {
    if (focusRetry > 0) {
      root.current
        ?.querySelector<HTMLElement>('[data-focus-key="review-retry"]')
        ?.focus();
    }
  }, [focusRetry]);

  const recheck = async () => {
    // The button stays enabled while it reads, so focus never leaves it.
    if (checking.current || blocked) return;
    checking.current = true;
    try {
      const result = await onRecheck();
      if (result.kind === "skipped") return;
      if (result.kind === "failed") {
        setFailed(true);
        setFocusRetry((count) => count + 1);
        return;
      }
      setFailed(false);
      focus("review-again");
      if (result.problemCount !== null) {
        counter.current += 1;
        setAnnouncement({
          id: counter.current,
          message: copy.reviewProblemsAnnounced.replace(
            "{count}",
            String(result.problemCount),
          ),
        });
      }
    } finally {
      checking.current = false;
    }
  };

  const unavailable = review.saveBlocker === "unavailable";
  const hint =
    blocked === "stale"
      ? copy.reviewHintStale
      : blocked === "writing"
        ? copy.reviewHintWriting
        : review.saveBlocker === "unavailable"
          ? copy.reviewHintUnavailable
          : review.saveBlocker === "problems"
            ? copy.reviewHintProblems
            : null;

  return (
    <section ref={root} aria-labelledby={headingId}>
      <Panel className="space-y-4">
        <h2
          id={headingId}
          tabIndex={-1}
          data-focus-key="review-heading"
          className="text-xl font-bold"
        >
          {copy.reviewTitle}
        </h2>
        {unavailable ? (
          <p className="font-medium">{copy.reviewUnavailable}</p>
        ) : (
          <>
            <ReviewFigures
              review={review}
              personAction={(participantId) =>
                unknownCostStops?.[participantId]?.map((stopId) => (
                  <Button key={stopId} onClick={() => onGoToStop(stopId)}>
                    {copy.reviewUnknownCostAt.replace(
                      "{place}",
                      stopName(stopId),
                    )}
                  </Button>
                ))
              }
            />
            <div className="space-y-2">
              {review.problemCount > 0 ? (
                <>
                  <h3 className="font-bold">
                    {copy.reviewProblemsHeading.replace(
                      "{count}",
                      String(review.problemCount),
                    )}
                  </h3>
                  <ul className="space-y-2">
                    {review.problems.map((note, index) => (
                      <NoteItem
                        key={index}
                        note={note}
                        kind="violation"
                        action={
                          note.goToStopId && (
                            <Button
                              onClick={() => onGoToStop(note.goToStopId!)}
                            >
                              {copy.reviewGoToStop}
                              <span className="sr-only">
                                {" "}
                                {stopName(note.goToStopId)}
                              </span>
                            </Button>
                          )
                        }
                      />
                    ))}
                  </ul>
                </>
              ) : (
                <p className="font-semibold text-[var(--success)]">
                  {copy.reviewNoProblems}
                </p>
              )}
            </div>
            {review.warnings.length > 0 && (
              <div className="space-y-2">
                <h3 className="font-bold">
                  {copy.reviewWarningsHeading.replace(
                    "{count}",
                    String(review.warnings.length),
                  )}
                </h3>
                <ul className="space-y-2">
                  {review.warnings.map((note, index) => (
                    <NoteItem key={index} note={note} kind="warning" />
                  ))}
                </ul>
              </div>
            )}
            {review.releaseVersion && (
              <p className="text-sm text-[var(--muted)]">
                {copy.reviewRelease.replace("{version}", review.releaseVersion)}
              </p>
            )}
          </>
        )}
        {failed && (
          <FeedbackBanner
            tone="error"
            message={copy.reviewRecheckError}
            action={
              <Button
                data-focus-key="review-retry"
                onClick={() => void recheck()}
              >
                {copy.tryAgain}
              </Button>
            }
          />
        )}
        <div className="flex flex-wrap gap-2">
          <Button
            data-focus-key="review-again"
            disabled={blocked !== null}
            onClick={() => void recheck()}
          >
            {copy.reviewRecheck}
          </Button>
          <Button
            variant="primary"
            data-focus-key="review-save"
            disabled={hint !== null}
            aria-describedby={hint ? hintId : undefined}
            onClick={onSave}
          >
            {copy.reviewSave}
          </Button>
        </div>
        {hint && (
          <p id={hintId} className="text-sm text-[var(--muted)]">
            {hint}
          </p>
        )}
        <LiveAnnouncer announcement={announcement} testId="review-announcer" />
      </Panel>
    </section>
  );
}
