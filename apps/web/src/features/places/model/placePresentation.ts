import type { SupportedLocale } from "@/shared/i18n";
import defaultPlaceImageUrl from "../assets/default-place.svg";
import { formatMessage, getPlaceMessages } from "../locales/messages";
import type { PlaceSummary, PlaceType } from "./placeSchema";

export const DEFAULT_PLACE_IMAGE_URL: string = defaultPlaceImageUrl;

/** The name for the language, falling back to the Vietnamese name. */
export function placeDisplayName(
  place: Pick<PlaceSummary, "nameVi" | "nameEn">,
  locale: SupportedLocale,
): string {
  return locale === "en" ? (place.nameEn ?? place.nameVi) : place.nameVi;
}

/**
 * Vietnamese shows the release's label. English shows the web message for the
 * code, falling back to the Vietnamese label for a code it does not know.
 */
export function placeTypeLabel(
  type: PlaceType,
  locale: SupportedLocale,
): string {
  if (locale === "vi") return type.labelVi;
  const labels: Record<string, string> = getPlaceMessages("en").typeLabels;
  return labels[type.code] ?? type.labelVi;
}

export function priceLevelText(level: number, locale: SupportedLocale): string {
  return formatMessage(getPlaceMessages(locale).priceLevelN, { n: level });
}

/**
 * VND bounds of each price level (`min` inclusive, `max` exclusive). The
 * release data does not state them; these follow where its places fall:
 * level 1 tops out at 35k, level 2 at 115k, level 3 at 350k, level 4 starts
 * at 400k.
 */
const PRICE_LEVEL_BANDS: Record<number, { min?: number; max?: number }> = {
  1: { max: 50_000 },
  2: { min: 50_000, max: 150_000 },
  3: { min: 150_000, max: 400_000 },
  4: { min: 400_000 },
};

function shortVnd(amount: number, locale: SupportedLocale): string {
  const text = `${amount / 1000}k`;
  return locale === "vi" ? text : `₫${text}`;
}

/** The spending range of a level, e.g. `50k–150k`, `Dưới 50k`, `Từ 400k`. */
export function priceLevelRange(
  level: number,
  locale: SupportedLocale,
): string {
  const messages = getPlaceMessages(locale);
  const { min, max } = PRICE_LEVEL_BANDS[level] ?? {};
  if (min === undefined && max !== undefined) {
    return formatMessage(messages.priceBandUnder, {
      max: shortVnd(max, locale),
    });
  }
  if (min !== undefined && max === undefined) {
    return formatMessage(messages.priceBandFrom, {
      min: shortVnd(min, locale),
    });
  }
  if (min !== undefined && max !== undefined) {
    return formatMessage(messages.priceBandBetween, {
      min: shortVnd(min, locale),
      max: shortVnd(max, locale),
    });
  }
  return "";
}

export function placeImageUrl(place: Pick<PlaceSummary, "primaryImage">) {
  return place.primaryImage?.url ?? DEFAULT_PLACE_IMAGE_URL;
}
