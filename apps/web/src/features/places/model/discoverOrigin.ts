const PLACE_ID_PATTERN = /^[a-z0-9][a-z0-9_-]{0,31}$/;
const MAX_SEARCH_LENGTH = 2048;

/** Router state a Discover card hands to the place it opens. */
export interface DiscoverOrigin {
  discoverSearch: string;
}

/** Router state Back to results hands back to Discover. */
export interface DiscoverReturn {
  focusPlaceId: string;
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
