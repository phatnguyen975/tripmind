import { Suspense, lazy, useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { useVisitedPlaces } from "../api/placeActivityApi";
import { formatMessage, getPlaceMessages } from "../locales/messages";
import { formatHcmDate } from "../model/placeActivityPresentation";
import { placeDisplayName } from "../model/placePresentation";

const VisitedMap = lazy(() =>
  import("./VisitedMap").then((m) => ({ default: m.VisitedMap })),
);

export interface VisitedTabProps {
  httpClient: HttpClient;
  accountKey: string;
  mapTileUrl: string;
  onUnauthenticated: () => void;
}

export function VisitedTab({
  httpClient,
  accountKey,
  mapTileUrl,
  onUnauthenticated,
}: VisitedTabProps) {
  const { locale } = useLocale();
  const messages = getPlaceMessages(locale);
  const [selectedIndex, setSelectedIndex] = useState(0);
  const retryButtonRef = useRef<HTMLButtonElement>(null);
  const entryRefs = useRef<Array<HTMLLIElement | null>>([]);

  const query = useVisitedPlaces(httpClient, {
    enabled: accountKey.length > 0,
    accountKey,
  });

  useEffect(() => {
    if (query.error?.kind === "unauthenticated") {
      onUnauthenticated();
    }
  }, [onUnauthenticated, query.error]);

  useEffect(() => {
    if (query.isError && query.error.kind !== "unauthenticated") {
      retryButtonRef.current?.focus();
    }
  }, [query.isError, query.error]);

  const handleSelect = (index: number) => {
    setSelectedIndex(index);
    entryRefs.current[index]?.scrollIntoView({ block: "nearest" });
  };

  if (query.isPending) {
    return (
      <p role="status" className="text-sm text-[var(--muted)]">
        {messages.loading}
      </p>
    );
  }

  if (query.isError) {
    return (
      <div
        role="alert"
        className="rounded-[var(--radius-surface)] border border-[var(--line)]/50 bg-[var(--surface)] p-4"
      >
        <p className="text-sm font-medium text-[var(--text)]">
          {messages.myPlacesLoadError}
        </p>
        <button
          ref={retryButtonRef}
          type="button"
          onClick={() => void query.refetch()}
          className="mt-3 inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 py-2 text-sm font-semibold text-white hover:opacity-90"
        >
          {messages.activityRetry}
        </button>
      </div>
    );
  }

  const items = query.data ?? [];

  if (items.length === 0) {
    return (
      <section className="rounded-[var(--radius-surface)] border border-[var(--line)]/50 bg-[var(--surface)] p-6">
        <h2 className="text-xl font-bold text-[var(--text)]">
          {messages.myPlacesEmptyVisitedTitle}
        </h2>
        <p className="mt-2 text-sm text-[var(--muted)]">
          {messages.myPlacesEmptyVisitedBody}
        </p>
        <div className="mt-5">
          <Link
            to="/places"
            className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] bg-[var(--route)] px-4 py-2 text-sm font-semibold text-white no-underline hover:opacity-90"
          >
            {messages.myPlacesDiscoverCta}
          </Link>
        </div>
      </section>
    );
  }

  const attribution = formatMessage(messages.mapAttribution, {
    osm: '<a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>',
  });
  const allUnavailable = items.every((item) => !item.available);

  return (
    <div>
      {allUnavailable ? (
        <p
          role="status"
          className="mb-4 rounded-[var(--radius-surface)] border border-[var(--line)]/50 bg-[var(--surface)] p-3 text-sm text-[var(--text)]"
        >
          {messages.myPlacesNoActiveReleaseNotice}
        </p>
      ) : null}
      <div className="grid grid-cols-1 gap-6 min-[900px]:grid-cols-5">
        <div className="min-[900px]:col-span-3 min-[900px]:self-start min-[900px]:sticky min-[900px]:top-4 max-[900px]:order-1 [@media(max-height:600px)]:static">
          <Suspense
            fallback={
              <p role="status" className="text-sm text-[var(--muted)]">
                {messages.mapLoading}
              </p>
            }
          >
            <VisitedMap
              items={items}
              selectedIndex={selectedIndex}
              onSelect={handleSelect}
              getPlaceName={(item) => placeDisplayName(item, locale)}
              tileUrl={mapTileUrl}
              attribution={attribution}
              label={messages.myPlacesVisitedMapCaption}
              controls={{
                zoomIn: messages.mapZoomIn,
                zoomOut: messages.mapZoomOut,
                libraryTitle: messages.mapLibraryTitle,
              }}
            />
          </Suspense>
        </div>

        <ol
          aria-label={messages.myPlacesTabVisited}
          className="flex flex-col gap-3 min-[900px]:col-span-2"
        >
          {items.map((item, index) => {
            const name = placeDisplayName(item, locale);
            const isSelected = index === selectedIndex;
            const visitLine =
              item.visitCount === 1
                ? formatMessage(messages.activityVisitsOne, {
                    date: formatHcmDate(item.lastCheckedInAt, locale),
                  })
                : formatMessage(messages.activityVisitsMany, {
                    n: item.visitCount,
                    date: formatHcmDate(item.lastCheckedInAt, locale),
                  });

            return (
              <li
                key={item.id}
                ref={(el) => {
                  entryRefs.current[index] = el;
                }}
                className={`flex items-start gap-3 rounded-[var(--radius-surface)] border p-4 ${
                  isSelected
                    ? "border-[var(--route)] bg-[var(--soft)]"
                    : "border-[var(--line)]/50 bg-[var(--surface)]"
                }`}
              >
                <button
                  type="button"
                  aria-pressed={isSelected}
                  aria-label={`${index + 1}. ${formatMessage(messages.myPlacesShowOnMap, { place: name })}`}
                  onClick={() => handleSelect(index)}
                  className={`inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-full border text-sm font-bold ${
                    isSelected
                      ? "border-[var(--route)] bg-[var(--route)] text-white"
                      : "border-[var(--line)] bg-[var(--surface)] text-[var(--text)] hover:bg-[var(--soft)]"
                  }`}
                >
                  {index + 1}
                </button>

                <div className="min-w-0 flex-1">
                  {item.available ? (
                    <Link
                      to={`/places/${item.id}`}
                      className="text-base font-bold text-[var(--text)] no-underline hover:underline"
                    >
                      {name}
                    </Link>
                  ) : (
                    <span className="text-base font-bold text-[var(--text)]">
                      {name}
                    </span>
                  )}

                  <p className="mt-1 text-sm text-[var(--muted)]">
                    {visitLine}
                  </p>

                  <p className="mt-1 text-sm text-[var(--text)]">
                    {item.myRating
                      ? formatMessage(messages.myPlacesStarsOf, {
                          n: item.myRating.stars,
                        })
                      : messages.activityNotRated}
                  </p>

                  {item.location.precision === "street" ? (
                    <p className="mt-1 text-xs text-[var(--muted)]">
                      {messages.approximateLocation}
                    </p>
                  ) : null}

                  {!item.available ? (
                    <span className="mt-2 inline-flex w-fit items-center rounded-full bg-[var(--soft)] px-2.5 py-0.5 text-xs font-semibold text-[var(--muted)]">
                      {messages.myPlacesNoLongerAvailable}
                    </span>
                  ) : null}
                </div>
              </li>
            );
          })}
        </ol>
      </div>
    </div>
  );
}
