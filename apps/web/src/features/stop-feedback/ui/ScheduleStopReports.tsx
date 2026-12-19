import { useInfiniteQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import type { ReportReason } from "../api/stopReportSchemas";
import {
  listScheduleStopReports,
  stopReportsQueryKeys,
} from "../api/stopReportsApi";
import { stopFeedbackMessages } from "../locales/messages";
import { listReportReasons } from "../model/reportReasons";
import { describeStopReportProblem } from "../model/stopReportProblem";
import { useOwnReports } from "../model/useOwnReports";
import { MyStopReportsLink } from "./MyStopReportsLink";
import { ReportFilter } from "./ReportFilter";
import { ReportResults } from "./ReportResults";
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
  const [reason, setReason] = useState<ReportReason | typeof ALL>(ALL);
  const [stopId, setStopId] = useState(ALL);
  // A reload can drop the filtered stop, which leaves the filter no option.
  if (stopId !== ALL && !stops.some((stop) => stop.stopId === stopId)) {
    setStopId(ALL);
  }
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

  const all = { value: ALL, label: copy.filterAll } as const;
  const sessionKind = [reports.error, own.error]
    .map((error) => error && describeStopReportProblem(error).kind)
    .find((kind) => kind === "unauthenticated" || kind === "accessDenied");

  useEffect(() => {
    if (sessionKind) onSessionProblem(sessionKind);
  }, [sessionKind, onSessionProblem]);

  return (
    <section
      aria-labelledby={`${id}-heading`}
      className="min-w-0 space-y-4 rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2
          id={`${id}-heading`}
          ref={heading}
          tabIndex={-1}
          className="text-xl font-bold"
        >
          {copy.scheduleReportsTitle}
        </h2>
        <MyStopReportsLink />
      </div>
      <div className="flex flex-wrap gap-3">
        <ReportFilter
          label={copy.filterReason}
          value={reason}
          options={[
            all,
            ...listReportReasons(locale).map((option) => ({
              value: option.reason,
              label: option.label,
            })),
          ]}
          onValueChange={setReason}
        />
        <ReportFilter
          label={copy.filterStop}
          value={stopId}
          options={[
            all,
            ...stops.map((stop) => ({
              value: stop.stopId,
              label: stop.placeName,
            })),
          ]}
          onValueChange={setStopId}
        />
      </div>
      <ReportResults
        key={`${reason}:${stopId}`}
        reports={reports}
        renderReport={(report) => <StopReportCard report={report} />}
        filtered={reasonFilter !== null || stopFilter !== null}
        onClearFilters={() => {
          setReason(ALL);
          setStopId(ALL);
          // The button leaves with the filters.
          heading.current?.focus();
        }}
      />
    </section>
  );
}
