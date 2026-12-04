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

export function priceLevelMarks(level: number): string {
  return "₫".repeat(level);
}

export function placeImageUrl(place: Pick<PlaceSummary, "primaryImage">) {
  return place.primaryImage?.url ?? DEFAULT_PLACE_IMAGE_URL;
}
