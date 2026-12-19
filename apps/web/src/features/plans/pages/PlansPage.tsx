import {
  useInfiniteQuery,
  useQueryClient,
  type InfiniteData,
} from "@tanstack/react-query";
import { useRef, type ReactNode } from "react";
import { Link, useSearchParams } from "react-router";
import { useLocale } from "@/shared/i18n";
import {
  cancelPlanningSession,
  listPlanningSessions,
  plansQueryKeys,
  type PlanningSessionPage,
  type PlanningSessionSummary,
} from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import {
  planAccess,
  usePlanRequestOutcome,
  useSessionProblemHandler,
  type PlanAccessProps,
} from "../model/planAccess";
import { DraftsTab } from "../ui/DraftsTab";
import { PlanAccessGate } from "../ui/PlanAccessGate";
import { SavedTab } from "../ui/SavedTab";
import { usePageHeading } from "../ui/usePageHeading";

export type PlansPageProps = PlanAccessProps & {
  /** Whether drafts name their planning mode. */
  agentMode: boolean;
  /** Links to what other features offer beside planning. */
  relatedLinks?: ReactNode;
};

type Tab = "drafts" | "saved";

/** Drafts of every loaded page, each once, in server order. */
function uniqueDrafts(pages: PlanningSessionPage[] | undefined) {
  const seen = new Set<string>();
  const drafts: PlanningSessionSummary[] = [];
  for (const item of pages?.flatMap((page) => page.items) ?? []) {
    if (seen.has(item.sessionId)) continue;
    seen.add(item.sessionId);
    drafts.push(item);
  }
  return drafts;
}

export function PlansPage(props: PlansPageProps) {
  const { client, account, isCurrent } = props;
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const heading = usePageHeading(copy.plansTitle);
  const newPlanLink = useRef<HTMLAnchorElement>(null);
  const [params] = useSearchParams();
  const onSessionProblem = useSessionProblemHandler(props);
  const queryClient = useQueryClient();
  const tab: Tab = params.get("tab") === "saved" ? "saved" : "drafts";
  const access = planAccess(props);
  const accountId = account?.id ?? "";
  const queryKey = plansQueryKeys.sessions(accountId);
  const drafts = useInfiniteQuery({
    queryKey,
    initialPageParam: null as string | null,
    queryFn: ({ signal, pageParam }) =>
      listPlanningSessions(client, signal, pageParam),
    getNextPageParam: (page) => page.nextCursor,
    enabled: access === "eligible" && tab === "drafts",
    retry: false,
    gcTime: 0,
  });
  const outcome = usePlanRequestOutcome(drafts.error, props);
  const load =
    outcome === "accessDenied"
      ? "denied"
      : tab === "saved" || drafts.data
        ? "ready"
        : drafts.isError
          ? "error"
          : "pending";
  const items = uniqueDrafts(drafts.data?.pages);

  const showMore = async () => {
    const before = items.length;
    const result = await drafts.fetchNextPage();
    if (result.isError || !isCurrent()) return null;
    return uniqueDrafts(result.data?.pages).length - before;
  };

  const removeDraft = (sessionId: string) =>
    queryClient.setQueryData<InfiniteData<PlanningSessionPage>>(
      queryKey,
      (data) =>
        data && {
          ...data,
          pages: data.pages.map((page) => ({
            ...page,
            items: page.items.filter((item) => item.sessionId !== sessionId),
          })),
        },
    );

  const tabLink = (target: Tab, label: string) => (
    <Link
      to={`/plans?tab=${target}`}
      aria-current={tab === target ? "page" : undefined}
      className={`inline-flex min-h-[44px] items-center px-3 font-semibold no-underline ${
        tab === target
          ? "text-[var(--route)] underline decoration-2 underline-offset-8"
          : "text-[var(--text)]"
      }`}
    >
      {label}
    </Link>
  );

  return (
    <section className="mx-auto w-full max-w-6xl space-y-6">
      <h1 ref={heading} tabIndex={-1} className="text-3xl font-bold">
        {copy.plansTitle}
      </h1>
      {access === "eligible" && load !== "denied" && (
        <>
          <p>{copy.plansIntro}</p>
          <div className="flex flex-wrap items-center gap-4">
            <Link
              ref={newPlanLink}
              to="/plans/new"
              className="inline-flex min-h-[44px] items-center rounded-[var(--radius-control)] border border-[var(--action)] bg-[var(--action)] px-3.5 py-2 font-semibold text-[var(--on-action)] no-underline hover:brightness-90"
            >
              {copy.newPlan}
            </Link>
            {props.relatedLinks}
          </div>
          <nav
            aria-label={copy.tabsLabel}
            className="flex flex-wrap gap-2 border-b border-[var(--line)]"
          >
            {tabLink("drafts", copy.tabDrafts)}
            {tabLink("saved", copy.tabSaved)}
          </nav>
        </>
      )}
      <PlanAccessGate
        access={access}
        load={load}
        onRetry={() => void drafts.refetch()}
      >
        {tab === "drafts" ? (
          <DraftsTab
            drafts={items}
            showMode={props.agentMode}
            hasMore={drafts.hasNextPage}
            loadingMore={drafts.isFetchingNextPage}
            onShowMore={showMore}
            onCancel={(sessionId) => cancelPlanningSession(client, sessionId)}
            onRemoved={removeDraft}
            onSessionProblem={onSessionProblem}
            newPlanLink={newPlanLink}
          />
        ) : (
          <SavedTab {...props} />
        )}
      </PlanAccessGate>
    </section>
  );
}
