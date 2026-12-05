import { lazy, Suspense, useId } from "react";
import { useLocale } from "@/shared/i18n";
import { Spinner } from "@/shared/ui";
import { formatMessage, type PlaceMessages } from "../locales/messages";
import { isApproximateLocation } from "../model/placeDetailsPresentation";
import type { PlaceLocation as Location } from "../model/placeSchema";
import { MapLoadBoundary } from "./MapLoadBoundary";

// Leaflet, its stylesheet and its marker icons load with the map, so they are
// requested only when a place is opened.
const PlaceMap = lazy(() =>
  import("./PlaceMap").then((module) => ({ default: module.PlaceMap })),
);

export interface PlaceLocationProps {
  location: Location;
  address: string;
  placeName: string;
  tileUrl: string;
  messages: PlaceMessages;
}

const OSM_COPYRIGHT_URL = "https://www.openstreetmap.org/copyright";
const OSM_ATTRIBUTION_LINK = `<a href="${OSM_COPYRIGHT_URL}">OpenStreetMap</a>`;

/** Map with its text equivalent: address, coordinates and a link to OpenStreetMap. */
export function PlaceLocation({
  location,
  address,
  placeName,
  tileUrl,
  messages,
}: PlaceLocationProps) {
  const { locale } = useLocale();
  const headingId = useId();
  const { latitude, longitude } = location;
  const approximate = isApproximateLocation(location);
  const osmUrl = `https://www.openstreetmap.org/?mlat=${latitude}&mlon=${longitude}#map=17/${latitude}/${longitude}`;

  return (
    <section aria-labelledby={headingId} className="space-y-3">
      <h2 id={headingId} className="text-xl font-bold">
        {messages.location}
      </h2>
      <MapLoadBoundary
        fallback={
          <p className="rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--soft)] p-3 text-sm">
            {messages.mapUnavailable}
          </p>
        }
      >
        <Suspense
          fallback={
            <div
              role="status"
              className="flex h-64 w-full items-center justify-center rounded-[var(--radius-surface)] border border-[var(--line)]/40 bg-[var(--soft)]"
            >
              <Spinner label={messages.mapLoading} />
            </div>
          }
        >
          <PlaceMap
            key={`${locale}:${latitude}:${longitude}:${tileUrl}`}
            latitude={latitude}
            longitude={longitude}
            approximate={approximate}
            tileUrl={tileUrl}
            attribution={formatMessage(messages.mapAttribution, {
              osm: OSM_ATTRIBUTION_LINK,
            })}
            label={formatMessage(messages.mapLabel, { name: placeName })}
            controls={{
              zoomIn: messages.mapZoomIn,
              zoomOut: messages.mapZoomOut,
              libraryTitle: messages.mapLibraryTitle,
            }}
          />
        </Suspense>
      </MapLoadBoundary>
      <dl className="space-y-2">
        <div>
          <dt className="font-semibold">{messages.address}</dt>
          <dd lang="vi">{address}</dd>
        </div>
        <div>
          <dt className="font-semibold">{messages.coordinates}</dt>
          <dd>{`${latitude}, ${longitude}`}</dd>
        </div>
      </dl>
      {approximate ? (
        <p className="text-sm text-[var(--muted)]">
          {messages.approximateLocation}
        </p>
      ) : null}
      <a
        href={osmUrl}
        rel="noopener noreferrer"
        className="inline-flex min-h-[44px] min-w-[44px] items-center"
      >
        {messages.openInOsm} <span className="sr-only">– {placeName}</span>
      </a>
    </section>
  );
}
