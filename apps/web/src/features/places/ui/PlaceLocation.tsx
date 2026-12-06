import { Suspense, useId, useState } from "react";
import { useLocale } from "@/shared/i18n";
import { Button, Spinner } from "@/shared/ui";
import { formatMessage, type PlaceMessages } from "../locales/messages";
import { isApproximateLocation } from "../model/placeDetailsPresentation";
import type { PlaceLocation as Location } from "../model/placeSchema";
import type { PlaceMapProps } from "./PlaceMap";
import { LoadBoundary } from "./LoadBoundary";
import { createReloadableLazy } from "./reloadableLazy";

// Leaflet, its stylesheet and its marker icons load with the map, so they are
// requested only when a place is opened.
const acquireMap = createReloadableLazy<PlaceMapProps>(() =>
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
  // Try again starts the boundary again with a map component that loads its
  // code again. Opening a place after a failed load gets such a component too.
  const [{ PlaceMap, attempt }, setLoad] = useState(() => ({
    PlaceMap: acquireMap(),
    attempt: 0,
  }));
  const retryMap = () => {
    const next = acquireMap();
    setLoad((load) => ({ PlaceMap: next, attempt: load.attempt + 1 }));
  };
  const { latitude, longitude } = location;
  const approximate = isApproximateLocation(location);
  const osmUrl = `https://www.openstreetmap.org/?mlat=${latitude}&mlon=${longitude}#map=17/${latitude}/${longitude}`;

  return (
    <section aria-labelledby={headingId} className="space-y-3">
      <h2 id={headingId} className="text-xl font-bold">
        {messages.location}
      </h2>
      <LoadBoundary
        key={attempt}
        fallback={
          <div className="space-y-2 rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--soft)] p-3 text-sm">
            <p>{messages.mapUnavailable}</p>
            <Button onClick={retryMap}>{messages.retry}</Button>
          </div>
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
      </LoadBoundary>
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
        className="inline-flex min-h-[44px] min-w-[44px] items-center font-semibold text-[var(--route)] hover:underline"
      >
        {messages.openInOsm} <span className="sr-only">– {placeName}</span>
      </a>
    </section>
  );
}
