import { formatDateTime, useLocale } from "@/shared/i18n";
import { useMediaQuery } from "@/shared/ui";
import type { ToolCall } from "../api/adminStopReportSchemas";
import { stopFeedbackMessages } from "../locales/messages";
import {
  describeArgumentValidity,
  describeAttemptOutcome,
  describeCallOrigin,
  describeDuration,
} from "../model/runEvidenceLabels";

const columns = [
  "event",
  "tool",
  "origin",
  "argumentsValid",
  "outcome",
  "time",
  "duration",
] as const;

/** A table from 640 CSS px; below it, one labeled card for each call. */
export function ToolCallsTable({
  calls,
  labelledBy,
}: {
  calls: ToolCall[];
  /** The heading above the calls. */
  labelledBy: string;
}) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale].admin;
  const wide = useMediaQuery("(min-width: 640px)");

  const values = (call: ToolCall) => ({
    event: String(call.eventNo),
    // Tool names are stable identifiers, shown as recorded.
    tool: call.tool ? (
      <code className="font-mono">{call.tool}</code>
    ) : (
      copy.notRecorded
    ),
    origin: describeCallOrigin(locale, call.origin),
    argumentsValid: describeArgumentValidity(locale, call.argumentsValid),
    outcome: describeAttemptOutcome(locale, call.outcome),
    time: formatDateTime(call.recordedAt, locale),
    duration: describeDuration(locale, call.durationMs),
  });

  if (!wide) {
    return (
      <ul aria-labelledby={labelledBy} className="space-y-3">
        {calls.map((call) => {
          const value = values(call);
          return (
            <li
              key={call.eventNo}
              className="rounded-[var(--radius-control)] border border-[var(--line)] p-3"
            >
              <dl className="grid gap-2 text-sm">
                {columns.map((column) => (
                  <div key={column} className="min-w-0">
                    <dt className="text-xs font-bold text-[var(--muted)]">
                      {copy.columns[column]}
                    </dt>
                    <dd className="[overflow-wrap:anywhere]">
                      {value[column]}
                    </dd>
                  </div>
                ))}
              </dl>
            </li>
          );
        })}
      </ul>
    );
  }

  return (
    <div
      role="region"
      aria-label={copy.toolCallsTitle}
      tabIndex={0}
      className="overflow-x-auto"
    >
      <table className="w-full border-collapse text-left text-sm">
        <caption className="sr-only">{copy.toolCallsTitle}</caption>
        <thead>
          <tr className="border-b border-[var(--line)] text-[var(--muted)]">
            {columns.map((column) => (
              <th key={column} scope="col" className="px-2 py-2">
                {copy.columns[column]}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y divide-[var(--line)]/60">
          {calls.map((call) => {
            const value = values(call);
            return (
              <tr key={call.eventNo}>
                <th scope="row" className="px-2 py-2 font-normal">
                  {value.event}
                </th>
                {columns.slice(1).map((column) => (
                  <td key={column} className="px-2 py-2">
                    {value[column]}
                  </td>
                ))}
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
