import type {
  InfiniteData,
  UseInfiniteQueryResult,
} from "@tanstack/react-query";
import {
  useEffect,
  useId,
  useRef,
  useState,
  type ReactNode,
  type Ref,
} from "react";
import { useLocale } from "@/shared/i18n";
import { Button, Panel, Select } from "@/shared/ui";
import type {
  AgentUsageLimitChange,
  AgentUsageLimitChangePage,
  AgentUsageScope,
} from "../api/agentUsageLimitsApi";
import { agentLimitsMessages } from "../locales/agentLimitsMessages";
import { AgentLimitTime } from "./AgentLimitTime";

export interface AgentLimitHistoryProps {
  history: UseInfiniteQueryResult<InfiniteData<AgentUsageLimitChangePage>>;
  /** `null` lists both scopes. */
  scope: AgentUsageScope | null;
  onScopeChange: (scope: AgentUsageScope | null) => void;
}

/** The recorded limit changes, newest first, with a filter by scope. */
export function AgentLimitHistory({
  history,
  scope,
  onScopeChange,
}: AgentLimitHistoryProps) {
  const { locale } = useLocale();
  const copy = agentLimitsMessages[locale];
  const titleId = useId();
  const labelId = useId();
  const selectId = useId();
  const [filterUsed, setFilterUsed] = useState(false);
  const items = history.data?.pages.flatMap((page) => page.items);
  const count = items?.length ?? 0;
  const { hasNextPage } = history;
  const table = useRef<HTMLDivElement>(null);
  const more = useRef<HTMLButtonElement>(null);
  // Where the changes that **Show more** asked for will start.
  const revealFrom = useRef<number | null>(null);
  // A failed next page keeps the rows that are already shown.
  const failed = history.isError && !history.isFetchNextPageError;
  const neverChanged = scope === null && items?.length === 0;
  // The filter appears with the first history and then stays, so that it
  // keeps focus while another scope loads.
  const filterShown = !neverChanged && (filterUsed || items !== undefined);

  const select = (next: AgentUsageScope | null) => {
    setFilterUsed(true);
    revealFrom.current = null;
    onScopeChange(next);
  };

  // The action may be gone with the last page, so focus follows the changes.
  useEffect(() => {
    const from = revealFrom.current;
    if (from === null || (count <= from && hasNextPage)) return;
    revealFrom.current = null;
    // A reader who has moved on while the page loaded is left there.
    const focused = document.activeElement;
    if (focused !== document.body && focused !== more.current) return;
    const headers = table.current?.querySelectorAll<HTMLElement>("tbody th");
    // A last page may bring nothing: the table itself then takes focus.
    (headers?.[from] ?? table.current)?.focus();
  }, [count, hasNextPage]);

  let body: ReactNode;
  if (failed) {
    body = (
      <div role="alert" className="space-y-3">
        <p>{copy.loadError}</p>
        <Button onClick={() => void history.refetch()}>{copy.tryAgain}</Button>
      </div>
    );
  } else if (!items) {
    body = <p role="status">{copy.loading}</p>;
  } else if (neverChanged) {
    body = <p>{copy.historyEmpty}</p>;
  } else if (items.length === 0) {
    body = (
      <div className="space-y-3">
        <p>{copy.historyEmptyFiltered}</p>
        <Button
          onClick={() => {
            // This action goes away, and the filter shows what it did.
            document.getElementById(selectId)?.focus();
            select(null);
          }}
        >
          {copy.showAllScopes}
        </Button>
      </div>
    );
  } else {
    body = (
      <>
        <ChangeTable ref={table} items={items} />
        {history.isFetchNextPageError ? (
          <p role="alert">{copy.loadError}</p>
        ) : null}
        {history.hasNextPage ? (
          <Button
            ref={more}
            onClick={() => {
              if (history.isFetchingNextPage) return;
              revealFrom.current = count;
              void history.fetchNextPage();
            }}
          >
            {copy.showMore}
          </Button>
        ) : null}
      </>
    );
  }

  return (
    <Panel role="region" aria-labelledby={titleId} className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-2">
        {/* Wider fonts wrap the heading beside the filter, not the filter. */}
        <h2
          id={titleId}
          className="min-w-0 flex-1 basis-28 text-lg font-bold break-words"
        >
          {copy.historyTitle}
        </h2>
        {filterShown ? (
          <div className="flex flex-wrap items-center gap-2">
            <span id={labelId} className="text-sm font-semibold">
              {copy.filterLabel}
            </span>
            {/* Without its own box the full-width trigger squeezes the label. */}
            <div>
              <Select
                id={selectId}
                labelledBy={labelId}
                variant="field"
                value={scope ?? "all"}
                options={[
                  { value: "all", label: copy.filterAll },
                  { value: "individual", label: copy["scope.individual"] },
                  { value: "group", label: copy["scope.group"] },
                ]}
                onValueChange={(next) => select(next === "all" ? null : next)}
              />
            </div>
          </div>
        ) : null}
      </div>
      {body}
    </Panel>
  );
}

/** A table from 48rem; below it, each change is stacked with its labels. */
function ChangeTable({
  ref,
  items,
}: {
  ref: Ref<HTMLDivElement>;
  items: AgentUsageLimitChange[];
}) {
  const { locale } = useLocale();
  const copy = agentLimitsMessages[locale];
  const cell = "py-1 md:px-3 md:py-3 max-md:block";
  const label = (text: string) => (
    <span className="block text-xs font-bold text-[var(--muted)] md:hidden">
      {text}
    </span>
  );
  return (
    <div
      ref={ref}
      role="region"
      aria-label={copy.historyRegion}
      tabIndex={0}
      className="overflow-x-auto"
    >
      <table className="w-full border-collapse text-left text-sm break-words max-md:block">
        <thead className="max-md:sr-only">
          <tr className="border-b border-[var(--line)] text-[var(--muted)]">
            {[copy.colTime, copy.colScope, copy.colChange, copy.colAdmin].map(
              (column) => (
                <th key={column} scope="col" className="px-3 py-2">
                  {column}
                </th>
              ),
            )}
          </tr>
        </thead>
        <tbody className="divide-y divide-[var(--line)]/60 max-md:block">
          {items.map((item) => (
            <tr key={item.changeId} className="max-md:block max-md:py-3">
              {/* Focusable only for **Show more** to move to. */}
              <th scope="row" tabIndex={-1} className={`font-normal ${cell}`}>
                {label(copy.colTime)}
                <AgentLimitTime iso={item.changedAt} locale={locale} />
              </th>
              <td className={cell}>
                {label(copy.colScope)}
                {copy[`scope.${item.scope}`]}
              </td>
              <td className={cell}>
                {label(copy.colChange)}
                {`${item.previousLimit} → ${item.newLimit}`}
              </td>
              <td className={cell}>
                {label(copy.colAdmin)}
                {item.changedBy.displayName}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
