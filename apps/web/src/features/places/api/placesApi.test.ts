import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  filterOptions,
  PLACES_BASE_URL,
  placeSummary,
  problemBody,
  searchPage,
} from "../../../../tests/support/places";
import { server } from "../../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import {
  EMPTY_DISCOVERY_QUERY,
  type DiscoveryQuery,
} from "../model/discoveryQuery";
import {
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
