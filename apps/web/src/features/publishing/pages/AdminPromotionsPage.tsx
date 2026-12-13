import { useState } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  listAdminPromotions,
  publishingQueryKeys,
  viewerKey,
} from "../api/publishingApi";
import type { PromotionState } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";
import { PromotionImageGallery } from "../ui/PromotionImageGallery";
import { PromotionStatusChip } from "../ui/PromotionStatusChip";
import { RichText } from "../ui/RichText";

type FilterState = PromotionState | "all";

const FILTER_STATES: readonly FilterState[] = [
  "pending_review",
  "published",
  "rejected",
  "withdrawn",
  "removed",
  "all",
];

function formatHcmTimestamp(iso: string, locale: "vi" | "en"): string {
  return new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-GB", {
    timeZone: "Asia/Ho_Chi_Minh",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(new Date(iso));
}

export interface AdminPromotionsPageProps {
  client: HttpClient;
  viewerId: string | null;
  isSignedIn: boolean;
  isAdmin: boolean;
}

export function AdminPromotionsPage({
  client,
  viewerId,
  isSignedIn,
  isAdmin,
}: AdminPromotionsPageProps) {
  const { locale } = useLocale();
  const m = publishingMessages[locale];
  const adminM = m.adminModeration;
  const [stateFilter, setStateFilter] = useState<FilterState>("pending_review");

  const viewer = viewerKey(viewerId);

  const query = useInfiniteQuery({
    queryKey: publishingQueryKeys.adminPromotions(viewer, stateFilter),
    queryFn: ({ pageParam, signal }) =>
      listAdminPromotions(client, {
        state: stateFilter,
        cursor: pageParam,
        signal,
      }),
    initialPageParam: null as string | null,
    getNextPageParam: (lastPage) => lastPage.nextCursor,
    enabled: isSignedIn && isAdmin,
  });

  if (!isSignedIn) {
    return (
      <section className="mx-auto max-w-[42rem] px-4 py-8">
        <div className="rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-6">
          <h1 className="text-xl font-bold text-[var(--text)]">
            {adminM.unauthenticated}
          </h1>
        </div>
      </section>
    );
  }

  if (!isAdmin) {
    return (
      <section className="mx-auto max-w-[42rem] px-4 py-8">
        <div className="rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-6">
          <h1 className="text-xl font-bold text-[var(--text)]">
            {adminM.accessDenied}
          </h1>
        </div>
      </section>
    );
  }

  const items = query.data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <section className="mx-auto max-w-[42rem] space-y-6 px-4 py-8">
      <header className="space-y-1">
        <h1 className="text-2xl font-bold text-[var(--text)] sm:text-3xl">
          {adminM.queueTitle}
        </h1>
        <p className="text-sm text-[var(--muted)]">{adminM.queueIntro}</p>
      </header>

      <div
        role="group"
        aria-label={adminM.filterLabel}
        className="flex flex-wrap gap-2"
      >
        {FILTER_STATES.map((state) => {
          const active = stateFilter === state;
          const label = m.promotions.filters[state];
          return (
            <button
              key={state}
              type="button"
              aria-pressed={active}
              onClick={() => setStateFilter(state)}
              className={`min-h-[44px] rounded-full border px-4 text-sm font-semibold transition-colors ${
                active
                  ? "border-[var(--route)] bg-[var(--route)] text-white"
                  : "border-[var(--line)] bg-[var(--surface)] text-[var(--text)] hover:bg-[var(--soft)]"
              }`}
            >
              {label}
            </button>
          );
        })}
      </div>

      {query.isLoading && (
        <p className="text-sm text-[var(--muted)]">{m.loading}</p>
      )}

      {query.isError && (
        <div
          role="alert"
          className="rounded-[var(--radius-card)] border border-[var(--danger)] bg-[var(--surface)] p-4"
        >
          <p className="text-sm text-[var(--danger)]">{adminM.genericError}</p>
          <button
            type="button"
            onClick={() => void query.refetch()}
            className="mt-3 min-h-[44px] rounded-[var(--radius-control)] border border-[var(--line)] px-4 text-sm font-semibold text-[var(--text)] hover:bg-[var(--soft)]"
          >
            {m.tryAgain}
          </button>
        </div>
      )}

      {!query.isLoading && !query.isError && items.length === 0 && (
        <div className="rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-6 text-center">
          <p className="text-sm text-[var(--muted)]">{adminM.emptyQueue}</p>
          <button
            type="button"
            onClick={() =>
              setStateFilter(
                stateFilter === "pending_review" ? "all" : "pending_review",
              )
            }
            className="mt-4 min-h-[44px] rounded-[var(--radius-control)] border border-[var(--line)] px-4 text-sm font-semibold text-[var(--text)] hover:bg-[var(--soft)]"
          >
            {adminM.clearFilter}
          </button>
        </div>
      )}

      <ul className="space-y-4">
        {items.map((item) => (
          <li
            key={item.postId}
            className="rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-5 shadow-sm"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-semibold text-[var(--text)]">
                  {item.author.displayName}
                </span>
                <span
                  className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                    item.author.status === "suspended"
                      ? "bg-[var(--danger-soft,rgba(220,38,38,0.12))] text-[var(--danger)]"
                      : "bg-[var(--soft)] text-[var(--text)]"
                  }`}
                >
                  {item.author.status === "suspended"
                    ? adminM.accountSuspended
                    : adminM.accountActive}
                </span>
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <PromotionStatusChip
                  state={item.state}
                  label={m.promotions.filters[item.state]}
                />
                <span className="text-xs font-medium text-[var(--muted)]">
                  {adminM.revisionLabel(item.revision)}
                </span>
              </div>
            </div>

            <p className="mt-1 text-xs text-[var(--muted)]">
              {adminM.submittedAtLabel}:{" "}
              {formatHcmTimestamp(item.submittedAt, locale)}
            </p>

            <div className="mt-3">
              <RichText content={item.content} cardHeadingLevel={2} />
            </div>

            {item.images.length > 0 && (
              <div className="mt-3">
                <PromotionImageGallery
                  images={item.images}
                  authorName={item.author.displayName}
                />
              </div>
            )}

            <div className="mt-4 flex justify-end">
              <Link
                to={`/admin/promotions/${item.postId}`}
                className="inline-flex min-h-[44px] items-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 text-sm font-semibold text-white no-underline hover:opacity-90"
              >
                {adminM.reviewLink}
              </Link>
            </div>
          </li>
        ))}
      </ul>

      {query.hasNextPage && (
        <div className="flex justify-center">
          <button
            type="button"
            disabled={query.isFetchingNextPage}
            onClick={() => void query.fetchNextPage()}
            className="min-h-[44px] rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-5 text-sm font-semibold text-[var(--text)] hover:bg-[var(--soft)] disabled:opacity-50"
          >
            {query.isFetchingNextPage ? adminM.loadingMore : adminM.loadMore}
          </button>
        </div>
      )}
    </section>
  );
}
