import { useId, useState } from "react";
import { useLocale } from "@/shared/i18n";
import { Button, inputBaseClasses } from "@/shared/ui";
import {
  planningMode,
  type PlanningMode,
  type ReportReason,
} from "../api/stopReportSchemas";
import { stopFeedbackMessages } from "../locales/messages";
import { listReportReasons } from "../model/reportReasons";
import { ReportFilter } from "./ReportFilter";

// A select option cannot have an empty value, so "no filter" has its own.
const ALL = "all";

/** The applied filters. An empty value is a filter that is not set. */
export interface AdminFilters {
  reason: ReportReason | "";
  mode: PlanningMode | "";
  scheduleId: string;
  runId: string;
}

export function AdminStopReportFilters({
  filters,
  onChange,
}: {
  filters: AdminFilters;
  onChange: (filters: AdminFilters) => void;
}) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale];
  const { scheduleId, runId } = filters;
  // What is typed waits for Apply, and gives way when the applied value
  // changes by another route, such as Clear filters or the back button.
  const [typed, setTyped] = useState({ scheduleId, runId });
  const [applied, setApplied] = useState({ scheduleId, runId });
  if (applied.scheduleId !== scheduleId || applied.runId !== runId) {
    setApplied({ scheduleId, runId });
    setTyped({ scheduleId, runId });
  }
  const all = { value: ALL, label: copy.filterAll } as const;

  return (
    <form
      className="flex flex-wrap items-end gap-3"
      onSubmit={(event) => {
        event.preventDefault();
        const next = {
          scheduleId: typed.scheduleId.trim(),
          runId: typed.runId.trim(),
        };
        setTyped(next);
        onChange({ ...filters, ...next });
      }}
    >
      <ReportFilter
        label={copy.filterReason}
        value={filters.reason || ALL}
        options={[
          all,
          ...listReportReasons(locale).map((option) => ({
            value: option.reason,
            label: option.label,
          })),
        ]}
        onValueChange={(reason) =>
          onChange({ ...filters, reason: reason === ALL ? "" : reason })
        }
      />
      <ReportFilter
        label={copy.admin.filterMode}
        value={filters.mode || ALL}
        options={[
          all,
          ...planningMode.options.map((mode) => ({
            value: mode,
            label: copy.modes[mode],
          })),
        ]}
        onValueChange={(mode) =>
          onChange({ ...filters, mode: mode === ALL ? "" : mode })
        }
      />
      <IdentifierInput
        label={copy.admin.filterScheduleId}
        value={typed.scheduleId}
        onChange={(value) => setTyped({ ...typed, scheduleId: value })}
      />
      <IdentifierInput
        label={copy.admin.filterRunId}
        value={typed.runId}
        onChange={(value) => setTyped({ ...typed, runId: value })}
      />
      <Button type="submit">{copy.admin.applyFilters}</Button>
    </form>
  );
}

function IdentifierInput({
  label,
  value,
  onChange,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
}) {
  const id = useId();
  return (
    <div className="min-w-0 flex-1 basis-48 space-y-1">
      <label htmlFor={id} className="block text-sm font-semibold">
        {label}
      </label>
      <input
        id={id}
        type="text"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        autoComplete="off"
        spellCheck={false}
        className={`${inputBaseClasses} w-full`}
      />
    </div>
  );
}
