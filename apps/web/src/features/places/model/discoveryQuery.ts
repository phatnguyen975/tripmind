export const WEEKDAYS = [
  "mon",
  "tue",
  "wed",
  "thu",
  "fri",
  "sat",
  "sun",
] as const;
export type Weekday = (typeof WEEKDAYS)[number];

export const MAX_KEYWORD_LENGTH = 100;
const MAX_FILTER_VALUES = 50;
const TIME_PATTERN = /^([01][0-9]|2[0-3]):[0-5][0-9]$/;

/** Keyword and filters shown in the page address. */
export interface DiscoveryQuery {
  q: string;
  types: string[];
  districts: string[];
  priceLevels: number[];
  weekday: Weekday | null;
  time: string | null;
}

export interface SearchParamOptions {
  lang: "vi" | "en";
  limit?: number;
  cursor?: string | null;
}

export const EMPTY_DISCOVERY_QUERY: DiscoveryQuery = {
  q: "",
  types: [],
  districts: [],
  priceLevels: [],
  weekday: null,
  time: null,
};

function isWeekday(value: string | null): value is Weekday {
  return WEEKDAYS.some((weekday) => weekday === value);
}

function uniqueNonEmpty(values: string[]): string[] {
  return [...new Set(values.filter((value) => value !== ""))].slice(
    0,
    MAX_FILTER_VALUES,
  );
}

/** Trims the keyword and caps it at the contract length in characters. */
function normalizeKeyword(raw: string): string {
  return Array.from(raw.trim()).slice(0, MAX_KEYWORD_LENGTH).join("").trim();
}

/** Reads the discovery query from a page address, dropping invalid values. */
export function parseDiscoveryQuery(params: URLSearchParams): DiscoveryQuery {
  const weekday = params.get("weekday");
  const time = params.get("time");
  const priceLevels = params
    .getAll("priceLevel")
    .filter((value) => /^[1-4]$/.test(value))
    .map(Number);

  return {
    q: normalizeKeyword(params.get("q") ?? ""),
    types: uniqueNonEmpty(params.getAll("type")),
    districts: uniqueNonEmpty(params.getAll("district")),
    priceLevels: [...new Set(priceLevels)],
    weekday: isWeekday(weekday) ? weekday : null,
    time: time !== null && TIME_PATTERN.test(time) ? time : null,
  };
}

function appendQuery(params: URLSearchParams, query: DiscoveryQuery) {
  const q = normalizeKeyword(query.q);
  if (q) params.append("q", q);
  for (const type of query.types) params.append("type", type);
  for (const district of query.districts) params.append("district", district);
  for (const level of query.priceLevels) {
    params.append("priceLevel", String(level));
  }
  if (query.weekday) params.append("weekday", query.weekday);
  if (query.time) params.append("time", query.time);
}

/** Writes the page address for a query. Empty values are omitted. */
export function toAddressParams(query: DiscoveryQuery): URLSearchParams {
  const params = new URLSearchParams();
  appendQuery(params, query);
  return params;
}

/** Builds `GET /places` parameters in contract order. Empty values are omitted. */
export function toSearchParams(
  query: DiscoveryQuery,
  options: SearchParamOptions,
): URLSearchParams {
  const params = new URLSearchParams();
  appendQuery(params, query);
  params.append("lang", options.lang);
  if (options.limit !== undefined)
    params.append("limit", String(options.limit));
  if (options.cursor) params.append("cursor", options.cursor);
  return params;
}

/** Number of selected filter values, not counting the keyword. */
export function activeFilterCount(query: DiscoveryQuery): number {
  return (
    query.types.length +
    query.districts.length +
    query.priceLevels.length +
    (query.weekday ? 1 : 0) +
    (query.time ? 1 : 0)
  );
}

/** The query with every filter removed. The keyword stays. */
export function withoutFilters(query: DiscoveryQuery): DiscoveryQuery {
  return { ...EMPTY_DISCOVERY_QUERY, q: query.q };
}
