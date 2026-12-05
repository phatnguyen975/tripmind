import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useRef, useState } from "react";
import { useLocation, useNavigate, useSearchParams } from "react-router";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, Spinner, StatusChip, useMediaQuery } from "@/shared/ui";
import {
  describePlacesFailure,
  placesQueryKeys,
  type PlacesFailureKind,
  usePlaceFilterOptions,
  usePlaceSearch,
} from "../api/placesApi";
import { getPlaceMessages, type PlaceMessages } from "../locales/messages";
import {
  activeFilterCount,
  parseDiscoveryQuery,
  toAddressParams,
  withoutFilters,
  type DiscoveryQuery,
} from "../model/discoveryQuery";
import {
  MAX_SNAPSHOT_PAGES,
  readFocusPlaceId,
  readReturnSnapshot,
  type DiscoverOrigin,
} from "../model/discoverOrigin";
import type { PlaceSummary } from "../model/placeSchema";
import { formatMessage } from "../locales/messages";
import { ActiveFilterChips } from "../ui/ActiveFilterChips";
import { FilterDialog } from "../ui/FilterDialog";
import { FilterForm } from "../ui/FilterForm";
import { KeywordSearch } from "../ui/KeywordSearch";
import { NoResults } from "../ui/NoResults";
import { StateNotice } from "../ui/StateNotice";
import { PlaceCard, PlaceCardSkeletons } from "../ui/PlaceCard";
import { placeCardId, placeGridClasses } from "../ui/placeGrid";

export interface DiscoverPageProps {
  httpClient: HttpClient;
}

/** Search the active release by keyword and page through the results. */
export function DiscoverPage({ httpClient }: DiscoverPageProps) {
  const { locale } = useLocale();
  const messages = getPlaceMessages(locale);
  const [searchParams, setSearchParams] = useSearchParams();
  const query = useMemo(
    () => parseDiscoveryQuery(searchParams),
    [searchParams],
  );
  const {
    state: locationState,
    pathname,
    search: addressSearch,
  } = useLocation();
  const navigate = useNavigate();
  // Pages restored by Back to results belong to the address they were loaded
  // for. They seed that query once; changing the query ends their use.
  const [restored, setRestored] = useState(() =>
    readReturnSnapshot(locationState, { search: addressSearch, lang: locale }),
  );
  const restoredPages =
    restored && restored.search === addressSearch && restored.lang === locale
      ? restored.pages
      : undefined;
  // Adjusted during render, so the old pages never seed a later visit.
  if (restored && !restoredPages) setRestored(null);
  const search = usePlaceSearch(httpClient, query, locale, restoredPages);
  const queryClient = useQueryClient();
  const optionsQuery = usePlaceFilterOptions(httpClient);
  const filterOptions = optionsQuery.data;
  const isDesktop = useMediaQuery("(min-width: 900px)");
  const resultsHeadingRef = useRef<HTMLHeadingElement>(null);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const pendingFocusIndex = useRef<number | null>(null);

  // Back to results from a place focuses that place's card if the restored
  // list still has it. Any other arrival starts at the page heading.
  useEffect(() => {
    const focusPlaceId = readFocusPlaceId(locationState);
    const card = focusPlaceId
      ? document.getElementById(placeCardId(focusPlaceId))
      : null;
    (card ?? headingRef.current)?.focus();
    // The history entry keeps no pages after use, so a reload loads normally.
    if (restored)
      navigate({ pathname, search: addressSearch }, { replace: true });
    // Only the arrival decides where focus starts.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    document.title = `${messages.pageTitle} · TripMind`;
  }, [messages.pageTitle]);

  const pages = search.data?.pages;
  const items = useMemo(() => {
    const seen = new Set<string>();
    const unique: PlaceSummary[] = [];
    for (const page of pages ?? []) {
      for (const item of page.items) {
        if (!seen.has(item.id)) {
          seen.add(item.id);
          unique.push(item);
        }
      }
    }
    return unique;
  }, [pages]);
  const release = pages?.at(-1)?.release.version;
  // What a card hands to the place it opens, so Back to results can restore
  // the pages that are loaded now.
  const origin = useMemo<DiscoverOrigin>(
    () => ({
      discoverSearch: addressSearch,
      discoverSnapshot: pages && {
        search: addressSearch,
        lang: locale,
        pages: pages.slice(0, MAX_SNAPSHOT_PAGES),
      },
    }),
    [addressSearch, locale, pages],
  );
  const hasNextPage = search.hasNextPage;
  const isFetchingNextPage = search.isFetchingNextPage;

  // After a page is appended, move focus to its first new card.
  useEffect(() => {
    const index = pendingFocusIndex.current;
    if (index === null || isFetchingNextPage) return;
    pendingFocusIndex.current = null;
    const first = items[index];
    if (first) document.getElementById(placeCardId(first.id))?.focus();
  }, [items, isFetchingNextPage]);

  const applyQuery = (next: DiscoveryQuery) => {
    if (
      toAddressParams(next).toString() !== toAddressParams(query).toString()
    ) {
      setSearchParams(toAddressParams(next));
    }
  };

  const handleKeyword = (keyword: string) =>
    applyQuery({ ...query, q: keyword });

  // Removing the control that had focus would drop it, so move it to the results.
  const applyAndFocusResults = (next: DiscoveryQuery) => {
    resultsHeadingRef.current?.focus();
    applyQuery(next);
  };

  // Start again: the cursors of the loaded pages belong to an earlier release.
  const handleStartAgain = () => {
    resultsHeadingRef.current?.focus();
    void queryClient.resetQueries({
      queryKey: placesQueryKeys.search(query, locale),
      exact: true,
    });
  };

  const failure =
    search.isError && !isFetchingNextPage
      ? describePlacesFailure(search.error)
      : null;
  const firstPageFailure = search.data ? null : failure;
  const continuationFailure = search.data ? failure : null;

  const announcement = (() => {
    if (failure) return failureTitle(failure, messages);
    if (!search.isSuccess || search.isFetching || !pages) return "";
    const lastPage = pages.at(-1);
    if (pages.length > 1 && lastPage) {
      return formatMessage(messages.loadedMore, { n: lastPage.items.length });
    }
    return items.length > 0
      ? formatMessage(messages.resultsUpdated, { n: items.length })
      : messages.emptyTitle;
  })();

  const optionsFallback = optionsQuery.isError ? (
    <StateNotice
      kind={
        describePlacesFailure(optionsQuery.error) === "unavailable"
          ? "unavailable"
          : "error"
      }
      messages={messages}
      onAction={() => void optionsQuery.refetch()}
    />
  ) : (
    <Spinner label={messages.loading} />
  );

  const hasKeywordOrFilters = query.q !== "" || activeFilterCount(query) > 0;

  const handleShowMore = () => {
    if (isFetchingNextPage) return;
    pendingFocusIndex.current = items.length;
    void search.fetchNextPage();
  };

  return (
    <div className="mx-auto w-full max-w-[94rem] flex-1 space-y-6 self-start">
      <div className="space-y-2">
        <h1
          ref={headingRef}
          tabIndex={-1}
          className="text-[length:var(--font-title)] leading-tight font-bold tracking-tight"
        >
          {messages.discoverTitle}
        </h1>
        <p className="max-w-[65ch] text-[var(--muted)]">
          {messages.discoverIntro}
        </p>
      </div>

      <KeywordSearch
        value={query.q}
        messages={messages}
        onSearch={handleKeyword}
      />

      <div className="grid gap-6 min-[900px]:grid-cols-[17rem_minmax(0,1fr)] min-[900px]:items-start">
        {isDesktop ? (
          <aside
            aria-labelledby="filters-heading"
            className="tm-filter-column space-y-3 rounded-[var(--radius-surface)] border border-[var(--line)]/60 bg-[var(--surface)] p-4"
          >
            <h2 id="filters-heading" className="text-lg font-bold">
              {messages.filters}
            </h2>
            {filterOptions ? (
              <FilterForm
                idPrefix="filter"
                values={query}
                options={filterOptions}
                messages={messages}
                locale={locale}
                commitTimeOn="blur"
                onChange={applyQuery}
              />
            ) : (
              optionsFallback
            )}
          </aside>
        ) : null}

        <section
          aria-labelledby="results-heading"
          className="min-w-0 space-y-4"
        >
          <div className="flex flex-wrap items-center gap-3">
            <h2
              id="results-heading"
              ref={resultsHeadingRef}
              tabIndex={-1}
              className="text-xl font-bold"
            >
              {messages.results}
            </h2>
            {release ? (
              <StatusChip
                label={formatMessage(messages.releaseLabel, { release })}
              />
            ) : null}
            {isDesktop ? null : (
              <div className="ms-auto">
                <FilterDialog
                  query={query}
                  options={filterOptions}
                  fallback={optionsFallback}
                  messages={messages}
                  locale={locale}
                  onApply={applyQuery}
                />
              </div>
            )}
          </div>

          <ActiveFilterChips
            query={query}
            options={filterOptions}
            messages={messages}
            locale={locale}
            onChange={applyAndFocusResults}
            onClear={() => applyAndFocusResults(withoutFilters(query))}
          />

          <div aria-busy={search.isFetching}>
            {search.isPending ? (
              <div className="space-y-4">
                <p role="status">
                  <Spinner label={messages.loading} />
                </p>
                <PlaceCardSkeletons />
              </div>
            ) : null}

            {firstPageFailure ? (
              <StateNotice
                kind={firstPageFailure === "stale" ? "error" : firstPageFailure}
                messages={messages}
                onAction={() => void search.refetch()}
              />
            ) : null}

            {search.isSuccess && items.length === 0 ? (
              <NoResults
                messages={messages}
                canClear={hasKeywordOrFilters}
                onClear={() =>
                  applyAndFocusResults({ ...withoutFilters(query), q: "" })
                }
              />
            ) : null}

            {items.length > 0 ? (
              <ul className={placeGridClasses}>
                {items.map((place) => (
                  <PlaceCard key={place.id} place={place} origin={origin} />
                ))}
              </ul>
            ) : null}

            {items.length > 0 ? (
              <div className="mt-6 flex justify-center">
                {continuationFailure ? (
                  <StateNotice
                    kind={continuationFailure}
                    messages={messages}
                    focusOnMount
                    onAction={
                      continuationFailure === "stale"
                        ? handleStartAgain
                        : handleShowMore
                    }
                  />
                ) : hasNextPage ? (
                  <Button
                    onClick={handleShowMore}
                    aria-busy={isFetchingNextPage}
                  >
                    {isFetchingNextPage ? <Spinner /> : null}
                    <span>{messages.loadMore}</span>
                  </Button>
                ) : (
                  <p className="text-[var(--muted)]">{messages.noMore}</p>
                )}
              </div>
            ) : null}
          </div>
        </section>
      </div>
      <div
        data-testid="place-announcer"
        role="status"
        aria-live="polite"
        aria-atomic="true"
        className="sr-only"
      >
        {announcement}
      </div>
    </div>
  );
}

function failureTitle(kind: PlacesFailureKind, messages: PlaceMessages) {
  if (kind === "stale") return messages.staleTitle;
  if (kind === "unavailable") return messages.unavailableTitle;
  return messages.errorTitle;
}
