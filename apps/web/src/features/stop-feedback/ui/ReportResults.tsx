import type {
  InfiniteData,
  UseInfiniteQueryResult,
} from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner } from "@/shared/ui";
import type { StopReportPage } from "../api/stopReportSchemas";
import { stopFeedbackMessages } from "../locales/messages";
import { describeStopReportProblem } from "../model/stopReportProblem";
import { StopReportCard } from "./StopReportCard";

/**
 * The outcome of reading one filtered report list. Give it a key that names
 * the filters, so that focus asked of one list never lands in another.
 */
export function ReportResults({
  reports,
  filtered,
  onClearFilters,
  ownList = false,
}: {
  reports: UseInfiniteQueryResult<InfiniteData<StopReportPage>>;
  /** A filter is set, so an empty result can be cleared. */
  filtered: boolean;
  onClearFilters: () => void;
  /** The member's own list, where each card names its schedule. */
  ownList?: boolean;
}) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale];
  const list = useRef<HTMLUListElement>(null);
  const [focusIndex, setFocusIndex] = useState<number | null>(null);
  const items = reports.data?.pages.flatMap((page) => page.items) ?? [];
  const problem = reports.error
    ? describeStopReportProblem(reports.error)
    : null;

  useEffect(() => {
    if (focusIndex === null) return;
    const card = list.current?.querySelectorAll("li")[focusIndex];
    if (!card) return;
    card.focus();
    setFocusIndex(null);
  }, [focusIndex, items.length]);

  if (problem?.kind === "scheduleNotFound") {
    return (
      <FeedbackBanner
        tone="error"
        title={copy.notFoundTitle}
        message={copy.notFoundBody}
      />
    );
  }
  if (problem?.kind === "invalidListQuery") {
    return <FeedbackBanner tone="error" message={copy.invalidQueryError} />;
  }
  if (!reports.data) {
    return reports.isError ? (
      <FeedbackBanner
        tone="error"
        message={copy.loadError}
        action={
          <Button onClick={() => void reports.refetch()}>
            {copy.tryAgain}
          </Button>
        }
      />
    ) : (
      <p role="status">{copy.loading}</p>
    );
  }
  // The reports shown are from before the read that failed.
  const stale = reports.isRefetchError && (
    <FeedbackBanner
      tone="error"
      message={copy.loadError}
      action={
        <Button onClick={() => void reports.refetch()}>{copy.tryAgain}</Button>
      }
    />
  );
  if (items.length === 0 && !reports.hasNextPage) {
    return (
      <div className="space-y-3">
        {stale}
        <p>{copy.empty}</p>
        {filtered && (
          <Button onClick={onClearFilters}>{copy.clearFilters}</Button>
        )}
      </div>
    );
  }
  return (
    <>
      {stale}
      <ul ref={list} className="space-y-3">
        {items.map((report) => (
          <StopReportCard
            key={report.reportId}
            report={report}
            ownList={ownList}
          />
        ))}
      </ul>
      {reports.isFetchNextPageError ? (
        <FeedbackBanner
          tone="error"
          message={copy.loadError}
          action={
            <Button onClick={() => void reports.fetchNextPage()}>
              {copy.tryAgain}
            </Button>
          }
        />
      ) : (
        reports.hasNextPage && (
          <Button
            disabled={reports.isFetchingNextPage}
            onClick={() => {
              setFocusIndex(items.length);
              void reports.fetchNextPage();
            }}
          >
            {copy.showMore}
          </Button>
        )
      )}
    </>
  );
}
