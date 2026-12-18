import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { formatDateTime, useLocale } from "@/shared/i18n";
import {
  Button,
  FeedbackBanner,
  LiveAnnouncer,
  Panel,
  StatusChip,
  type Announcement,
} from "@/shared/ui";
import {
  listMyGroupNames,
  listMySchedules,
  schedulesQueryKeys,
} from "../api/schedulesApi";
import type { SchedulePage, ScheduleSummary } from "../api/scheduleSchemas";
import { plansMessages } from "../locales/messages";
import {
  usePlanRequestOutcome,
  type PlanAccessProps,
} from "../model/planAccess";
import { describeTrip } from "../model/tripLabels";
import { PlanAccessGate } from "./PlanAccessGate";

const SAVED_PATH = "/plans?tab=saved";

const linkButton =
  "inline-flex min-h-[44px] items-center rounded-[var(--radius-control)] border px-3.5 py-2 font-semibold no-underline";

/** Schedules of every loaded page, each once, in server order. */
function uniqueSchedules(pages: SchedulePage[] | undefined) {
  const seen = new Set<string>();
  const schedules: ScheduleSummary[] = [];
  for (const item of pages?.flatMap((page) => page.items) ?? []) {
    if (seen.has(item.scheduleId)) continue;
    seen.add(item.scheduleId);
    schedules.push(item);
  }
  return schedules;
}

/** The Saved tab: the schedules the member can read, newest first. */
export function SavedTab(props: PlanAccessProps) {
  const { client, account, isCurrent } = props;
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const headingId = useId();
  const heading = useRef<HTMLHeadingElement>(null);
  const list = useRef<HTMLUListElement>(null);
  const [params] = useSearchParams();
  // Sent unchanged: the server decides whether the filter is valid.
  const groupId = params.get("group");
  const accountId = account?.id ?? "";
  const [announcement, setAnnouncement] = useState<Announcement | null>(null);
  const [focusCardIndex, setFocusCardIndex] = useState<number | null>(null);

  const schedules = useInfiniteQuery({
    queryKey: schedulesQueryKeys.list(accountId, locale, groupId),
    initialPageParam: null as string | null,
    queryFn: ({ signal, pageParam }) =>
      listMySchedules(client, { locale, signal, cursor: pageParam, groupId }),
    getNextPageParam: (page) => page.nextCursor,
    retry: false,
    gcTime: 0,
  });
  // The filter links come from the member's groups, not from the loaded
  // schedules. Without them the list still works.
  const groups = useQuery({
    queryKey: schedulesQueryKeys.groupNames(accountId),
    queryFn: ({ signal }) => listMyGroupNames(client, signal),
    retry: false,
    gcTime: 0,
  });

  const kind = usePlanRequestOutcome(schedules.error, props);
  const items = uniqueSchedules(schedules.data?.pages);
  const load =
    kind === "accessDenied"
      ? "denied"
      : schedules.data || kind === "invalidQuery"
        ? "ready"
        : schedules.isError
          ? "error"
          : "pending";

  const showMore = async () => {
    const before = items.length;
    const result = await schedules.fetchNextPage();
    if (result.isError || !isCurrent()) return;
    const added = uniqueSchedules(result.data?.pages).length - before;
    setAnnouncement((previous) => ({
      id: (previous?.id ?? 0) + 1,
      message: copy.savedLoadedMore.replace("{count}", String(added)),
    }));
    // The button leaves with the last page, so focus goes to the first new
    // card instead of the document start. The effect below waits for the new
    // cards to render, so it cannot run against the previous page.
    if (!result.hasNextPage) setFocusCardIndex(before);
  };

  const itemCount = items.length;
  useEffect(() => {
    if (focusCardIndex === null) return;
    const card = list.current?.querySelectorAll("li")[focusCardIndex];
    const target = card?.querySelector<HTMLElement>("a");
    if (!target) return;
    target.focus();
    setFocusCardIndex(null);
  }, [focusCardIndex, itemCount]);

  const filterLink = (to: string, label: string, current: boolean) => (
    <Link
      key={to}
      to={to}
      aria-current={current ? "page" : undefined}
      className={`inline-flex min-h-[44px] items-center rounded-[var(--radius-pill)] border px-3.5 font-semibold no-underline ${
        current
          ? "border-[var(--route)] bg-[var(--soft)] text-[var(--route)]"
          : "border-[var(--line)] text-[var(--text)]"
      }`}
    >
      {label}
    </Link>
  );

  const showFilters =
    groups.isSuccess && (groups.data.length > 0 || groupId !== null);

  let content;
  if (kind === "invalidQuery") {
    content = (
      <FeedbackBanner
        tone="error"
        message={copy.savedInvalidFilter}
        action={
          <Link
            to={SAVED_PATH}
            // The notice leaves with the filter, so focus moves to the heading.
            onClick={() => heading.current?.focus()}
            className="font-semibold text-[var(--route)] underline underline-offset-4"
          >
            {copy.savedFilterAll}
          </Link>
        }
      />
    );
  } else if (items.length === 0 && !schedules.hasNextPage) {
    content =
      groupId !== null ? (
        <Panel>
          <p>{copy.savedEmptyGroup}</p>
        </Panel>
      ) : (
        <Panel className="space-y-3">
          <h3 className="text-xl font-bold">{copy.savedEmptyTitle}</h3>
          <p>{copy.savedEmptyBody}</p>
        </Panel>
      );
  } else {
    content = (
      <>
        <ul
          ref={list}
          aria-label={copy.tabSaved}
          className="grid grid-cols-1 gap-4 md:grid-cols-2"
        >
          {items.map((item) => {
            const { scope, dates } = describeTrip(item, locale);
            return (
              <li
                key={item.scheduleId}
                className="min-w-0 space-y-3 rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-5"
              >
                <h3 className="text-lg font-bold break-words">{scope}</h3>
                <p>{dates}</p>
                <p className="text-sm text-[var(--muted)]">
                  {copy.savedAtBy
                    .replace("{when}", formatDateTime(item.savedAt, locale))
                    .replace("{name}", item.creatorDisplayName)}
                </p>
                {item.budgetStatus && (
                  <StatusChip
                    tone={
                      item.budgetStatus.state === "overBudget"
                        ? "error"
                        : "success"
                    }
                    label={
                      item.budgetStatus.state === "overBudget"
                        ? copy.savedOverBudget
                        : copy.savedWithinLimits
                    }
                  />
                )}
                <div>
                  <Link
                    to={`/schedules/${encodeURIComponent(item.scheduleId)}`}
                    state={{
                      returnTo: `${location.pathname}${location.search}`,
                    }}
                    aria-label={`${copy.savedViewSchedule} · ${scope}, ${dates}`}
                    className={`${linkButton} border-[var(--action)] bg-[var(--action)] text-[var(--on-action)] hover:brightness-90`}
                  >
                    {copy.savedViewSchedule}
                  </Link>
                </div>
              </li>
            );
          })}
        </ul>
        {schedules.isFetchNextPageError && (
          <FeedbackBanner tone="error" message={copy.savedLoadError} />
        )}
        {schedules.hasNextPage && (
          <Button
            disabled={schedules.isFetchingNextPage}
            onClick={() => void showMore()}
          >
            {copy.showMore}
          </Button>
        )}
      </>
    );
  }

  // The heading and the filter row stay mounted while a filter loads, so a
  // focused link keeps focus; only the list region waits.
  return (
    <section aria-labelledby={headingId} className="space-y-4">
      <h2
        id={headingId}
        ref={heading}
        tabIndex={-1}
        className="text-xl font-bold"
      >
        {copy.tabSaved}
      </h2>
      <LiveAnnouncer announcement={announcement} testId="plans-announcer" />
      {showFilters && (
        <nav
          aria-label={copy.savedFilterLabel}
          className="flex flex-wrap gap-2"
        >
          {filterLink(SAVED_PATH, copy.savedFilterAll, groupId === null)}
          {groups.data?.map((group) =>
            filterLink(
              `${SAVED_PATH}&group=${encodeURIComponent(group.groupId)}`,
              group.name,
              groupId === group.groupId,
            ),
          )}
        </nav>
      )}
      <PlanAccessGate
        access="eligible"
        load={load}
        onRetry={() => void schedules.refetch()}
      >
        {content}
      </PlanAccessGate>
    </section>
  );
}
