import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  filterOptions,
  placeDetails,
  PLACES_BASE_URL,
  placeImage,
  placeSummary,
  pricedOption,
  problemBody,
  searchPage,
  weeklyHours,
} from "../../../../tests/support/places";
import { server } from "../../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import {
  EMPTY_DISCOVERY_QUERY,
  type DiscoveryQuery,
} from "../model/discoveryQuery";
import {
  getPlace,
  getPlaceFilterOptions,
  PlacesApiError,
  searchPlaces,
} from "./placesApi";

function createClient() {
  const sessionManager = createSessionManager({ baseUrl: PLACES_BASE_URL });
  sessionManager.setSession({
    outcome: "signedIn",
    accessToken: "member-token",
    expiresIn: 600,
    account: {
      id: "account-a",
      role: "member",
      displayName: "Linh",
      avatarUrl: null,
    },
  });
  return createHttpClient({ baseUrl: PLACES_BASE_URL, sessionManager });
}

function query(overrides: Partial<DiscoveryQuery> = {}): DiscoveryQuery {
  return { ...EMPTY_DISCOVERY_QUERY, ...overrides };
}

async function captureSearchUrl(
  run: (httpClient: ReturnType<typeof createClient>) => Promise<unknown>,
) {
  let captured: Request | undefined;
  server.use(
    http.get(`${PLACES_BASE_URL}/places`, ({ request }) => {
      captured = request;
      return HttpResponse.json(searchPage([]));
    }),
  );
  await run(createClient());
  if (!captured) throw new Error("No request captured");
  return captured;
}

async function failure(promise: Promise<unknown>): Promise<PlacesApiError> {
  try {
    await promise;
  } catch (error) {
    expect(error).toBeInstanceOf(PlacesApiError);
    return error as PlacesApiError;
  }
  throw new Error("Expected the request to fail");
}

describe("searchPlaces request (T04.1-A)", () => {
  it("sends every filter exactly as the contract defines", async () => {
    const request = await captureSearchUrl((client) =>
      searchPlaces(
        client,
        query({
          q: "  ben thanh  ",
          types: ["museum", "market"],
          districts: ["Quận 1", "Quận 3"],
          priceLevels: [1, 2],
          weekday: "mon",
          time: "10:00",
        }),
        { lang: "en", limit: 20, cursor: "abc" },
      ),
    );

    const params = new URL(request.url).searchParams;
    expect(params.get("q")).toBe("ben thanh");
    expect(params.getAll("type")).toEqual(["museum", "market"]);
    expect(params.getAll("district")).toEqual(["Quận 1", "Quận 3"]);
    expect(params.getAll("priceLevel")).toEqual(["1", "2"]);
    expect(params.get("weekday")).toBe("mon");
    expect(params.get("time")).toBe("10:00");
    expect(params.get("lang")).toBe("en");
    expect(params.get("limit")).toBe("20");
    expect(params.get("cursor")).toBe("abc");
  });

  it("omits empty values and blank or whitespace-only keywords", async () => {
    const request = await captureSearchUrl((client) =>
      searchPlaces(client, query({ q: "   " }), { lang: "vi" }),
    );

    expect([...new URL(request.url).searchParams.keys()]).toEqual(["lang"]);
  });

  it("makes public requests without credentials", async () => {
    const request = await captureSearchUrl((client) =>
      searchPlaces(client, query(), { lang: "vi" }),
    );

    expect(request.headers.get("Authorization")).toBeNull();
    expect(request.credentials).not.toBe("include");
  });

  it("returns a validated page of places", async () => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places`, () =>
        HttpResponse.json(searchPage(["p001", "p002"], "next-1")),
      ),
    );

    const page = await searchPlaces(createClient(), query(), { lang: "vi" });

    expect(page.release.version).toBe("hcm-r1");
    expect(page.items.map((item) => item.id)).toEqual(["p001", "p002"]);
    expect(page.nextCursor).toBe("next-1");
  });

  it.each([
    ["an unknown top-level member", { ...searchPage(["p001"]), extra: true }],
    ["a missing release", { items: [], nextCursor: null }],
    ["a missing nextCursor", { release: { version: "hcm-r1" }, items: [] }],
    [
      "an item with an out-of-range price level",
      {
        ...searchPage([]),
        items: [placeSummary("p001", { priceLevel: 5 })],
      },
    ],
    [
      "an item with an unknown member",
      {
        ...searchPage([]),
        items: [placeSummary("p001", { rating: 4.5 })],
      },
    ],
    [
      "an item without a district",
      {
        ...searchPage([]),
        items: [placeSummary("p001", { district: undefined })],
      },
    ],
  ])("rejects a response with %s", async (_name, body) => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places`, () => HttpResponse.json(body)),
    );

    const error = await failure(
      searchPlaces(createClient(), query(), { lang: "vi" }),
    );
    expect(error.kind).toBe("invalidResponse");
  });

  it("accepts an item whose primary image is null and whose English name is null", async () => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places`, () =>
        HttpResponse.json({
          ...searchPage([]),
          items: [placeSummary("p019", { primaryImage: null, nameEn: null })],
        }),
      ),
    );

    const page = await searchPlaces(createClient(), query(), { lang: "vi" });
    expect(page.items[0].primaryImage).toBeNull();
    expect(page.items[0].nameEn).toBeNull();
  });
});

describe("getPlaceFilterOptions (T04.1-B)", () => {
  it("returns the release, types with Vietnamese labels, districts in served order and price levels", async () => {
    let captured: Request | undefined;
    server.use(
      http.get(`${PLACES_BASE_URL}/place-filter-options`, ({ request }) => {
        captured = request;
        return HttpResponse.json(filterOptions());
      }),
    );

    const options = await getPlaceFilterOptions(createClient());

    expect(options).toEqual(filterOptions());
    expect(options.districts).toEqual(["Củ Chi", "Quận 1", "Quận 3"]);
    expect(captured?.headers.get("Authorization")).toBeNull();
  });

  it.each([
    ["price levels other than 1 to 4", { priceLevels: [1, 2, 3] }],
    ["a type without a Vietnamese label", { types: [{ code: "museum" }] }],
    ["an unknown member", { extra: 1 }],
  ])("rejects a response with %s", async (_name, overrides) => {
    server.use(
      http.get(`${PLACES_BASE_URL}/place-filter-options`, () =>
        HttpResponse.json(filterOptions(overrides)),
      ),
    );

    const error = await failure(getPlaceFilterOptions(createClient()));
    expect(error.kind).toBe("invalidResponse");
  });
});

describe("problem decoding (T04.1-C)", () => {
  it("decodes invalid-place-query with its invalid parameters", async () => {
    const invalidParameters = [
      {
        name: "type",
        code: "unknownValue",
        message: "Choose a place type from the filter options.",
      },
    ];
    server.use(
      http.get(`${PLACES_BASE_URL}/places`, () =>
        HttpResponse.json(
          problemBody("invalid-place-query", 400, { invalidParameters }),
          {
            status: 400,
            headers: { "Content-Type": "application/problem+json" },
          },
        ),
      ),
    );

    const error = await failure(
      searchPlaces(createClient(), query(), { lang: "vi" }),
    );

    expect(error.kind).toBe("invalidQuery");
    expect(error.status).toBe(400);
    expect(error.invalidParameters).toEqual(invalidParameters);
  });

  it("decodes stale-place-cursor as its own kind", async () => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places`, () =>
        HttpResponse.json(problemBody("stale-place-cursor", 400), {
          status: 400,
        }),
      ),
    );

    const error = await failure(
      searchPlaces(createClient(), query(), { lang: "vi", cursor: "old" }),
    );
    expect(error.kind).toBe("staleCursor");
    expect(error.status).toBe(400);
  });

  it("decodes places-unavailable for search and filter options", async () => {
    const unavailable = () =>
      HttpResponse.json(problemBody("places-unavailable", 503), {
        status: 503,
      });
    server.use(
      http.get(`${PLACES_BASE_URL}/places`, unavailable),
      http.get(`${PLACES_BASE_URL}/place-filter-options`, unavailable),
    );

    const search = await failure(
      searchPlaces(createClient(), query(), { lang: "vi" }),
    );
    const options = await failure(getPlaceFilterOptions(createClient()));

    expect(search.kind).toBe("unavailable");
    expect(search.status).toBe(503);
    expect(options.kind).toBe("unavailable");
  });

  it("decodes other server failures, including a bare 500, as server errors", async () => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places`, () =>
        HttpResponse.json(problemBody("internal-error", 500), { status: 500 }),
      ),
      http.get(
        `${PLACES_BASE_URL}/place-filter-options`,
        () => new HttpResponse("oops", { status: 500 }),
      ),
    );

    const search = await failure(
      searchPlaces(createClient(), query(), { lang: "vi" }),
    );
    const options = await failure(getPlaceFilterOptions(createClient()));

    expect(search.kind).toBe("server");
    expect(search.status).toBe(500);
    expect(options.kind).toBe("server");
  });

  it("decodes a 400 with an unrecognized problem type as a server error", async () => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places`, () =>
        HttpResponse.json(problemBody("something-else", 400), { status: 400 }),
      ),
    );

    const error = await failure(
      searchPlaces(createClient(), query(), { lang: "vi" }),
    );
    expect(error.kind).toBe("server");
  });

  it("decodes a network failure as its own kind", async () => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places`, () => HttpResponse.error()),
    );

    const error = await failure(
      searchPlaces(createClient(), query(), { lang: "vi" }),
    );
    expect(error.kind).toBe("network");
  });

  it("lets a cancelled request surface as an abort, not a places error", async () => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places`, async () => {
        await new Promise((resolve) => setTimeout(resolve, 200));
        return HttpResponse.json(searchPage([]));
      }),
    );
    const controller = new AbortController();

    const pending = searchPlaces(createClient(), query(), {
      lang: "vi",
      signal: controller.signal,
    });
    controller.abort();

    await expect(pending).rejects.toMatchObject({ name: "AbortError" });
  });
});

const day = [{ opens: "08:00", closes: "17:00" }];

describe("getPlace request (T05.1-A)", () => {
  it("reads one place publicly, without credentials", async () => {
    let captured: Request | undefined;
    server.use(
      http.get(`${PLACES_BASE_URL}/places/:placeId`, ({ request }) => {
        captured = request;
        return HttpResponse.json(placeDetails("p900"));
      }),
    );

    const place = await getPlace(createClient(), "p900");

    expect(new URL(captured!.url).pathname).toBe("/places/p900");
    expect(captured!.headers.get("Authorization")).toBeNull();
    expect(captured!.credentials).not.toBe("include");
    expect(place).toEqual(placeDetails("p900"));
  });

  it("sends an ID containing a slash as %2F", async () => {
    let captured: Request | undefined;
    server.use(
      http.get(`${PLACES_BASE_URL}/places/*`, ({ request }) => {
        captured = request;
        return HttpResponse.json(placeDetails("p900"));
      }),
    );

    await getPlace(createClient(), "a/b");

    expect(new URL(captured!.url).pathname).toBe("/places/a%2Fb");
  });

  it("lets a cancelled request surface as an abort", async () => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places/:placeId`, async () => {
        await new Promise((resolve) => setTimeout(resolve, 200));
        return HttpResponse.json(placeDetails("p900"));
      }),
    );
    const controller = new AbortController();

    const pending = getPlace(createClient(), "p900", {
      signal: controller.signal,
    });
    controller.abort();

    await expect(pending).rejects.toMatchObject({ name: "AbortError" });
  });
});

describe("place details schema (T05.1-A)", () => {
  async function read(body: Record<string, unknown>) {
    server.use(
      http.get(`${PLACES_BASE_URL}/places/:placeId`, () =>
        HttpResponse.json(body),
      ),
    );
    return getPlace(createClient(), "p900");
  }

  it("accepts typical duration when the server includes it", async () => {
    await expect(
      read(placeDetails("p900", { typicalDurationMin: 90 })),
    ).resolves.toMatchObject({ typicalDurationMin: 90 });
  });

  it.each([
    ["an unknown top-level member", placeDetails("p900", { rating: 4.5 })],
    ["a missing address", placeDetails("p900", { address: undefined })],
    ["a missing release", placeDetails("p900", { release: undefined })],
    ["an empty description", placeDetails("p900", { description: "" })],
    ["a price level of 5", placeDetails("p900", { priceLevel: 5 })],
    [
      "a negative visit price",
      placeDetails("p900", { listedVisitPriceVnd: -1 }),
    ],
    [
      "a fractional visit price",
      placeDetails("p900", { listedVisitPriceVnd: 1.5 }),
    ],
    [
      "a check date that is not a date",
      placeDetails("p900", { checkedOn: "24/11/2026" }),
    ],
    [
      "an unknown location member",
      placeDetails("p900", {
        location: { latitude: 10, longitude: 106, precision: "poi", zoom: 3 },
      }),
    ],
    [
      "an unknown location precision",
      placeDetails("p900", {
        location: { latitude: 10, longitude: 106, precision: "area" },
      }),
    ],
    [
      "a latitude out of range",
      placeDetails("p900", {
        location: { latitude: 91, longitude: 106, precision: "poi" },
      }),
    ],
    [
      "a missing weekday",
      placeDetails("p900", { weeklyHours: weeklyHours({ sun: undefined }) }),
    ],
    [
      "an unknown weekday",
      placeDetails("p900", { weeklyHours: weeklyHours({ holiday: day }) }),
    ],
    [
      "an opening time without two digits",
      placeDetails("p900", {
        weeklyHours: weeklyHours({ mon: [{ opens: "8:00", closes: "17:00" }] }),
      }),
    ],
    [
      "an opening time of 24:00",
      placeDetails("p900", {
        weeklyHours: weeklyHours({
          mon: [{ opens: "24:00", closes: "26:00" }],
        }),
      }),
    ],
    [
      "a closing time after 48:00",
      placeDetails("p900", {
        weeklyHours: weeklyHours({
          mon: [{ opens: "08:00", closes: "48:01" }],
        }),
      }),
    ],
    [
      "an unknown period member",
      placeDetails("p900", {
        weeklyHours: weeklyHours({
          mon: [{ opens: "08:00", closes: "17:00", note: "x" }],
        }),
      }),
    ],
    [
      "more than eight periods in a day",
      placeDetails("p900", {
        weeklyHours: weeklyHours({
          mon: Array.from({ length: 9 }, () => ({
            opens: "08:00",
            closes: "09:00",
          })),
        }),
      }),
    ],
    [
      "an unknown option kind",
      placeDetails("p900", {
        pricedOptions: [pricedOption("m1", { kind: "gift" })],
      }),
    ],
    [
      "an unknown visit charge relation",
      placeDetails("p900", {
        pricedOptions: [pricedOption("m1", { visitChargeRelation: "maybe" })],
      }),
    ],
    [
      "a negative option price",
      placeDetails("p900", {
        pricedOptions: [pricedOption("m1", { priceVnd: -5 })],
      }),
    ],
    [
      "an unknown option member",
      placeDetails("p900", {
        pricedOptions: [pricedOption("m1", { discount: 10 })],
      }),
    ],
    ["no sources", placeDetails("p900", { sources: [] })],
    [
      "a source without topics",
      placeDetails("p900", {
        sources: [{ url: "https://example.org/a", covers: [] }],
      }),
    ],
    [
      "a source repeating a topic",
      placeDetails("p900", {
        sources: [{ url: "https://example.org/a", covers: ["hours", "hours"] }],
      }),
    ],
    [
      "a source with an unknown member",
      placeDetails("p900", {
        sources: [{ url: "https://example.org/a", covers: ["hours"], note: 1 }],
      }),
    ],
    [
      "an image with an unknown member",
      placeDetails("p900", { images: [placeImage("p900", { width: 400 })] }),
    ],
    [
      "more than 20 images",
      placeDetails("p900", {
        images: Array.from({ length: 21 }, () => placeImage("p900")),
      }),
    ],
  ])("rejects a response with %s", async (_name, body) => {
    const error = await failure(read(body));

    expect(error.kind).toBe("invalidResponse");
  });

  it("accepts topics it does not recognize in sources[].covers", async () => {
    const place = await read(
      placeDetails("p900", {
        sources: [
          { url: "https://example.org/a", covers: ["hours", "parking"] },
        ],
      }),
    );

    expect(place.sources[0].covers).toEqual(["hours", "parking"]);
  });

  it("accepts a place with no English name, image, option or note", async () => {
    const place = await read(
      placeDetails("p019", {
        nameEn: null,
        images: [],
        pricedOptions: [],
        openingHoursNote: null,
      }),
    );

    expect(place.nameEn).toBeNull();
    expect(place.images).toEqual([]);
    expect(place.pricedOptions).toEqual([]);
  });

  it("accepts a closed day and closing times past midnight", async () => {
    const place = await read(
      placeDetails("p054", {
        weeklyHours: weeklyHours({
          mon: [],
          fri: [{ opens: "18:00", closes: "26:00" }],
          sat: [{ opens: "00:00", closes: "48:00" }],
        }),
      }),
    );

    expect(place.weeklyHours.mon).toEqual([]);
    expect(place.weeklyHours.fri[0].closes).toBe("26:00");
    expect(place.weeklyHours.sat[0].closes).toBe("48:00");
  });
});

describe("place details problem decoding (T05.1-B)", () => {
  function respondWith(response: () => Response) {
    server.use(http.get(`${PLACES_BASE_URL}/places/:placeId`, response));
    return failure(getPlace(createClient(), "p900"));
  }

  it("decodes place-not-found as notFound", async () => {
    const error = await respondWith(() =>
      HttpResponse.json(problemBody("place-not-found", 404), { status: 404 }),
    );

    expect(error.kind).toBe("notFound");
    expect(error.status).toBe(404);
  });

  it("decodes places-unavailable as unavailable", async () => {
    const error = await respondWith(() =>
      HttpResponse.json(problemBody("places-unavailable", 503), {
        status: 503,
      }),
    );

    expect(error.kind).toBe("unavailable");
    expect(error.status).toBe(503);
  });

  it("decodes a 500 problem and an unreadable 500 as server errors", async () => {
    const problem = await respondWith(() =>
      HttpResponse.json(problemBody("internal-error", 500), { status: 500 }),
    );
    const bare = await respondWith(
      () => new HttpResponse("oops", { status: 500 }),
    );

    expect(problem.kind).toBe("server");
    expect(bare.kind).toBe("server");
  });

  it("decodes any other problem, including a 404 of another type, as a server error", async () => {
    const other404 = await respondWith(() =>
      HttpResponse.json(problemBody("something-else", 404), { status: 404 }),
    );
    const bare404 = await respondWith(
      () => new HttpResponse("missing", { status: 404 }),
    );
    const wrongStatus = await respondWith(() =>
      HttpResponse.json(problemBody("place-not-found", 400), { status: 400 }),
    );

    expect(other404.kind).toBe("server");
    expect(bare404.kind).toBe("server");
    expect(wrongStatus.kind).toBe("server");
  });

  it("decodes a failed send as a network error", async () => {
    const error = await respondWith(() => HttpResponse.error());

    expect(error.kind).toBe("network");
  });
});
