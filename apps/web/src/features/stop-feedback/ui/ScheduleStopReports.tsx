import { useInfiniteQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner, Select } from "@/shared/ui";
import type { ReportReason } from "../api/stopReportSchemas";
import {
  listScheduleStopReports,
  stopReportsQueryKeys,
} from "../api/stopReportsApi";
import { stopFeedbackMessages } from "../locales/messages";
import { listReportReasons } from "../model/reportReasons";
import { describeStopReportProblem } from "../model/stopReportProblem";
import { useOwnReports } from "../model/useOwnReports";
import { StopReportCard } from "./StopReportCard";

// A select option cannot have an empty value, so "no filter" has its own.
const ALL = "all";

export interface ScheduleStopReportsProps {
  client: HttpClient;
  accountId: string;
  scheduleId: string;
  revision: number;
  /** The stops of the schedule, offered as a filter. */
  stops: { stopId: string; placeName: string }[];
  /** A read found that the session or its access has ended. */
  onSessionProblem: (kind: "unauthenticated" | "accessDenied") => void;
}

/** Every report on the schedule that the member may read, newest first. */
export function ScheduleStopReports({
  client,
  accountId,
  scheduleId,
  revision,
  stops,
  onSessionProblem,
}: ScheduleStopReportsProps) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale];
  const id = useId();
  const heading = useRef<HTMLHeadingElement>(null);
  const list = useRef<HTMLUListElement>(null);
  const [reason, setReason] = useState<ReportReason | typeof ALL>(ALL);
  const [stopId, setStopId] = useState(ALL);
  const [focusIndex, setFocusIndex] = useState<number | null>(null);
  const reasonFilter = reason === ALL ? null : reason;
  const stopFilter = stopId === ALL ? null : stopId;

  const reports = useInfiniteQuery({
    queryKey: stopReportsQueryKeys.list(
      accountId,
      scheduleId,
      reasonFilter,
      stopFilter,
    ),
    initialPageParam: null as string | null,
    queryFn: ({ signal, pageParam }) =>
      listScheduleStopReports(client, scheduleId, {
        locale,
        signal,
        reason: reasonFilter,
        stopId: stopFilter,
        cursor: pageParam,
      }),
    getNextPageParam: (page) => page.nextCursor,
    retry: false,
    gcTime: 0,
  });
  // The stop chips read this too; here it only reports a lost session.
  const own = useOwnReports({ client, accountId, scheduleId, revision });

  const items = reports.data?.pages.flatMap((page) => page.items) ?? [];
  const problem = reports.error
    ? describeStopReportProblem(reports.error)
    : null;
  const sessionKind = [reports.error, own.error]
    .map((error) => error && describeStopReportProblem(error).kind)
    .find((kind) => kind === "unauthenticated" || kind === "accessDenied");

  useEffect(() => {
    if (sessionKind) onSessionProblem(sessionKind);
  }, [sessionKind, onSessionProblem]);

  useEffect(() => {
    if (focusIndex === null) return;
    const card = list.current?.querySelectorAll("li")[focusIndex];
    if (!card) return;
    card.focus();
    setFocusIndex(null);
  }, [focusIndex, items.length]);

  const filter = <T extends string>(
    name: string,
    label: string,
    value: T,
    options: { value: T; label: string }[],
    onChange: (next: T) => void,
  ) => (
    <div className="min-w-0 flex-1 basis-48 space-y-1">
      <span id={`${id}-${name}-label`} className="block text-sm font-semibold">
        {label}
      </span>
      <Select
        id={`${id}-${name}`}
        labelledBy={`${id}-${name}-label`}
        variant="field"
        value={value}
        options={options}
        onValueChange={(next) => {
          setFocusIndex(null);
          onChange(next);
        }}
      />
    </div>
  );
  const all = { value: ALL, label: copy.filterAll } as const;

  let content;
  if (problem?.kind === "scheduleNotFound") {
    content = (
      <FeedbackBanner
        tone="error"
        title={copy.notFoundTitle}
        message={copy.notFoundBody}
      />
    );
  } else if (problem?.kind === "invalidListQuery") {
    content = <FeedbackBanner tone="error" message={copy.invalidQueryError} />;
  } else if (!reports.data) {
    content = reports.isError ? (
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
  } else if (items.length === 0 && !reports.hasNextPage) {
    content = (
      <div className="space-y-3">
        <p>{copy.empty}</p>
        {(reasonFilter || stopFilter) && (
          <Button
            onClick={() => {
              setReason(ALL);
              setStopId(ALL);
              // The button leaves with the filters.
              heading.current?.focus();
            }}
          >
            {copy.clearFilters}
          </Button>
        )}
      </div>
    );
  } else {
    content = (
      <>
        <ul ref={list} className="space-y-3">
          {items.map((report) => (
            <StopReportCard key={report.reportId} report={report} />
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

  return (
    <section
      aria-labelledby={`${id}-heading`}
      className="min-w-0 space-y-4 rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-5"
    >
      <h2
        id={`${id}-heading`}
        ref={heading}
        tabIndex={-1}
        className="text-xl font-bold"
      >
        {copy.scheduleReportsTitle}
      </h2>
      <div className="flex flex-wrap gap-3">
        {filter(
          "reason",
          copy.filterReason,
          reason,
          [
            all,
            ...listReportReasons(locale).map((option) => ({
              value: option.reason,
              label: option.label,
            })),
          ],
          setReason,
        )}
        {filter(
          "stop",
          copy.filterStop,
          stopId,
          [
            all,
            ...stops.map((stop) => ({
              value: stop.stopId,
              label: stop.placeName,
            })),
          ],
          setStopId,
        )}
      </div>
      {content}
    </section>
  );
}
