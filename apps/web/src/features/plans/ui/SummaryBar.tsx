import { useEffect, useRef } from "react";
import { formatVnd, useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { plansMessages } from "../locales/messages";
import type { EvaluationReview } from "../model/evaluationReview";

/**
 * The total against the budget and the problem count, stuck to the bottom
 * below 1024 px, where the spending panel is far down the page. From 1024 px
 * the panel is beside the itinerary and the bar is hidden.
 */
export function SummaryBar({
  review,
  onView,
}: {
  review: EvaluationReview;
  onView: () => void;
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const { total } = review;
  const bar = useRef<HTMLElement>(null);

  // A focused control scrolls into view above the bar, not under it: the
  // page keeps as much scroll padding as the bar is tall, which is none
  // while the bar is hidden.
  useEffect(() => {
    const node = bar.current;
    if (!node) return;
    const root = document.documentElement;
    const observer = new ResizeObserver(() => {
      const height = node.offsetHeight;
      root.style.scrollPaddingBlockEnd = height > 0 ? `${height + 8}px` : "";
    });
    observer.observe(node);
    return () => {
      observer.disconnect();
      root.style.scrollPaddingBlockEnd = "";
    };
  }, []);

  return (
    <section
      ref={bar}
      aria-label={copy.summaryBarLabel}
      data-summary-bar
      className="sticky bottom-0 z-20 flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-t border-[var(--line)] bg-[var(--surface)] px-1 py-3 lg:hidden"
    >
      <p className="min-w-0 font-semibold break-words">
        {review.saveBlocker === "unavailable" || total === null ? (
          copy.summaryUnavailable
        ) : (
          <>
            {copy.reviewOfBudget
              .replace("{total}", formatVnd(total.amountVnd, locale))
              .replace("{budget}", formatVnd(total.budgetVnd, locale))}
            {" · "}
            {review.problemCount > 0
              ? copy.summaryProblems.replace(
                  "{count}",
                  String(review.problemCount),
                )
              : copy.summaryNoProblems}
          </>
        )}
      </p>
      <Button onClick={onView}>{copy.summaryView}</Button>
    </section>
  );
}
