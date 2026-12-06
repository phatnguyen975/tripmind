import { useEffect, useId, useRef } from "react";
import { useLocation } from "react-router";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Spinner, StatusChip, useMediaQuery } from "@/shared/ui";
import { describeDetailsFailure, usePlace } from "../api/placesApi";
import { formatMessage, getPlaceMessages } from "../locales/messages";
import {
  readDiscoverSearch,
  readOriginSnapshot,
  type DiscoverReturn,
} from "../model/discoverOrigin";
import {
  placeDisplayName,
  placeTypeLabel,
  priceLevelRange,
  priceLevelText,
} from "../model/placePresentation";
import { BackToResults } from "../ui/BackToResults";
import { PlaceStateScreen } from "../ui/PlaceStateScreen";
import { PlaceLocation } from "../ui/PlaceLocation";
import { PlaceGallery } from "../ui/PlaceGallery";
import { HoursTable } from "../ui/HoursTable";
import { PriceLevelDots } from "../ui/PriceLevelDots";
import { PricesSection } from "../ui/PricesSection";
import { SourcesSection } from "../ui/SourcesSection";
import { PlaceActivityCard } from "../ui/PlaceActivityCard";

export interface PlaceDetailsPageProps {
  httpClient: HttpClient;
  placeId: string;
  /** Tile URL template for the map, with `{z}`, `{x}` and `{y}`. */
  mapTileUrl: string;
  sessionStatus?: "restoring" | "loading" | "authenticated" | "unauthenticated";
  sessionUser?: { id: string; role: string } | null;
}

/** All checked facts of one place of the active release. */
export function PlaceDetailsPage({
  httpClient,
  placeId,
  mapTileUrl,
  sessionStatus,
  sessionUser,
}: PlaceDetailsPageProps) {
  const { locale } = useLocale();
  const messages = getPlaceMessages(locale);
  const place = usePlace(httpClient, placeId);
  const { state: locationState } = useLocation();
  const backTo = {
    pathname: "/places",
    search: readDiscoverSearch(locationState),
  };
  const backState: DiscoverReturn = {
    focusPlaceId: placeId,
    restore: readOriginSnapshot(locationState) ?? undefined,
  };
  const headingRef = useRef<HTMLHeadingElement>(null);
  const aboutId = useId();
  const isWide = useMediaQuery("(min-width: 900px)");
  const details = place.data;
  const name = details ? placeDisplayName(details, locale) : null;

  useEffect(() => {
    if (name) document.title = `${name} · TripMind`;
    else if (place.isPending)
      document.title = `${messages.detailsLoading} · TripMind`;
  }, [name, place.isPending, messages.detailsLoading]);

  // Arriving on a place, or opening another one, starts at its heading.
  const loadedId = details?.id;
  useEffect(() => {
    if (loadedId) headingRef.current?.focus();
  }, [loadedId]);

  if (place.isPending) {
    return (
      <div className="mx-auto w-full max-w-[94rem] flex-1 self-start">
        <p role="status">
          <Spinner label={messages.detailsLoading} />
        </p>
      </div>
    );
  }
  if (!details || !name) {
    return (
      <PlaceStateScreen
        kind={describeDetailsFailure(place.error)}
        messages={messages}
        backTo={backTo}
        backState={backState}
        retrying={place.isFetching}
        onRetry={() => void place.refetch()}
      />
    );
  }

  const otherName = locale === "en" ? details.nameVi : details.nameEn;

  return (
    <article className="mx-auto w-full max-w-[94rem] flex-1 space-y-6 self-start">
      <BackToResults to={backTo} state={backState} messages={messages} />
      <header className="space-y-2">
        <h1
          ref={headingRef}
          tabIndex={-1}
          className="text-[length:var(--font-title)] leading-tight font-bold tracking-tight break-words"
        >
          {name}
        </h1>
        {otherName && otherName !== name ? (
          <p
            lang={locale === "en" ? "vi" : "en"}
            className="text-[var(--muted)]"
          >
            {otherName}
          </p>
        ) : null}
        <ul className="flex flex-wrap gap-2">
          <li>
            <StatusChip label={placeTypeLabel(details.type, locale)} />
          </li>
          <li>
            <StatusChip label={details.district} />
          </li>
          <li>
            <StatusChip
              label={
                <>
                  <span
                    aria-hidden="true"
                    className="inline-flex items-center gap-2"
                  >
                    <PriceLevelDots level={details.priceLevel} />
                    {formatMessage(messages.priceLevelShort, {
                      n: details.priceLevel,
                    })}{" "}
                    · {priceLevelRange(details.priceLevel, locale)}
                  </span>
                  <span className="sr-only">
                    {priceLevelText(details.priceLevel, locale)},{" "}
                    {priceLevelRange(details.priceLevel, locale)}
                  </span>
                </>
              }
            />
          </li>
        </ul>
      </header>

      <div className="grid gap-8 min-[900px]:grid-cols-[minmax(0,1fr)_26rem] min-[900px]:items-start xl:grid-cols-[minmax(0,1fr)_28rem]">
        <div className="min-w-0 space-y-8">
          {!isWide ? (
            <PlaceActivityCard
              httpClient={httpClient}
              placeId={details.id}
              placeName={name}
              locale={locale}
              messages={messages}
              sessionStatus={sessionStatus}
              sessionUser={sessionUser}
            />
          ) : null}
          <PlaceGallery
            key={details.id}
            images={details.images}
            placeName={name}
            messages={messages}
          />
          <section aria-labelledby={aboutId} className="space-y-3">
            <h2 id={aboutId} className="text-xl font-bold">
              {messages.about}
            </h2>
            <p lang="vi">{details.description}</p>
          </section>
          <PricesSection
            listedVisitPriceVnd={details.listedVisitPriceVnd}
            options={details.pricedOptions}
            messages={messages}
            locale={locale}
          />
          <SourcesSection
            sources={details.sources}
            checkedOn={details.checkedOn}
            release={details.release.version}
            messages={messages}
            locale={locale}
          />
        </div>
        <aside className="min-w-0 space-y-8">
          {isWide ? (
            <PlaceActivityCard
              httpClient={httpClient}
              placeId={details.id}
              placeName={name}
              locale={locale}
              messages={messages}
              sessionStatus={sessionStatus}
              sessionUser={sessionUser}
            />
          ) : null}
          <HoursTable
            weeklyHours={details.weeklyHours}
            note={details.openingHoursNote}
            messages={messages}
            locale={locale}
          />
          <PlaceLocation
            location={details.location}
            address={details.address}
            placeName={name}
            tileUrl={mapTileUrl}
            messages={messages}
          />
        </aside>
      </div>
    </article>
  );
}

// Lets the entry load the page without naming its export.
export default PlaceDetailsPage;
