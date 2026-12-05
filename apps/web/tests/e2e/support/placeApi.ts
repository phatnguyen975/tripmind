import type { Page, Route } from "@playwright/test";
import { readFileSync } from "node:fs";

export const API_URL = "http://127.0.0.1:8080";
export const MEDIA_URL = "https://media.tripmind.example";
export const PAGE_SIZE = 20;

export interface PlaceSummary {
  id: string;
  nameVi: string;
  nameEn: string | null;
  type: { code: string; labelVi: string };
  district: string;
  priceLevel: number;
  primaryImage: Record<string, string> | null;
}

const fixture = JSON.parse(
  readFileSync(
    new URL("../fixtures/hcm-r1-place-summaries.json", import.meta.url),
    "utf8",
  ),
) as { release: string; items: PlaceSummary[] };

/** The 150 places of release hcm-r1 in browse order (Vietnamese name, then id). */
export const PLACES: readonly PlaceSummary[] = fixture.items;

export interface PlaceDetails {
  id: string;
  nameVi: string;
  nameEn: string | null;
  [member: string]: unknown;
}

const detailsFixture = JSON.parse(
  readFileSync(
    new URL("../fixtures/hcm-r1-place-details.json", import.meta.url),
    "utf8",
  ),
) as { release: string; items: Record<string, PlaceDetails> };

/** Details of the six places the details suite opens, by place ID. */
export const DETAILS: Readonly<Record<string, PlaceDetails>> =
  detailsFixture.items;

export interface Reply {
  status: number;
  body: unknown;
  contentType?: string;
}

export function json(body: unknown): Reply {
  return { status: 200, body };
}

export function problem(status: number, slug: string): Reply {
  return {
    status,
    contentType: "application/problem+json",
    body: {
      type: `urn:tripmind:problem:${slug}`,
      title: "Problem",
      status,
      detail: "Detail",
    },
  };
}

export function searchReply(
  items: readonly PlaceSummary[],
  nextCursor: string | null,
  version = fixture.release,
): Reply {
  return { status: 200, body: { release: { version }, items, nextCursor } };
}

/** One contract-shaped page of the full list, cursors are page offsets. */
export function pageOf(
  places: readonly PlaceSummary[],
  params: URLSearchParams,
  version = fixture.release,
): Reply {
  const cursor = params.get("cursor");
  const offset = cursor ? Number(cursor.replace("o", "")) : 0;
  const next = offset + PAGE_SIZE;
  return searchReply(
    places.slice(offset, next),
    next < places.length ? `o${next}` : null,
    version,
  );
}

export type SearchHandler = (
  params: URLSearchParams,
  call: number,
) => Reply | "network-error";

export type DetailsHandler = (
  placeId: string,
  call: number,
) => Reply | "network-error";

export interface PlaceApi {
  /** Every search request, in order. */
  searches: URLSearchParams[];
  /** The raw path of every place details request, in order. */
  detailRequests: string[];
  /** Authorization headers seen on place requests, to prove they are public. */
  authorizationHeaders: (string | undefined)[];
  /** URLs that were neither loopback nor served by this suite. */
  unservedExternalRequests: string[];
  onDetails: (handler: DetailsHandler) => void;
  /** Number of filter-options requests. */
  optionRequests: () => number;
  onSearch: (handler: SearchHandler) => void;
  onOptions: (handler: () => Reply) => void;
}

const defaultSearch: SearchHandler = (params) => {
  const q = params.get("q") ?? "";
  // A nonblank keyword without searchable tokens matches nothing.
  if (q.trim() !== "" && !/[\p{L}\p{N}]/u.test(q)) {
    return searchReply([], null);
  }
  return pageOf(PLACES, params);
};

function options() {
  const types = new Map<string, string>();
  for (const place of PLACES) types.set(place.type.code, place.type.labelVi);
  return {
    release: { version: fixture.release },
    types: [...types]
      .sort(([left], [right]) => (left < right ? -1 : 1))
      .map(([code, labelVi]) => ({ code, labelVi })),
    districts: [...new Set(PLACES.map((place) => place.district))].sort(
      new Intl.Collator("vi").compare,
    ),
    priceLevels: [1, 2, 3, 4],
  };
}

function fulfill(route: Route, reply: Reply) {
  return route.fulfill({
    status: reply.status,
    contentType: reply.contentType ?? "application/json",
    headers: {
      "access-control-allow-origin": "*",
      "cache-control": "no-store",
    },
    body: JSON.stringify(reply.body),
  });
}

const defaultDetails: DetailsHandler = (placeId) => {
  const details = DETAILS[placeId];
  return details ? json(details) : problem(404, "place-not-found");
};

export const TILE_HOST = "https://tile.openstreetmap.org";
const STAND_IN_TILE =
  '<svg xmlns="http://www.w3.org/2000/svg" width="256" height="256"><rect width="256" height="256" fill="#e8e0d0"/><path d="M0 128H256M128 0V256" stroke="#fff" stroke-width="8"/></svg>';

const STAND_IN_IMAGE =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><rect width="400" height="300" fill="#8fb8b0"/></svg>';

/**
 * Serves discovery operations in the browser with contract-shaped responses.
 * No request reaches the backend, so these suites do not establish real
 * integration. `failingImageIds` lists places whose image cannot be loaded.
 */
export async function installPlaceApi(
  page: Page,
  { failingImageIds = [] as string[], failingImageUrls = [] as string[] } = {},
): Promise<PlaceApi> {
  const searches: URLSearchParams[] = [];
  const detailRequests: string[] = [];
  const authorizationHeaders: (string | undefined)[] = [];
  const unservedExternalRequests: string[] = [];
  let detailsHandler: DetailsHandler = defaultDetails;

  // Registered first, so it applies last: any non-loopback request that no
  // later route serves is refused and recorded.
  await page.route(
    (url) => !/^(127\.0\.0\.1|localhost)$/.test(url.hostname),
    (route) => {
      unservedExternalRequests.push(route.request().url());
      return route.abort("blockedbyclient");
    },
  );
  let optionCount = 0;
  let searchHandler: SearchHandler = defaultSearch;
  let optionsHandler = () => json(options());

  await page.route(`${API_URL}/accounts/session/renewal`, (route) =>
    fulfill(route, problem(401, "renewal-rejected")),
  );
  await page.route(`${API_URL}/place-filter-options`, (route) => {
    optionCount += 1;
    return fulfill(route, optionsHandler());
  });
  await page.route(/^http:\/\/127\.0\.0\.1:8080\/places(\?.*)?$/, (route) => {
    const params = new URL(route.request().url()).searchParams;
    searches.push(params);
    const reply = searchHandler(params, searches.length);
    return reply === "network-error"
      ? route.abort("connectionfailed")
      : fulfill(route, reply);
  });
  await page.route(
    /^http:\/\/127\.0\.0\.1:8080\/places\/[^?]+(\?.*)?$/,
    (route) => {
      const request = route.request();
      const rawPath = new URL(request.url()).pathname;
      detailRequests.push(rawPath);
      authorizationHeaders.push(request.headers()["authorization"]);
      const placeId = decodeURIComponent(rawPath.slice("/places/".length));
      const reply = detailsHandler(placeId, detailRequests.length);
      return reply === "network-error"
        ? route.abort("connectionfailed")
        : fulfill(route, reply);
    },
  );
  await page.route(`${TILE_HOST}/**`, (route) =>
    route.fulfill({ contentType: "image/svg+xml", body: STAND_IN_TILE }),
  );
  await page.route(`${MEDIA_URL}/**`, (route) => {
    const url = route.request().url();
    const failing =
      failingImageIds.some((id) => url.includes(`/images/${id}/`)) ||
      failingImageUrls.some((fragment) => url.includes(fragment));
    return failing
      ? route.abort("failed")
      : route.fulfill({ contentType: "image/svg+xml", body: STAND_IN_IMAGE });
  });

  return {
    searches,
    detailRequests,
    authorizationHeaders,
    unservedExternalRequests,
    onDetails: (handler) => {
      detailsHandler = handler;
    },
    optionRequests: () => optionCount,
    onSearch: (handler) => {
      searchHandler = handler;
    },
    onOptions: (handler) => {
      optionsHandler = handler;
    },
  };
}
