import { useEffect, useId, useRef } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Spinner, StatusChip } from "@/shared/ui";
import { usePlace } from "../api/placesApi";
import { getPlaceMessages } from "../locales/messages";
import {
  placeDisplayName,
  placeTypeLabel,
  priceLevelMarks,
  priceLevelText,
} from "../model/placePresentation";
import { PlaceGallery } from "../ui/PlaceGallery";
import { HoursTable } from "../ui/HoursTable";
import { PricesSection } from "../ui/PricesSection";
import { SourcesSection } from "../ui/SourcesSection";

export interface PlaceDetailsPageProps {
  httpClient: HttpClient;
  placeId: string;
}

/** All checked facts of one place of the active release. */
export function PlaceDetailsPage({
  httpClient,
  placeId,
}: PlaceDetailsPageProps) {
  const { locale } = useLocale();
  const messages = getPlaceMessages(locale);
  const place = usePlace(httpClient, placeId);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const aboutId = useId();
  const locationId = useId();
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
  if (!details || !name) return null;

  const otherName = locale === "en" ? details.nameVi : details.nameEn;

  return (
    <article className="mx-auto w-full max-w-[94rem] flex-1 space-y-6 self-start">
      <header className="space-y-2">
        <h1
          ref={headingRef}
          tabIndex={-1}
          className="text-[length:var(--font-title)] leading-tight font-bold tracking-tight"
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
                  <span aria-hidden="true">
                    {priceLevelMarks(details.priceLevel)}
                  </span>
                  <span className="sr-only">
                    {priceLevelText(details.priceLevel, locale)}
                  </span>
                </>
              }
            />
          </li>
        </ul>
      </header>

      <div className="grid gap-8 min-[900px]:grid-cols-[minmax(0,1fr)_22rem] min-[900px]:items-start">
        <div className="min-w-0 space-y-8">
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
            <p lang="vi" className="max-w-[65ch]">
              {details.description}
            </p>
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
          <HoursTable
            weeklyHours={details.weeklyHours}
            note={details.openingHoursNote}
            messages={messages}
            locale={locale}
          />
          <section aria-labelledby={locationId} className="space-y-3">
            <h2 id={locationId} className="text-xl font-bold">
              {messages.location}
            </h2>
            <dl className="space-y-1">
              <dt className="font-semibold">{messages.address}</dt>
              <dd lang="vi">{details.address}</dd>
            </dl>
          </section>
        </aside>
      </div>
    </article>
  );
}
