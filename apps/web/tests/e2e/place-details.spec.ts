import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Locator, type Page } from "@playwright/test";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
  type Locale,
  type Theme,
} from "./support/browserChecks.ts";
import {
  DETAILS,
  installPlaceApi,
  json,
  PLACES,
  problem,
  searchReply,
  TILE_HOST,
} from "./support/placeApi.ts";

// These journeys run against contract-shaped details generated from the
// FEAT-002 display fixtures and served in the browser. Media and map tiles are
// served by the suite too, so nothing here calls the backend, the media
// service or the tile service, and none of it establishes real integration.

const summary = (id: string) => {
  const place = PLACES.find((candidate) => candidate.id === id);
  if (!place) throw new Error(`No summary for ${id}`);
  return place;
};
const card = (page: Page, id: string) =>
  page.locator(`a[href="/places/${id}"]`);
const cards = (page: Page) => page.locator('a[href^="/places/"]');
const text = (value: unknown) => String(value);
/** The default image is bundled, so it is a data URI, never a media URL. */
const DEFAULT_IMAGE = /^data:image\/svg\+xml.*TripMind/;

const heading = (page: Page, name?: string | RegExp) =>
  page.getByRole("heading", { level: 1, name });
const gallery = (page: Page) =>
  page.getByRole("region", { name: /^(Photos|Hình ảnh)$/ });
const section = (page: Page, name: string) =>
  page.getByRole("region", { name, exact: true });

async function openDetails(
  page: Page,
  id: string,
  { locale = "en" as Locale, theme = "light" as Theme } = {},
) {
  await setPreferences(page, locale, theme);
  await page.goto(`/places/${id}`);
}

async function useApi(
  page: Page,
  options?: Parameters<typeof installPlaceApi>[1],
) {
  return installPlaceApi(page, options);
}

/** Waits until every image of a locator has finished loading successfully. */
async function expectImagesLoaded(images: Locator) {
  await expect
    .poll(() =>
      images.evaluateAll((elements) =>
        elements.every(
          (element) =>
            (element as HTMLImageElement).complete &&
            (element as HTMLImageElement).naturalWidth > 0,
        ),
      ),
    )
    .toBe(true);
}

test.describe("place facts", () => {
  test("opens p002 from a Discover card without sign-in and shows its checked facts", async ({
    page,
  }) => {
    const p002 = DETAILS.p002;
    await setPreferences(page, "en", "light");
    const api = await useApi(page);
    api.onSearch(() => searchReply([summary("p002")], null));

    await page.goto("/places");
    await card(page, "p002").click();

    await expect(page).toHaveURL(/\/places\/p002$/);
    await expect(heading(page, text(p002.nameEn))).toBeFocused();
    await expect(page.getByText(text(p002.nameVi))).toBeVisible();
    await expect(page.getByText("Museums", { exact: true })).toBeVisible();
    await expect(page.getByText("Quận 1", { exact: true })).toBeVisible();
    await expect(page.getByText("Level 2 of 4")).toBeAttached();
    await expect(page.getByText(text(p002.description))).toBeVisible();
    await expect(page.getByText(text(p002.address))).toBeVisible();
    await expect(
      section(page, "Prices").getByText("₫60,000", { exact: true }).first(),
    ).toBeVisible();

    const hours = section(page, "Opening hours");
    await expect(hours.getByRole("row", { name: /Monday/ })).toContainText(
      "Closed",
    );
    await expect(hours.getByRole("row", { name: /Tuesday/ })).toContainText(
      "08:00–11:30, 13:00–17:00",
    );
    await expect(
      hours.getByText("Gaps between periods are breaks."),
    ).toBeVisible();
    await expect(hours.getByText(text(p002.openingHoursNote))).toBeVisible();

    const sources = section(page, "Sources");
    await expect(sources.getByRole("link")).toHaveCount(3);
    await expect(sources.getByText("November 24, 2026")).toBeVisible();

    expect(api.authorizationHeaders.every((value) => value === undefined)).toBe(
      true,
    );
    expect(api.unservedExternalRequests).toEqual([]);
  });

  test("shows both attributed photos in order and the OpenStreetMap attribution on the map", async ({
    page,
  }) => {
    const api = await useApi(page);
    await openDetails(page, "p002");
    await expect(heading(page)).toBeFocused();

    const photos = gallery(page);
    const figures = photos.getByRole("figure");
    await expect(figures).toHaveCount(1);
    await expect(figures.nth(0).locator("img")).toHaveAttribute(
      "src",
      /\/images\/p002\/1\.jpg$/,
    );
    await expect(figures.nth(0)).toContainText("Photo by Nguyễn Thanh Quang");
    await expect(
      figures.nth(0).getByRole("link", { name: "CC BY-SA 3.0" }),
    ).toBeVisible();
    await photos.getByRole("button", { name: /2\/2/ }).click();
    await expect(figures.nth(0).locator("img")).toHaveAttribute(
      "src",
      /\/images\/p002\/2\.jpg$/,
    );
    await expect(figures.nth(0)).toContainText("Photo by Daderot");
    await expect(
      figures.nth(0).getByRole("link", { name: "CC0 1.0" }),
    ).toBeVisible();
    await expect(photos.getByRole("link", { name: "Source page" })).toHaveCount(
      1,
    );
    await expectImagesLoaded(photos.locator("img"));

    const map = page.getByRole("group", {
      name: `Map of ${text(DETAILS.p002.nameEn)}`,
    });
    await expect(map).toBeVisible();
    await expect(
      map.locator(
        '.leaflet-control-attribution a[href="https://www.openstreetmap.org/copyright"]',
      ),
    ).toBeVisible();
    await expect(map.locator("img.leaflet-tile").first()).toBeVisible();
    await expectImagesLoaded(map.locator("img.leaflet-tile"));
    await expect(
      page.getByRole("link", { name: /^Open in OpenStreetMap/ }),
    ).toHaveAttribute("href", /mlat=10\.78484&mlon=106\.70759/);
    expect(api.unservedExternalRequests).toEqual([]);
  });

  test("shows the Vietnamese name in English when a place has no English name", async ({
    page,
  }) => {
    await useApi(page);
    await openDetails(page, "p109");

    await expect(heading(page, text(DETAILS.p109.nameVi))).toBeFocused();
    await expect(page.getByText("Street food", { exact: true })).toBeVisible();
    await expect(
      page.getByText(text(DETAILS.p109.nameVi), { exact: true }),
    ).toHaveCount(1);
  });

  test("marks a street-precision location as approximate and a poi location not", async ({
    page,
  }) => {
    await useApi(page);

    await openDetails(page, "p054");
    await expect(heading(page)).toBeFocused();
    await expect(page.locator("path.place-map-ring")).toHaveCount(1);
    await expect(
      page.getByText("Approximate location based on the street."),
    ).toBeVisible();

    await openDetails(page, "p900");
    await expect(heading(page, "Sample Fine Arts Museum")).toBeFocused();
    await expect(page.locator("path.place-map-ring")).toHaveCount(0);
    await expect(
      page.getByText("Approximate location based on the street."),
    ).toHaveCount(0);
  });

  test("lists the priced options of the response and marks an unresolved one", async ({
    page,
  }) => {
    await useApi(page);

    await openDetails(page, "p900");
    await expect(heading(page)).toBeFocused();
    const options = page.getByRole("list", {
      name: "Tickets, items and services",
    });
    await expect(options.getByRole("listitem")).toHaveCount(3);
    const unresolved = options
      .getByRole("listitem")
      .filter({ hasText: "Phí chụp ảnh chuyên nghiệp" });
    await expect(unresolved).toContainText("Not available for planning");
    await expect(unresolved).toContainText("₫100,000");
    await expect(
      options
        .getByRole("listitem")
        .filter({ hasText: "Vé tham quan người lớn" }),
    ).not.toContainText("Not available for planning");
    await expect(page.getByText("Cà phê sữa đá")).toHaveCount(0);

    await openDetails(page, "p901");
    await expect(heading(page)).toBeFocused();
    await expect(page.getByText("Cà phê sữa đá")).toBeVisible();
    await expect(page.getByText("Free", { exact: true }).first()).toBeVisible();
  });
});

test.describe("images", () => {
  test("shows the default image without attribution on the card and on the details of p019", async ({
    page,
  }) => {
    await setPreferences(page, "en", "light");
    const api = await useApi(page);
    api.onSearch(() => searchReply([summary("p019")], null));

    await page.goto("/places");
    await expect(card(page, "p019")).toBeVisible();
    await expect(
      page.locator("li", { has: card(page, "p019") }).locator("img"),
    ).toHaveAttribute("src", DEFAULT_IMAGE);

    await card(page, "p019").click();
    await expect(heading(page)).toBeFocused();
    const photos = gallery(page);
    await expect(photos.locator("img")).toHaveAttribute("src", DEFAULT_IMAGE);
    await expect(photos.getByText("No approved photo yet")).toBeVisible();
    await expect(photos.getByText(/Photo by/)).toHaveCount(0);
    await expect(photos.getByRole("link")).toHaveCount(0);
  });

  test("replaces a failed image with the default image and keeps the page usable", async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on("pageerror", (error) => errors.push(String(error)));
    const requested: string[] = [];
    page.on("request", (request) => {
      if (request.url().includes("/images/p002/1.jpg"))
        requested.push(request.url());
    });
    await useApi(page, { failingImageUrls: ["/images/p002/1.jpg"] });

    await openDetails(page, "p002");
    await expect(heading(page)).toBeFocused();
    const figures = gallery(page).getByRole("figure");

    await expect(figures.nth(0).locator("img")).toHaveAttribute(
      "src",
      DEFAULT_IMAGE,
    );
    await expect(figures.nth(0)).toContainText("No approved photo yet");
    await expect(figures.nth(0)).not.toContainText("Nguyễn Thanh Quang");
    await expect(figures.nth(0).getByRole("link")).toHaveCount(0);
    await gallery(page).getByRole("button", { name: /2\/2/ }).click();
    await expect(figures.nth(0).locator("img")).toHaveAttribute(
      "src",
      /\/images\/p002\/2\.jpg$/,
    );
    await expect(figures.nth(0)).toContainText("Photo by Daderot");

    await expect(
      section(page, "Opening hours").getByRole("row", { name: /Tuesday/ }),
    ).toBeVisible();
    await expect(
      page.getByRole("list", { name: "Tickets, items and services" }),
    ).toBeVisible();
    const zoomIn = page.getByRole("button", { name: "Zoom in" });
    await zoomIn.click();
    await expect(zoomIn).toBeEnabled();
    await expect(
      page.getByRole("link", { name: /^Open in OpenStreetMap/ }),
    ).toBeEnabled();
    expect(requested).toHaveLength(1);
    expect(errors).toEqual([]);
  });
});

test.describe("states and return", () => {
  test("shows Not Found for p999 with a link back to Discover", async ({
    page,
  }) => {
    const api = await useApi(page);
    await openDetails(page, "p999");

    await expect(heading(page, "Place not found")).toBeFocused();
    await expect(page).toHaveTitle("Place not found · TripMind");
    const link = page.getByRole("link", { name: "Back to Discover" });
    await expect(link).toHaveAttribute("href", "/places");
    expect(new Set(api.detailRequests)).toEqual(new Set(["/places/p999"]));

    await link.click();
    await expect(page).toHaveURL(/\/places$/);
    await expect(heading(page, "Discover places")).toBeFocused();
  });

  test("requests an ID containing a slash encoded and shows Not Found", async ({
    page,
  }) => {
    const api = await useApi(page);
    await openDetails(page, "a%2Fb");

    await expect(heading(page, "Place not found")).toBeFocused();
    expect(new Set(api.detailRequests)).toEqual(new Set(["/places/a%2Fb"]));
  });

  for (const [status, slug, title] of [
    [503, "places-unavailable", "Places are temporarily unavailable"],
    [500, "internal-error", "Place could not be loaded"],
  ] as const) {
    test(`recovers from a ${status} with Try again`, async ({ page }) => {
      const api = await useApi(page);
      let failing = true;
      api.onDetails((id) =>
        failing ? problem(status, slug) : json(DETAILS[id]),
      );
      await openDetails(page, "p002");

      await expect(heading(page, title)).toBeFocused();
      await expect(
        page.getByRole("heading", { name: "Place not found" }),
      ).toHaveCount(0);
      failing = false;
      await page.getByRole("button", { name: "Try again" }).click();

      await expect(heading(page, text(DETAILS.p002.nameEn))).toBeFocused();
      expect(api.detailRequests.length).toBeGreaterThanOrEqual(2);
    });
  }

  for (const [status, slug, title] of [
    [404, "place-not-found", "Place not found"],
    [503, "places-unavailable", "Places are temporarily unavailable"],
  ] as const) {
    test(`shows ${title} when a place that was shown answers ${status} on the next read`, async ({
      page,
    }) => {
      const api = await useApi(page);
      await openDetails(page, "p002");
      await expect(heading(page, text(DETAILS.p002.nameEn))).toBeFocused();
      await page.getByRole("link", { name: "Back to results" }).click();
      await expect(card(page, "p002")).toBeVisible();

      // The place is no longer served. Its earlier read is still cached.
      api.onDetails(() => problem(status, slug));
      await card(page, "p002").click();

      await expect(heading(page, title)).toBeFocused();
      await expect(page).toHaveTitle(`${title} · TripMind`);
      await expect(page.getByText(text(DETAILS.p002.nameEn))).toHaveCount(0);
      await expect(page.getByText(text(DETAILS.p002.address))).toHaveCount(0);

      // Opening it again does not bring the earlier facts back.
      await page.goBack();
      await expect(card(page, "p002")).toBeVisible();
      await card(page, "p002").click();
      await expect(heading(page, title)).toBeVisible();
      await expect(page.getByText(text(DETAILS.p002.nameEn))).toHaveCount(0);
    });
  }

  test("returns to the same results without a new search and focuses the opened card", async ({
    page,
  }) => {
    await setPreferences(page, "en", "light");
    const api = await useApi(page);
    api.onDetails((id) => {
      const place = summary(id);
      return json({
        ...DETAILS.p002,
        id,
        nameVi: place.nameVi,
        nameEn: place.nameEn,
      });
    });

    await page.goto("/places?q=bao&district=Qu%E1%BA%ADn+1");
    await expect(heading(page, "Discover places")).toBeFocused();
    await expect(cards(page)).toHaveCount(20);
    await page.getByRole("button", { name: "Show more" }).click();
    await expect(cards(page)).toHaveCount(40);
    await page.getByRole("button", { name: "Show more" }).click();
    await expect(cards(page)).toHaveCount(60);
    // The development server repeats a first request under React StrictMode,
    // so the suite compares counts before and after instead of fixing a number.
    const searchesBeforeOpening = api.searches.length;

    const opened = cards(page).nth(44);
    const href = await opened.getAttribute("href");
    const id = text(href).split("/").pop()!;
    await opened.click();
    await expect(
      heading(page, text(summary(id).nameEn ?? summary(id).nameVi)),
    ).toBeFocused();
    await page.getByRole("link", { name: "Back to results" }).click();

    await expect(page).toHaveURL(/\/places\?q=bao&district=Qu%E1%BA%ADn\+1$/);
    await expect(cards(page)).toHaveCount(60);
    await expect(card(page, id)).toBeFocused();
    expect(api.searches).toHaveLength(searchesBeforeOpening);
  });

  test("sends Back to results to /places when the place is opened directly", async ({
    page,
  }) => {
    await useApi(page);
    await openDetails(page, "p002");
    await expect(heading(page)).toBeFocused();

    await page.getByRole("link", { name: "Back to results" }).click();

    await expect(page).toHaveURL(/\/places$/);
    await expect(heading(page, "Discover places")).toBeFocused();
  });
});

test.describe("map controls", () => {
  const mapOf = (page: Page) =>
    page.getByRole("group", { name: /^(Map of|Bản đồ vị trí) / });

  async function expectTarget(control: Locator, label: string) {
    await expect(control, label).toBeVisible();
    const box = await control.boundingBox();
    expect(box, label).not.toBeNull();
    expect(box!.width, `${label} width`).toBeGreaterThanOrEqual(44);
    expect(box!.height, `${label} height`).toBeGreaterThanOrEqual(44);
  }

  async function expectUsableControls(page: Page, locale: Locale) {
    const api = await useApi(page);
    await openDetails(page, "p002", { locale });
    const map = mapOf(page);
    await expect(map).toBeVisible();
    await expectImagesLoaded(map.locator("img.leaflet-tile"));

    const zoomIn = map.locator("a.leaflet-control-zoom-in");
    const zoomOut = map.locator("a.leaflet-control-zoom-out");
    await expectTarget(zoomIn, "zoom in");
    await expectTarget(zoomOut, "zoom out");
    await expectTarget(
      page.getByRole("link", {
        name: /^(Open in OpenStreetMap|Mở trong OpenStreetMap)/,
      }),
      "Open in OpenStreetMap",
    );

    // The zoom buttons stay clear of the attribution.
    const attribution = await map
      .locator(".leaflet-control-attribution")
      .boundingBox();
    for (const control of [zoomIn, zoomOut]) {
      const box = await control.boundingBox();
      const overlaps =
        box!.x < attribution!.x + attribution!.width &&
        box!.x + box!.width > attribution!.x &&
        box!.y < attribution!.y + attribution!.height &&
        box!.y + box!.height > attribution!.y;
      expect(overlaps).toBe(false);
    }

    // A zoom button still zooms: the tiles of the next level are requested.
    const zoomOf = () =>
      map
        .locator("img.leaflet-tile")
        .first()
        .getAttribute("src")
        .then((src) => Number(new URL(text(src)).pathname.split("/")[1]));
    const before = await zoomOf();
    await zoomIn.click();
    await expect.poll(zoomOf).toBe(before + 1);
    await zoomOut.click();
    await expect.poll(zoomOf).toBe(before);
    expect(api.unservedExternalRequests).toEqual([]);
  }

  for (const locale of ["en", "vi"] as const) {
    test(`sizes the zoom buttons and the OpenStreetMap link to 44 by 44 px in ${locale}`, async ({
      page,
    }) => {
      await expectUsableControls(page, locale);
    });
  }

  test("names no control of the map in English in the Vietnamese interface", async ({
    page,
  }) => {
    await useApi(page);
    await openDetails(page, "p002", { locale: "vi" });
    const map = mapOf(page);
    await expect(map).toBeVisible();
    await expect(map).toHaveAttribute(
      "aria-label",
      `Bản đồ vị trí ${text(DETAILS.p002.nameVi)}`,
    );

    await expect(map.getByRole("button", { name: "Phóng to" })).toBeVisible();
    await expect(map.getByRole("button", { name: "Thu nhỏ" })).toBeVisible();
    const named = await map
      .locator("[title], [aria-label]")
      .evaluateAll((elements) =>
        elements.flatMap((element) => [
          element.getAttribute("title"),
          element.getAttribute("aria-label"),
        ]),
      );
    const english = /zoom|javascript library|interactive maps/i;
    expect(named.filter((value) => value && english.test(value))).toEqual([]);
    expect(await map.ariaSnapshot()).not.toMatch(english);
  });

  test.describe("with touch at 390 px", () => {
    test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

    test("sizes the zoom buttons and the OpenStreetMap link to 44 by 44 px", async ({
      page,
    }) => {
      await expectUsableControls(page, "en");
      await expectNoOverflow(page);
    });
  });
});

test.describe("map attribution links", () => {
  const AXE_TAGS = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
  const mapOf = (page: Page) =>
    page.getByRole("group", { name: /^(Map of|Bản đồ vị trí) / });

  /** The underline of a link: it must not depend on perceiving colour. */
  const underlined = (link: Locator) =>
    link.evaluate((element) =>
      getComputedStyle(element).textDecorationLine.includes("underline"),
    );

  for (const id of ["p002", "p054"]) {
    for (const locale of ["vi", "en"] as const) {
      for (const theme of ["light", "dark"] as const) {
        for (const tiles of ["held back", "loaded"] as const) {
          test(`underlines the attribution links of ${id} in ${locale} with the ${theme} theme while tiles are ${tiles}`, async ({
            page,
          }) => {
            await useApi(page);
            if (tiles === "held back") {
              // Never answered, so no tile loads while the page is analysed.
              await page.route(`${TILE_HOST}/**`, () => {});
            }
            await openDetails(page, id, { locale, theme });
            const map = mapOf(page);
            await expect(map).toBeVisible();
            if (tiles === "loaded") {
              await expectImagesLoaded(map.locator("img.leaflet-tile"));
            }

            const links = map.locator(".leaflet-control-attribution a");
            await expect(links).toHaveCount(2);
            const results = await new AxeBuilder({ page })
              .withTags(AXE_TAGS)
              .analyze();
            const rule = "link-in-text-block";
            expect(
              results.violations.filter((entry) => entry.id === rule),
            ).toEqual([]);
            expect(
              results.incomplete.filter((entry) => entry.id === rule),
            ).toEqual([]);

            for (const index of [0, 1]) {
              const link = links.nth(index);
              expect(await underlined(link), `link ${index}`).toBe(true);
              await link.focus();
              await expect(link).toBeFocused();
              expect(await underlined(link), `focused link ${index}`).toBe(
                true,
              );
            }
          });
        }
      }
    }
  }

  test("keeps the attribution wording, targets and title of the links", async ({
    page,
  }) => {
    await useApi(page);
    await openDetails(page, "p002");
    const attribution = mapOf(page).locator(".leaflet-control-attribution");
    await expect(attribution).toContainText("© OpenStreetMap contributors");
    await expect(
      attribution.getByRole("link", { name: "OpenStreetMap" }),
    ).toHaveAttribute("href", "https://www.openstreetmap.org/copyright");
    await expect(
      attribution.getByRole("link", { name: "Leaflet" }),
    ).toHaveAttribute("title", "A JavaScript library for interactive maps");
  });
});

test.describe("map loaded on demand", () => {
  const MAP_CODE = /PlaceMap|leaflet/i;
  const mapOf = (page: Page) => page.getByRole("group", { name: /^Map of / });

  function recordRequests(page: Page) {
    const urls: string[] = [];
    page.on("request", (request) => urls.push(request.url()));
    return () => urls.filter((url) => MAP_CODE.test(url));
  }

  for (const path of ["/places", "/signin"]) {
    test(`requests no map module or stylesheet on ${path}`, async ({
      page,
    }) => {
      await useApi(page);
      const mapRequests = recordRequests(page);
      await setPreferences(page, "en", "light");

      await page.goto(path);
      await page.waitForLoadState("networkidle");

      expect(mapRequests()).toEqual([]);
    });
  }

  test("requests the map module and stylesheet when a place is opened", async ({
    page,
  }) => {
    await useApi(page);
    const mapRequests = recordRequests(page);
    await openDetails(page, "p002");

    await expect(mapOf(page)).toBeVisible();
    const requested = mapRequests();
    expect(requested.some((url) => /PlaceMap/.test(url))).toBe(true);
    expect(requested.some((url) => /leaflet.*\.css/i.test(url))).toBe(true);
    await expectImagesLoaded(mapOf(page).locator("img.leaflet-tile"));
  });

  test("shows the text equivalent at once and does not shift when the map appears", async ({
    page,
  }) => {
    await useApi(page);
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route(/PlaceMap\.tsx/, async (route) => {
      await held;
      await route.continue();
    });
    await openDetails(page, "p002");

    const address = page.getByText(text(DETAILS.p002.address));
    const link = page.getByRole("link", { name: /^Open in OpenStreetMap/ });
    await expect(address).toBeVisible();
    await expect(link).toBeVisible();
    const placeholder = page
      .getByRole("region", { name: "Location" })
      .getByRole("status");
    await expect(placeholder).toHaveText("Loading map…");
    expect((await placeholder.boundingBox())!.height).toBe(256);
    const before = [await address.boundingBox(), await link.boundingBox()];

    release();

    await expect(mapOf(page)).toBeVisible();
    await expect(placeholder).toHaveCount(0);
    expect((await mapOf(page).boundingBox())!.height).toBe(256);
    expect([await address.boundingBox(), await link.boundingBox()]).toEqual(
      before,
    );
    await expect(heading(page, text(DETAILS.p002.nameEn))).toBeFocused();
  });

  test("keeps a usable page with a notice when the map code cannot be loaded", async ({
    page,
  }) => {
    await useApi(page);
    await page.route(/PlaceMap\.tsx/, (route) => route.abort());
    await openDetails(page, "p002");

    await expect(page.getByText("The map could not be loaded.")).toBeVisible();
    await expect(page.getByText(text(DETAILS.p002.address))).toBeVisible();
    await expect(
      page.getByRole("link", { name: /^Open in OpenStreetMap/ }),
    ).toBeVisible();
    await expect(mapOf(page)).toHaveCount(0);

    await page.getByRole("link", { name: "Back to results" }).click();
    await expect(page).toHaveURL(/\/places$/);
    await expect(heading(page, "Discover places")).toBeFocused();
  });

  test("mounts the map with Try again after a failed load, and keeps the notice when the retry fails", async ({
    page,
  }) => {
    await useApi(page);
    let available = false;
    await page.route(/PlaceMap\.tsx/, (route) =>
      available ? route.continue() : route.abort(),
    );
    await openDetails(page, "p002");

    const unavailable = page.getByText("The map could not be loaded.");
    await expect(unavailable).toBeVisible();
    const retry = page
      .getByRole("region", { name: "Location" })
      .getByRole("button", { name: "Try again" });
    await retry.click();
    // The retry fails too: the notice and the text equivalent stay.
    await expect(unavailable).toBeVisible();
    await expect(page.getByText(text(DETAILS.p002.address))).toBeVisible();
    await expect(mapOf(page)).toHaveCount(0);

    available = true;
    await retry.click();

    await expect(mapOf(page)).toBeVisible();
    await expect(
      mapOf(page).locator(
        '.leaflet-control-attribution a[href="https://www.openstreetmap.org/copyright"]',
      ),
    ).toBeVisible();
    await expectImagesLoaded(mapOf(page).locator("img.leaflet-tile"));
    await expect(unavailable).toHaveCount(0);
    await expect(retry).toHaveCount(0);
  });

  test("mounts the map when a place is opened again after a failed load", async ({
    page,
  }) => {
    const api = await useApi(page);
    api.onSearch(() => searchReply([summary("p002")], null));
    let available = false;
    await page.route(/PlaceMap\.tsx/, (route) =>
      available ? route.continue() : route.abort(),
    );
    await setPreferences(page, "vi", "light");
    await page.goto("/places");
    await card(page, "p002").click();
    await expect(page.getByText("Không tải được bản đồ.")).toBeVisible();
    await expect(page.getByRole("button", { name: "Thử lại" })).toBeVisible();

    available = true;
    await page.getByRole("link", { name: /Quay lại/ }).click();
    await card(page, "p002").click();

    await expect(
      page.getByRole("group", { name: /^Bản đồ vị trí / }),
    ).toBeVisible();
    await expect(page.getByText("Không tải được bản đồ.")).toHaveCount(0);
  });
});

test.describe("details page code that cannot be loaded", () => {
  const CODE = /PlaceDetailsPage\.tsx/;
  const notice = (page: Page) =>
    page.getByRole("alert").filter({ hasText: "while loading this place" });

  test("keeps the shell and offers a reload and a link to Discover, then brings p002 back", async ({
    page,
  }) => {
    const api = await useApi(page);
    api.onSearch(() => searchReply([summary("p002")], null));
    let available = false;
    await page.route(CODE, (route) =>
      available ? route.continue() : route.abort(),
    );
    await setPreferences(page, "en", "light");
    await page.goto("/places");
    await card(page, "p002").click();

    await expect(page).toHaveURL(/\/places\/p002$/);
    await expect(notice(page)).toBeVisible();
    await expect(heading(page, "Place could not be loaded")).toBeFocused();
    await expect(page.getByRole("banner")).toBeVisible();
    await expect(page.getByRole("navigation").first()).toBeVisible();
    expect(await page.locator("#root").innerHTML()).not.toBe("");
    await expect(
      page.getByRole("link", { name: "Back to Discover" }),
    ).toHaveAttribute("href", "/places");

    // A reload that fails again keeps the notice.
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(notice(page)).toBeVisible();
    await expect(heading(page, "Place could not be loaded")).toBeFocused();

    available = true;
    await page.getByRole("button", { name: "Try again" }).click();

    await expect(heading(page, text(DETAILS.p002.nameEn))).toBeFocused();
    await expect(notice(page)).toHaveCount(0);
    await expect(page.getByRole("banner")).toBeVisible();
  });

  test("opens Discover with the link of the notice in Vietnamese", async ({
    page,
  }) => {
    await useApi(page);
    await page.route(CODE, (route) => route.abort());
    await openDetails(page, "p002", { locale: "vi" });

    await expect(
      page.getByRole("alert").filter({ hasText: "khi tải địa điểm" }),
    ).toBeVisible();
    await expect(page.getByRole("button", { name: "Thử lại" })).toBeVisible();
    await page.getByRole("link", { name: "Về trang khám phá" }).click();

    await expect(page).toHaveURL(/\/places$/);
    await expect(heading(page, "Khám phá địa điểm")).toBeFocused();
  });
});

// `map` marks the screens that show a map, which the checks wait for.
const SCREENS = [
  { name: "p002", id: "p002", map: true },
  { name: "p054", id: "p054", map: true },
  { name: "p900", id: "p900", map: true },
  { name: "p019", id: "p019", map: true },
  { name: "Not Found", id: "p999", map: false },
  { name: "the unavailable notice", id: "p002", map: false, unavailable: true },
  { name: "the page-load notice", id: "p002", map: false, codeFails: true },
] as const;

async function openScreen(
  page: Page,
  screen: (typeof SCREENS)[number],
  preferences?: { locale?: Locale; theme?: Theme },
) {
  const api = await useApi(page);
  if ("unavailable" in screen) {
    api.onDetails(() => problem(503, "places-unavailable"));
  }
  if ("codeFails" in screen) {
    await page.route(/PlaceDetailsPage\.tsx/, (route) => route.abort());
  }
  await openDetails(page, screen.id, preferences);
  await expect(heading(page)).toBeFocused();
  if (screen.map) {
    // The map code loads on demand, so the page is not finished until the map
    // and its first tiles are mounted.
    const map = page.getByRole("group", { name: /^(Map of|Bản đồ vị trí) / });
    await expect(map).toBeVisible();
    await expect(map.locator("img.leaflet-tile").first()).toBeAttached();
  }
  // Photos, marker and tiles have loaded, so the checks see the finished page.
  const images = page.locator("main img");
  if ((await images.count()) > 0) await expectImagesLoaded(images);
  if (screen.map) {
    // The activity card appears only after the session restore settles. Wait
    // for it so layout checks always measure the final signed-out page rather
    // than the transient restoring state.
    await expect(
      page.getByRole("button", { name: /Want to go|Muốn đi/ }),
    ).toBeVisible();
  }
}

test.describe("screen checks and the map", () => {
  const MAP_NAME = /^(Map of|Bản đồ vị trí) /;
  const screenNamed = (name: string) => {
    const found = SCREENS.find((screen) => screen.name === name);
    if (!found) throw new Error(`No screen named ${name}`);
    return found;
  };

  for (const name of ["p002", "p054"]) {
    test(`starts the checks of ${name} only after the map and its tiles are mounted`, async ({
      page,
    }) => {
      // The map code arrives two seconds late, so a page analysed too early
      // would have no map and no tiles.
      await page.route(/PlaceMap\.tsx/, async (route) => {
        await new Promise((resolve) => setTimeout(resolve, 2000));
        await route.continue();
      });

      await openScreen(page, screenNamed(name));

      // Nothing is awaited from here on: the helper has already waited.
      const map = page.getByRole("group", { name: MAP_NAME });
      expect(await map.isVisible()).toBe(true);
      const tiles = map.locator("img.leaflet-tile");
      expect(await tiles.count()).toBeGreaterThan(0);
      expect(
        await tiles.evaluateAll((elements) =>
          elements.every(
            (element) =>
              (element as HTMLImageElement).complete &&
              (element as HTMLImageElement).naturalWidth > 0,
          ),
        ),
      ).toBe(true);
    });
  }

  for (const name of ["Not Found", "the unavailable notice"]) {
    test(`does not wait for a map on ${name}`, async ({ page }) => {
      const requested: string[] = [];
      page.on("request", (request) => requested.push(request.url()));

      await openScreen(page, screenNamed(name));

      expect(await page.getByRole("group", { name: MAP_NAME }).count()).toBe(0);
      expect(requested.filter((url) => /PlaceMap/.test(url))).toEqual([]);
    });
  }
});

for (const screen of SCREENS) {
  for (const locale of ["vi", "en"] as const) {
    for (const theme of ["light", "dark"] as const) {
      test(`passes axe on ${screen.name} in ${locale} with the ${theme} theme`, async ({
        page,
      }) => {
        await page.setViewportSize({ width: 1280, height: 900 });
        await openScreen(page, screen, { locale, theme });

        await expectNoSeriousViolations(page);
      });
    }
  }

  test(`has no horizontal overflow on ${screen.name} at the Test Strategy widths`, async ({
    page,
  }) => {
    await openScreen(page, screen);

    for (const width of [320, 390, 768, 1024, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
    }
  });

  test(`has no horizontal overflow on ${screen.name} at 320 px with text enlarged to 200%`, async ({
    page,
  }) => {
    await page.setViewportSize({ width: 320, height: 800 });
    await openScreen(page, screen);
    await page.addStyleTag({ content: "html { font-size: 200%; }" });

    await expectNoOverflow(page);
  });
}

test("stacks the side column after the main column below 900 px", async ({
  page,
}) => {
  await useApi(page);
  await openDetails(page, "p002");
  await expect(heading(page)).toBeFocused();
  const main = gallery(page);
  const side = page.locator("main aside");

  await page.setViewportSize({ width: 899, height: 900 });
  const mainBelow = (await main.boundingBox())!;
  const sideBelow = (await side.boundingBox())!;
  expect(sideBelow.y).toBeGreaterThanOrEqual(mainBelow.y + mainBelow.height);

  await page.setViewportSize({ width: 900, height: 900 });
  const mainBeside = (await main.boundingBox())!;
  const sideBeside = (await side.boundingBox())!;
  expect(sideBeside.x).toBeGreaterThanOrEqual(mainBeside.x + mainBeside.width);
  expect(sideBeside.y).toBeLessThan(mainBeside.y + mainBeside.height);
});
