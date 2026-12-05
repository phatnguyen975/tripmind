import { useId } from "react";
import { useLocale } from "@/shared/i18n";
import { formatMessage, type PlaceMessages } from "../locales/messages";
import { isApproximateLocation } from "../model/placeDetailsPresentation";
import type { PlaceLocation as Location } from "../model/placeSchema";
import { PlaceMap } from "./PlaceMap";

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
