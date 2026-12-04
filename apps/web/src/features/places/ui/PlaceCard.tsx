import { useState } from "react";
import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import {
  DEFAULT_PLACE_IMAGE_URL,
  placeDisplayName,
  placeImageUrl,
  placeTypeLabel,
  priceLevelMarks,
  priceLevelText,
} from "../model/placePresentation";
import type { PlaceSummary } from "../model/placeSchema";
import { placeCardId, placeGridClasses } from "./placeGrid";

function PlaceCardImage({ place }: { place: PlaceSummary }) {
  const [failed, setFailed] = useState(false);
  const src = failed ? DEFAULT_PLACE_IMAGE_URL : placeImageUrl(place);

  return (
    <img
      src={src}
      alt=""
      width={400}
      height={300}
      loading="lazy"
      onError={() => {
        if (src !== DEFAULT_PLACE_IMAGE_URL) setFailed(true);
      }}
      className="aspect-[4/3] w-full bg-[var(--soft)] object-cover"
    />
  );
}

/**
 * One result: a single link named by the display name and described by the
 * type, district and price level.
 */
export function PlaceCard({ place }: { place: PlaceSummary }) {
  const { locale } = useLocale();
  const nameId = `${placeCardId(place.id)}-name`;
  const factsId = `${placeCardId(place.id)}-facts`;
  const unused = "₫".repeat(4 - place.priceLevel);

  return (
    <li>
      <Link
        id={placeCardId(place.id)}
        to={`/places/${place.id}`}
        aria-labelledby={nameId}
        aria-describedby={factsId}
        className="flex h-full flex-col overflow-hidden rounded-[var(--radius-surface)] border border-[var(--line)]/60 bg-[var(--surface)] text-[var(--text)] no-underline transition-colors duration-[var(--motion)] hover:border-[var(--route)]"
      >
        {/* Keyed by image so a new place starts with its own image. */}
        <PlaceCardImage
          key={place.primaryImage?.url ?? "default"}
          place={place}
        />
        <span className="flex flex-col gap-1 p-3.5">
          <span id={nameId} className="text-base leading-snug font-bold">
            {placeDisplayName(place, locale)}
          </span>
          <span id={factsId} className="flex flex-col gap-0.5 text-sm">
            <span className="text-[var(--muted)]">
              {placeTypeLabel(place.type, locale)} · {place.district}
            </span>
            <span className="font-semibold text-[var(--route)]">
              <span aria-hidden="true">
                {priceLevelMarks(place.priceLevel)}
                <span className="opacity-40">{unused}</span>
              </span>
              <span className="sr-only">
                {priceLevelText(place.priceLevel, locale)}
              </span>
            </span>
          </span>
        </span>
      </Link>
    </li>
  );
}

export function PlaceCardSkeletons({ count = 6 }: { count?: number }) {
  return (
    <ul aria-hidden="true" className={placeGridClasses}>
      {Array.from({ length: count }, (_, index) => (
        <li
          key={index}
          className="aspect-[4/5] animate-pulse rounded-[var(--radius-surface)] bg-[var(--soft)] motion-reduce:animate-none"
        />
      ))}
    </ul>
  );
}
