import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState, type ReactNode } from "react";
import { Link } from "react-router";
import type { HttpClient } from "@/shared/api";
import { formatDateTime, useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import {
  listMyPromotions,
  publishingQueryKeys,
  viewerKey,
} from "../api/publishingApi";
import type { PromotionState } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";
import { PromotionCreateComposer } from "../ui/PromotionCreateComposer";
import { PromotionImageGallery } from "../ui/PromotionImageGallery";
import { PromotionStatusChip } from "../ui/PromotionStatusChip";
import { RichText } from "../ui/RichText";

export interface PromotionsPageProps {
  client: HttpClient;
  status: "restoring" | "authenticated" | "unauthenticated";
  account: { id: string; displayName: string; role: string } | null;
}

function NoticePanel({
  title,
  body,
  action,
}: {
  title: string;
  body: string;
  action?: ReactNode;
}) {
  return (
    <section className="flex flex-col gap-3 rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-6">
      <h2 className="text-lg font-semibold text-[var(--text)]">{title}</h2>
      <p className="text-sm text-[var(--muted)]">{body}</p>
      {action && <div className="pt-1">{action}</div>}
    </section>
  );
}

type FilterState = PromotionState | "all";

const FILTER_OPTIONS: readonly FilterState[] = [
  "all",
  "pending_review",
  "published",
  "rejected",
  "withdrawn",
  "removed",
];

export function PromotionsPage({
  client,
  status,
  account,
}: PromotionsPageProps) {
  const { locale } = useLocale();
  const m = publishingMessages[locale].promotions;
  const [filter, setFilter] = useState<FilterState>("all");
  const [composerOpen, setComposerOpen] = useState(false);
  const queryClient = useQueryClient();

  useEffect(() => {
    document.title = `${m.pageTitle} · TripMind`;
  }, [m.pageTitle]);

  const isBusiness = status === "authenticated" && account?.role === "business";
  const viewer = viewerKey(account?.id);

  const query = useInfiniteQuery({
    queryKey: publishingQueryKeys.promotions(viewer, filter),
    queryFn: ({ pageParam, signal }) =>
      listMyPromotions(client, {
        state: filter,
        cursor: pageParam,
        signal,
      }),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
    enabled: isBusiness,
  });

  if (status === "unauthenticated") {
    return (
      <main
        id="main"
        className="mx-auto w-full max-w-[42rem] px-[var(--gutter)] py-6"
      >
        <NoticePanel
          title={m.accessDeniedTitle}
          body={m.signInPromptBody}
          action={
            <Link
              to="/signin"
              className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 text-sm font-semibold text-white no-underline"
            >
              {publishingMessages[locale].signIn}
            </Link>
          }
        />
      </main>
    );
  }

  if (status === "authenticated" && account?.role !== "business") {
    return (
      <main
        id="main"
        className="mx-auto w-full max-w-[42rem] px-[var(--gutter)] py-6"
      >
        <NoticePanel title={m.accessDeniedTitle} body={m.accessDeniedBody} />
      </main>
    );
  }

  const items = query.data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <main
      id="main"
      className="mx-auto flex w-full max-w-[42rem] flex-col gap-5 px-[var(--gutter)] py-6"
    >
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h1 className="text-2xl font-bold tracking-tight text-[var(--text)]">
            {m.pageTitle}
          </h1>
          <p className="text-sm text-[var(--muted)]">{m.pageSubtitle}</p>
        </div>
        {!composerOpen && (
          <Button type="button" onClick={() => setComposerOpen(true)}>
            {m.createPromotion}
          </Button>
        )}
      </header>

      {composerOpen && (
        <PromotionCreateComposer
          client={client}
          onCancel={() => setComposerOpen(false)}
          onCreated={() => {
            setComposerOpen(false);
            void queryClient.invalidateQueries({
              queryKey: ["publishing", viewer, "promotions"],
            });
          }}
        />
      )}

      <div
        role="group"
        aria-label={m.filterLabel}
        className="flex flex-wrap gap-2"
      >
        {FILTER_OPTIONS.map((option) => {
          const active = filter === option;
          return (
            <button
              key={option}
              type="button"
              aria-pressed={active}
              onClick={() => setFilter(option)}
              className={`inline-flex min-h-[44px] items-center rounded-full px-3.5 text-sm font-semibold transition-colors ${
                active
                  ? "bg-[var(--route)] text-white"
                  : "border border-[var(--line)] bg-[var(--surface)] text-[var(--text)] hover:bg-[var(--soft)]"
              }`}
            >
              {m.filters[option]}
            </button>
          );
        })}
      </div>

      {query.isError ? (
        <NoticePanel
          title={m.loadError}
          body={
            query.error instanceof Error ? query.error.message : m.loadError
          }
          action={
            <Button type="button" onClick={() => void query.refetch()}>
              {m.retry}
            </Button>
          }
        />
      ) : query.isPending ? (
        <div
          aria-busy="true"
          className="rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-6 text-sm text-[var(--muted)]"
        >
          {m.loadingMore}
        </div>
      ) : items.length === 0 ? (
        filter !== "all" ? (
          <NoticePanel
            title={m.emptyFilteredTitle}
            body={m.emptyFilteredBody}
            action={
              <Button type="button" onClick={() => setFilter("all")}>
                {m.clearFilter}
              </Button>
            }
          />
        ) : (
          <NoticePanel title={m.emptyTitle} body={m.emptyBody} />
        )
      ) : (
        <ul className="flex flex-col gap-4" aria-label={m.pageTitle}>
          {items.map((item) => (
            <li key={item.postId}>
              <article className="flex flex-col gap-3 rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <PromotionStatusChip
                      state={item.state}
                      label={m.states[item.state]}
                    />
                    <span className="text-xs font-medium text-[var(--muted)]">
                      {m.revisionLabel.replace(
                        "{revision}",
                        String(item.revision),
                      )}
                    </span>
                  </div>
                  <time
                    dateTime={item.submittedAt}
                    className="text-xs text-[var(--muted)]"
                  >
                    {m.submittedAt.replace(
                      "{time}",
                      formatDateTime(item.submittedAt, locale),
                    )}
                  </time>
                </div>

                <RichText content={item.content} cardHeadingLevel={2} />

                {item.images.length > 0 && (
                  <PromotionImageGallery
                    images={item.images}
                    authorName={account?.displayName ?? ""}
                  />
                )}

                {item.latestDecision && (
                  <div className="rounded-[var(--radius-control)] border border-[var(--line)]/70 bg-[var(--soft)] p-3 text-sm">
                    <p className="font-semibold text-[var(--text)]">
                      {m.latestDecisionLabel.replace(
                        "{decision}",
                        m.decisions[item.latestDecision.decision],
                      )}
                    </p>
                    {item.latestDecision.reason && (
                      <p className="mt-1 text-[var(--text)]">
                        {item.latestDecision.reason}
                      </p>
                    )}
                  </div>
                )}

                <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                  {item.publishedAt ? (
                    <span className="text-xs text-[var(--muted)]">
                      {m.publishedAt.replace(
                        "{time}",
                        formatDateTime(item.publishedAt, locale),
                      )}
                    </span>
                  ) : (
                    <span />
                  )}
                  <Link
                    to={`/promotions/${item.postId}`}
                    className="inline-flex min-h-[44px] items-center rounded-[var(--radius-control)] px-3 text-sm font-semibold text-[var(--route)] no-underline hover:bg-[var(--soft)]"
                  >
                    {m.viewDetails}
                  </Link>
                </div>
              </article>
            </li>
          ))}
        </ul>
      )}

      {query.hasNextPage && (
        <div className="flex justify-center">
          <Button
            type="button"
            variant="secondary"
            disabled={query.isFetchingNextPage}
            onClick={() => void query.fetchNextPage()}
          >
            {query.isFetchingNextPage ? m.loadingMore : m.loadMore}
          </Button>
        </div>
      )}
    </main>
  );
}
