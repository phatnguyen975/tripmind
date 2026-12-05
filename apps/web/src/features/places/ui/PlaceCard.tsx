import { useState } from "react";
import { Link, useLocation } from "react-router";
import { useLocale } from "@/shared/i18n";
import {
  DEFAULT_PLACE_IMAGE_URL,
  placeDisplayName,
  placeImageUrl,
  placeTypeLabel,
  priceLevelMarks,
  priceLevelText,
} from "../model/placePresentation";
import type { DiscoverOrigin } from "../model/discoverOrigin";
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
 * One result. The link carries only the display name, so its visible text is
 * its accessible name; the type, district and price level describe it. The
 * link stretches over the whole card, so the card is one target.
 */
export function PlaceCard({ place }: { place: PlaceSummary }) {
  const { locale } = useLocale();
  const { search } = useLocation();
  const origin: DiscoverOrigin = { discoverSearch: search };
  const factsId = `${placeCardId(place.id)}-facts`;
  const unused = "₫".repeat(4 - place.priceLevel);

  return (
    <li className="relative flex flex-col overflow-hidden rounded-[var(--radius-surface)] border border-[var(--line)]/60 bg-[var(--surface)] text-[var(--text)] transition-colors duration-[var(--motion)] hover:border-[var(--route)] has-[a:focus-visible]:outline-[3px] has-[a:focus-visible]:outline-offset-2 has-[a:focus-visible]:outline-[color:var(--focus)]">
      {/* Keyed by image so a new place starts with its own image. */}
      <PlaceCardImage
        key={place.primaryImage?.url ?? "default"}
        place={place}
      />
      <div className="flex flex-col gap-1 p-3.5">
        <Link
          id={placeCardId(place.id)}
          to={`/places/${place.id}`}
          state={origin}
          aria-describedby={factsId}
          className="rounded-[0.25rem] text-base leading-snug font-bold text-[var(--text)] no-underline after:absolute after:inset-0 after:rounded-[var(--radius-surface)] focus-visible:outline-none!"
        >
          {placeDisplayName(place, locale)}
        </Link>
        <div id={factsId} className="flex flex-col gap-0.5 text-sm">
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
        </div>
      </div>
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
