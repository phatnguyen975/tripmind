import { z } from "zod";
import type { SupportedLocale } from "@/shared/i18n";
import {
  searchPlacesResponseSchema,
  type SearchPlacesResponse,
} from "./placeSchema";

const PLACE_ID_PATTERN = /^[a-z0-9][a-z0-9_-]{0,31}$/;
const MAX_SEARCH_LENGTH = 2048;
/** 150 places in pages of 20 fit in eight pages. */
export const MAX_SNAPSHOT_PAGES = 8;

/** The pages Discover had loaded for one address and language. */
export interface DiscoverSnapshot {
  search: string;
  lang: SupportedLocale;
  pages: SearchPlacesResponse[];
}

/** Router state a Discover card hands to the place it opens. */
export interface DiscoverOrigin {
  discoverSearch: string;
  discoverSnapshot?: DiscoverSnapshot;
}

/** Router state Back to results hands back to Discover. */
export interface DiscoverReturn {
  focusPlaceId: string;
  restore?: DiscoverSnapshot;
}

function readObject(state: unknown): Record<string, unknown> {
  return typeof state === "object" && state !== null
    ? (state as Record<string, unknown>)
    : {};
}

/**
 * The address query Discover was showing, or an empty string when the place
 * was opened directly. Only a query string is accepted, so state that came
 * from anywhere else cannot send the traveler to another address.
 */
export function readDiscoverSearch(state: unknown): string {
  const { discoverSearch } = readObject(state);
  return typeof discoverSearch === "string" &&
    discoverSearch.length <= MAX_SEARCH_LENGTH &&
    /^\?[^#]*$/.test(discoverSearch)
    ? discoverSearch
    : "";
}

/** The place whose card should take focus when Discover opens again. */
export function readFocusPlaceId(state: unknown): string | null {
  const { focusPlaceId } = readObject(state);
  return typeof focusPlaceId === "string" && PLACE_ID_PATTERN.test(focusPlaceId)
    ? focusPlaceId
    : null;
}

const snapshotSchema = z
  .strictObject({
    search: z.string().max(MAX_SEARCH_LENGTH),
    lang: z.enum(["vi", "en"]),
    pages: z.array(searchPlacesResponseSchema).min(1).max(MAX_SNAPSHOT_PAGES),
  })
  .refine(({ pages }) =>
    pages.every((page) => page.release.version === pages[0].release.version),
  )
  // Only the last loaded page may be the end of the list.
  .refine(({ pages }) =>
    pages.slice(0, -1).every((page) => page.nextCursor !== null),
  );

/**
 * Pages carried in router state. History state is not trusted: it is used only
 * when every page matches the search response contract and the pages form one
 * list of one release.
 */
export function readDiscoverSnapshot(value: unknown): DiscoverSnapshot | null {
  const parsed = snapshotSchema.safeParse(value);
  return parsed.success ? parsed.data : null;
}

/** The snapshot a place was opened with, if it belongs to the origin address. */
export function readOriginSnapshot(state: unknown): DiscoverSnapshot | null {
  const snapshot = readDiscoverSnapshot(readObject(state).discoverSnapshot);
  return snapshot && snapshot.search === readDiscoverSearch(state)
    ? snapshot
    : null;
}

/** The snapshot Back to results handed back, if it belongs to this address. */
export function readReturnSnapshot(
  state: unknown,
  address: { search: string; lang: SupportedLocale },
): DiscoverSnapshot | null {
  const snapshot = readDiscoverSnapshot(readObject(state).restore);
  return snapshot &&
    snapshot.search === address.search &&
    snapshot.lang === address.lang
    ? snapshot
    : null;
}
