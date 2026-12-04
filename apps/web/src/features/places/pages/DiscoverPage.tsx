import { useEffect, useMemo, useRef } from "react";
import { useSearchParams } from "react-router";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, Spinner, StatusChip } from "@/shared/ui";
import { usePlaceSearch } from "../api/placesApi";
import { getPlaceMessages } from "../locales/messages";
import { parseDiscoveryQuery, toAddressParams } from "../model/discoveryQuery";
import type { PlaceSummary } from "../model/placeSchema";
import { formatMessage } from "../locales/messages";
import { KeywordSearch } from "../ui/KeywordSearch";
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
  const search = usePlaceSearch(httpClient, query, locale);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const pendingFocusIndex = useRef<number | null>(null);

  useEffect(() => {
    headingRef.current?.focus();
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

  const handleKeyword = (keyword: string) => {
    const next = toAddressParams({ ...query, q: keyword });
    if (next.toString() !== toAddressParams(query).toString()) {
      setSearchParams(next);
    }
  };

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
        key={query.q}
        initialValue={query.q}
        messages={messages}
        onSearch={handleKeyword}
      />

      <section aria-labelledby="results-heading" className="space-y-4">
        <div className="flex flex-wrap items-center gap-3">
          <h2 id="results-heading" tabIndex={-1} className="text-xl font-bold">
            {messages.results}
          </h2>
          {release ? (
            <StatusChip
              label={formatMessage(messages.releaseLabel, { release })}
            />
          ) : null}
        </div>

        <div aria-busy={search.isFetching}>
          {search.isPending ? (
            <div className="space-y-4">
              <p role="status">
                <Spinner label={messages.loading} />
              </p>
              <PlaceCardSkeletons />
            </div>
          ) : null}

          {items.length > 0 ? (
            <ul className={placeGridClasses}>
              {items.map((place) => (
                <PlaceCard key={place.id} place={place} />
              ))}
            </ul>
          ) : null}

          {items.length > 0 ? (
            <div className="mt-6 flex justify-center">
              {hasNextPage ? (
                <Button onClick={handleShowMore} aria-busy={isFetchingNextPage}>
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
  );
}
