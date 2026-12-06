import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import {
  installPlaceApi,
  pageOf,
  PLACES,
  problem,
  searchReply,
  type PlaceApi,
} from "./support/placeApi.ts";

// These journeys run against contract-shaped responses served in the browser.
// They do not call the backend and do not establish real integration.

const LABELS = {
  vi: {
    heading: "Khám phá địa điểm",
    search: "Tìm",
    filters: "Bộ lọc",
    loadMore: "Xem thêm",
    start: "Tải lại từ đầu",
    retry: "Thử lại",
    allShown: "Đã hiển thị tất cả địa điểm phù hợp.",
    noMatch: "Không có địa điểm phù hợp",
    stale: "Danh sách địa điểm vừa được cập nhật",
    unavailable: "Tạm thời chưa xem được địa điểm",
    error: "Không tải được địa điểm",
    apply: "Áp dụng",
    clear: "Xóa bộ lọc",
    skip: "Đến nội dung chính",
    anyDay: "Bất kỳ",
    time: "Giờ",
    museums: "Bảo tàng",
    dialog: "Lọc địa điểm",
    days: [
      "Thứ Hai",
      "Thứ Ba",
      "Thứ Tư",
      "Thứ Năm",
      "Thứ Sáu",
      "Thứ Bảy",
      "Chủ Nhật",
    ],
  },
  en: {
    heading: "Discover places",
    search: "Search",
    filters: "Filters",
    loadMore: "Show more",
    start: "Start again",
    retry: "Try again",
    allShown: "All matching places are shown.",
    noMatch: "No matching places",
    stale: "The place list has just been updated",
    unavailable: "Places are temporarily unavailable",
    error: "Places could not be loaded",
    apply: "Apply",
    clear: "Clear filters",
    skip: "Skip to main content",
    anyDay: "Any day",
    time: "Time",
    museums: "Museums",
    dialog: "Filter places",
    days: [
      "Monday",
      "Tuesday",
      "Wednesday",
      "Thursday",
      "Friday",
      "Saturday",
      "Sunday",
    ],
  },
} as const;
type Locale = keyof typeof LABELS;

const card = (page: Page, id: string) =>
  page.locator(`a[href="/places/${id}"]`);
const cards = (page: Page) => page.locator('a[href^="/places/"]');
const weekdayTrigger = (page: Page) =>
  page.getByRole("combobox", { name: /^(Thứ|Day)/ });
const priceChip = (page: Page, level: number) =>
  page.locator("label").filter({
    has: page.getByRole("checkbox", {
      name: new RegExp(`${level} (trên|of) 4`),
    }),
  });

/** Query parameters as name to values, for comparing the outgoing request. */
function shape(params: URLSearchParams | undefined) {
  if (!params) return undefined;
  return Object.fromEntries(
    [...new Set(params.keys())].map((key) => [key, params.getAll(key)]),
  );
}

const baseQuery = { lang: ["vi"], limit: ["20"] };

async function setPreferences(page: Page, locale: Locale, theme: string) {
  await page.addInitScript(
    ([nextLocale, nextTheme]) => {
      window.localStorage.setItem("tripmind-locale", nextLocale);
      window.localStorage.setItem("tripmind-theme", nextTheme);
    },
    [locale, theme],
  );
}

async function openDiscover(
  page: Page,
  path = "/places",
  locale: Locale = "vi",
) {
  await page.goto(path);
  await expect(
    page.getByRole("heading", { level: 1, name: LABELS[locale].heading }),
  ).toBeFocused();
  // Wait until a result, an empty state or a notice has replaced the loading state.
  await expect(
    page.getByText(/^(Đang tải địa điểm…|Loading places…)$/),
  ).toHaveCount(0);
  const collapsed = page.locator(
    'aside fieldset > legend > button[aria-expanded="false"]',
  );
  while ((await collapsed.count()) > 0) {
    await collapsed.first().click();
  }
}

/** Opens the weekday Select with the keyboard and moves to a day with arrow keys. */
async function pickWeekday(
  page: Page,
  from: number,
  to: number,
  locale: Locale = "vi",
) {
  const labels = [LABELS[locale].anyDay, ...LABELS[locale].days];
  await weekdayTrigger(page).focus();
  await page.keyboard.press("Enter");
  const option = (index: number) =>
    page.getByRole("option", { name: labels[index], exact: true });
  await expect(option(from)).toHaveAttribute("data-highlighted", "");
  for (let index = from; index !== to; index += Math.sign(to - from)) {
    await page.keyboard.press(to > from ? "ArrowDown" : "ArrowUp");
    await expect(option(index + Math.sign(to - from))).toHaveAttribute(
      "data-highlighted",
      "",
    );
  }
  await page.keyboard.press("Enter");
  await expect(page.getByRole("listbox")).toHaveCount(0);
}

async function expectNoOverflow(page: Page) {
  const overflow = await page.evaluate(
    () =>
      document.documentElement.scrollWidth >
      document.documentElement.clientWidth,
  );
  expect(overflow).toBe(false);
}

async function expectNoSeriousViolations(page: Page) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  expect(
    results.violations
      .filter(
        (violation) =>
          violation.impact === "critical" || violation.impact === "serious",
      )
      .map((violation) => ({
        id: violation.id,
        nodes: violation.nodes.map((node) => node.target),
      })),
  ).toEqual([]);
}

test.describe("browsing", () => {
  test("opens Discover from the header and pages through all 150 places", async ({
    page,
  }) => {
    await installPlaceApi(page);
    await page.goto("/");
    await expect(
      page.getByRole("heading", { level: 1, name: "Đăng nhập" }),
    ).toBeVisible();

    await page.getByRole("link", { name: "Khám phá" }).click();

    await expect(page).toHaveURL(/\/places$/);
    await expect(
      page.getByRole("heading", { level: 1, name: LABELS.vi.heading }),
    ).toBeFocused();
    await expect(page.getByRole("link", { name: "Khám phá" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    await expect(cards(page)).toHaveCount(20);
    await expect(page.getByText("Dữ liệu hcm-r1")).toBeVisible();
    await expect(card(page, PLACES[0].id)).toBeVisible();

    for (let shown = 20; shown < PLACES.length; shown += 20) {
      await page.getByRole("button", { name: LABELS.vi.loadMore }).click();
      await expect(card(page, PLACES[shown].id)).toBeFocused();
      await expect(cards(page)).toHaveCount(
        Math.min(shown + 20, PLACES.length),
      );
    }

    const hrefs = await cards(page).evaluateAll((links) =>
      links.map((link) => link.getAttribute("href")),
    );
    expect(hrefs).toEqual(PLACES.map((place) => `/places/${place.id}`));
    expect(new Set(hrefs).size).toBe(150);
    await expect(page.getByText(LABELS.vi.allShown)).toBeVisible();
    await expect(
      page.getByRole("button", { name: LABELS.vi.loadMore }),
    ).toHaveCount(0);
  });
});

test.describe("queries", () => {
  let api: PlaceApi;

  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    api = await installPlaceApi(page);
  });

  test("searches by keyword, shows no match, then browses a blank keyword with a type", async ({
    page,
  }) => {
    await openDiscover(page);
    const search = page.getByRole("searchbox");
    const submit = page.getByRole("button", {
      name: LABELS.vi.search,
      exact: true,
    });

    await search.fill("ben thanh");
    await submit.click();
    await expect
      .poll(() => shape(api.searches.at(-1)))
      .toEqual({ q: ["ben thanh"], ...baseQuery });
    await expect(page).toHaveURL(/\?q=ben\+thanh$/);

    await search.fill("!!!");
    await submit.click();
    await expect
      .poll(() => shape(api.searches.at(-1)))
      .toEqual({ q: ["!!!"], ...baseQuery });
    await expect(
      page.getByRole("heading", { name: LABELS.vi.noMatch }),
    ).toBeVisible();
    await expect(page.getByRole("alert")).toHaveCount(0);

    await page.getByRole("checkbox", { name: LABELS.vi.museums }).click();
    await expect
      .poll(() => shape(api.searches.at(-1)))
      .toEqual({
        q: ["!!!"],
        type: ["museum"],
        ...baseQuery,
      });

    await search.fill("   ");
    await submit.click();
    await expect
      .poll(() => shape(api.searches.at(-1)))
      .toEqual({ type: ["museum"], ...baseQuery });
    await expect(page).toHaveURL(/\?type=museum$/);
    await expect(cards(page).first()).toBeVisible();
  });

  test("sends repeated values with weekday and time together, and restores them from chips and a reload", async ({
    page,
  }) => {
    await openDiscover(page);

    await page.getByRole("checkbox", { name: LABELS.vi.museums }).click();
    await page.getByRole("checkbox", { name: "Quận 1", exact: true }).click();
    await priceChip(page, 1).click();
    await priceChip(page, 2).click();
    await pickWeekday(page, 0, 1);
    await page.getByLabel(LABELS.vi.time, { exact: true }).fill("10:00");
    await page.getByLabel(LABELS.vi.time, { exact: true }).press("Enter");

    const combined = {
      type: ["museum"],
      district: ["Quận 1"],
      priceLevel: ["1", "2"],
      weekday: ["mon"],
      time: ["10:00"],
      ...baseQuery,
    };
    await expect.poll(() => shape(api.searches.at(-1))).toEqual(combined);

    const chips = page
      .getByRole("list", { name: "Bộ lọc đang áp dụng" })
      .getByRole("listitem");
    await expect(chips).toHaveText([
      LABELS.vi.museums,
      "Quận 1",
      "Mức 1 trên 4",
      "Mức 2 trên 4",
      "Thứ Hai",
      "10:00",
    ]);

    await page.reload();
    const collapsedAfterReload = page.locator(
      'aside fieldset > legend > button[aria-expanded="false"]',
    );
    while ((await collapsedAfterReload.count()) > 0) {
      await collapsedAfterReload.first().click();
    }

    await expect(
      page.getByRole("checkbox", { name: LABELS.vi.museums }),
    ).toBeChecked();
    await expect(
      page.getByRole("checkbox", { name: "Quận 1", exact: true }),
    ).toBeChecked();
    await expect(priceChip(page, 1).getByRole("checkbox")).toBeChecked();
    await expect(priceChip(page, 2).getByRole("checkbox")).toBeChecked();
    await expect(weekdayTrigger(page)).toContainText("Thứ Hai");
    await expect(page.getByLabel(LABELS.vi.time, { exact: true })).toHaveValue(
      "10:00",
    );
    await expect(chips).toHaveCount(6);
    await expect.poll(() => shape(api.searches.at(-1))).toEqual(combined);

    await page.getByRole("button", { name: "Bỏ lọc Quận 1" }).click();
    await expect
      .poll(() => shape(api.searches.at(-1)))
      .toEqual({
        type: ["museum"],
        priceLevel: ["1", "2"],
        weekday: ["mon"],
        time: ["10:00"],
        ...baseQuery,
      });
    await expect(page).not.toHaveURL(/district/);
  });

  test("sends weekday alone, then time alone", async ({ page }) => {
    await openDiscover(page);

    await pickWeekday(page, 0, 1);
    await expect
      .poll(() => shape(api.searches.at(-1)))
      .toEqual({ weekday: ["mon"], ...baseQuery });

    await pickWeekday(page, 1, 0);
    await expect.poll(() => shape(api.searches.at(-1))).toEqual(baseQuery);

    await page.getByLabel(LABELS.vi.time, { exact: true }).fill("20:00");
    await page.getByLabel(LABELS.vi.time, { exact: true }).press("Enter");
    await expect
      .poll(() => shape(api.searches.at(-1)))
      .toEqual({ time: ["20:00"], ...baseQuery });
  });

  test("shows the no-match panel for a valid combination with an empty result", async ({
    page,
  }) => {
    api.onSearch((params) =>
      params.getAll("type").includes("nightlife") &&
      params.getAll("district").includes("Củ Chi")
        ? searchReply([], null)
        : pageOf(PLACES, params),
    );
    await openDiscover(page);

    // The Vietnamese label comes from the release, so select by type code.
    await page.locator('input[type="checkbox"][value="nightlife"]').click();
    await page.getByRole("checkbox", { name: "Củ Chi" }).click();

    await expect
      .poll(() => shape(api.searches.at(-1)))
      .toEqual({
        type: ["nightlife"],
        district: ["Củ Chi"],
        ...baseQuery,
      });
    const panel = page
      .getByRole("heading", { name: LABELS.vi.noMatch })
      .locator("..");
    await expect(panel).toBeVisible();
    await expect(page.getByRole("alert")).toHaveCount(0);

    await panel.getByRole("button", { name: LABELS.vi.clear }).click();
    await expect(cards(page).first()).toBeVisible();
    await expect.poll(() => shape(api.searches.at(-1))).toEqual(baseQuery);
  });
});

test.describe("recovery", () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
  });

  test("restarts on the new release after a stale continuation", async ({
    page,
  }) => {
    const api = await installPlaceApi(page);
    let staleSent = false;
    api.onSearch((params) => {
      if (params.get("cursor")) {
        staleSent = true;
        return problem(400, "stale-place-cursor");
      }
      return pageOf(PLACES, params, staleSent ? "hcm-r2" : "hcm-r1");
    });
    await openDiscover(page, "/places?q=cafe&type=museum");
    await expect(page.getByText("Dữ liệu hcm-r1")).toBeVisible();

    await page.getByRole("button", { name: LABELS.vi.loadMore }).click();

    const notice = page.getByRole("group", { name: LABELS.vi.stale });
    await expect(notice).toBeFocused();
    await expect(cards(page)).toHaveCount(20);
    await expect(
      page.getByRole("button", { name: LABELS.vi.loadMore }),
    ).toHaveCount(0);

    await notice.getByRole("button", { name: LABELS.vi.start }).click();

    await expect(page.getByText("Dữ liệu hcm-r2")).toBeVisible();
    await expect
      .poll(() => shape(api.searches.at(-1)))
      .toEqual({
        q: ["cafe"],
        type: ["museum"],
        ...baseQuery,
      });
    await expect(
      page.getByRole("group", { name: LABELS.vi.stale }),
    ).toHaveCount(0);
  });

  test("recovers from an unavailable first page with Try again", async ({
    page,
  }) => {
    const api = await installPlaceApi(page);
    let available = false;
    api.onSearch((params) =>
      available ? pageOf(PLACES, params) : problem(503, "places-unavailable"),
    );
    await page.goto("/places");

    const notice = page.getByRole("group", { name: LABELS.vi.unavailable });
    await expect(notice).toBeVisible();
    await expect(
      page.getByRole("heading", { name: LABELS.vi.noMatch }),
    ).toHaveCount(0);

    available = true;
    await notice.getByRole("button", { name: LABELS.vi.retry }).click();

    await expect(cards(page)).toHaveCount(20);
    await expect(
      page.getByRole("group", { name: LABELS.vi.unavailable }),
    ).toHaveCount(0);
  });

  test("recovers from an unavailable continuation with Try again", async ({
    page,
  }) => {
    const api = await installPlaceApi(page);
    let available = false;
    api.onSearch((params) =>
      params.get("cursor") && !available
        ? problem(503, "places-unavailable")
        : pageOf(PLACES, params),
    );
    await openDiscover(page);

    await page.getByRole("button", { name: LABELS.vi.loadMore }).click();

    const notice = page.getByRole("group", { name: LABELS.vi.unavailable });
    await expect(notice).toBeFocused();
    await expect(cards(page)).toHaveCount(20);
    await expect(
      page.getByRole("group", { name: LABELS.vi.stale }),
    ).toHaveCount(0);

    available = true;
    await notice.getByRole("button", { name: LABELS.vi.retry }).click();

    await expect(cards(page)).toHaveCount(40);
    await expect(card(page, PLACES[20].id)).toBeFocused();
  });

  test("keeps the keyword and filters through a server error", async ({
    page,
  }) => {
    const api = await installPlaceApi(page);
    let healthy = false;
    api.onSearch((params) =>
      healthy ? pageOf(PLACES, params) : problem(500, "internal-error"),
    );
    await page.goto("/places?q=cafe&type=museum");

    const notice = page.getByRole("group", { name: LABELS.vi.error });
    await expect(notice).toBeVisible();
    await expect(page.getByRole("searchbox")).toHaveValue("cafe");
    const collapsedAfterError = page.locator(
      'aside fieldset > legend > button[aria-expanded="false"]',
    );
    while ((await collapsedAfterError.count()) > 0) {
      await collapsedAfterError.first().click();
    }
    await expect(
      page.getByRole("checkbox", { name: LABELS.vi.museums }),
    ).toBeChecked();
    await expect(page).toHaveURL(/\?q=cafe&type=museum$/);

    healthy = true;
    await notice.getByRole("button", { name: LABELS.vi.retry }).click();

    await expect(cards(page).first()).toBeVisible();
    await expect(page).toHaveURL(/\?q=cafe&type=museum$/);
  });

  test("shows the default image for a null image and for one that fails to load", async ({
    page,
  }) => {
    const api = await installPlaceApi(page, { failingImageIds: ["p002"] });
    const wanted = ["p001", "p002", "p019"].map((id) =>
      PLACES.find((place) => place.id === id)!,
    );
    api.onSearch(() => searchReply(wanted, null));
    await openDiscover(page);

    const image = (id: string) =>
      card(page, id).locator("xpath=ancestor::li").locator("img");
    await expect(image("p001")).toHaveAttribute(
      "src",
      /media\.tripmind\.example/,
    );
    const defaultSource = await image("p019").getAttribute("src");
    expect(defaultSource).toMatch(/default-place|^data:image\/svg/);
    await expect(image("p002")).toHaveAttribute("src", defaultSource!);
  });
});

test.describe("keyboard", () => {
  test("reaches the skip link and moves focus to the main content", async ({
    page,
  }) => {
    await installPlaceApi(page);
    await openDiscover(page);

    // The heading holds focus on arrival; walk back until the skip link has it.
    const skip = page.getByRole("link", { name: LABELS.vi.skip });
    for (let step = 0; step < 40; step += 1) {
      if (await skip.evaluate((link) => link === document.activeElement)) break;
      await page.keyboard.press("Shift+Tab");
    }
    await expect(skip).toBeFocused();
    await page.keyboard.press("Enter");

    await expect(page.locator("#main")).toBeFocused();
  });

  test("keeps focus on a desktop filter and commits the weekday with the keyboard", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    const api = await installPlaceApi(page);
    await openDiscover(page);

    const museums = page.getByRole("checkbox", { name: LABELS.vi.museums });
    await museums.focus();
    await page.keyboard.press("Space");
    await expect(museums).toBeChecked();
    await expect
      .poll(() => shape(api.searches.at(-1)))
      .toEqual({ type: ["museum"], ...baseQuery });
    await expect(museums).toBeFocused();

    await pickWeekday(page, 0, 2);
    await expect(weekdayTrigger(page)).toContainText("Thứ Ba");
    await expect
      .poll(() => shape(api.searches.at(-1)))
      .toEqual({
        type: ["museum"],
        weekday: ["tue"],
        ...baseQuery,
      });
    await expect(weekdayTrigger(page)).toBeFocused();
  });

  test("focuses the first appended card after Show more is used from the keyboard", async ({
    page,
  }) => {
    await installPlaceApi(page);
    await openDiscover(page);

    await page.getByRole("button", { name: LABELS.vi.loadMore }).focus();
    await page.keyboard.press("Enter");

    await expect(card(page, PLACES[20].id)).toBeFocused();
  });

  test("contains focus in the filter dialog, closes on Escape and returns focus to Filters", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 800 });
    await installPlaceApi(page);
    await openDiscover(page);

    const trigger = page.getByRole("button", {
      name: LABELS.vi.filters,
      exact: true,
    });
    await trigger.focus();
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: LABELS.vi.dialog });
    await expect(dialog).toBeVisible();

    for (let step = 0; step < 40; step += 1) {
      await page.keyboard.press("Tab");
      expect(
        await dialog.evaluate((element) =>
          element.contains(document.activeElement),
        ),
      ).toBe(true);
    }

    await page.keyboard.press("Escape");
    await expect(dialog).toHaveCount(0);
    await expect(trigger).toBeFocused();
  });
});

for (const locale of ["vi", "en"] as const) {
  for (const theme of ["light", "dark"] as const) {
    test(`passes axe on discovery states in ${locale} with the ${theme} theme`, async ({
      page,
    }) => {
      test.setTimeout(120_000);
      const text = LABELS[locale];
      await setPreferences(page, locale, theme);
      const api = await installPlaceApi(page);
      await page.setViewportSize({ width: 1280, height: 900 });

      await openDiscover(page, "/places", locale);
      await expect(cards(page)).toHaveCount(20);
      await expectNoSeriousViolations(page);

      await openDiscover(
        page,
        "/places?type=museum&district=Qu%E1%BA%ADn%201&priceLevel=2&weekday=mon&time=10:00",
        locale,
      );
      await expect(
        page.getByRole("list", {
          name: /^(Bộ lọc đang áp dụng|Active filters)$/,
        }),
      ).toBeVisible();
      await expectNoSeriousViolations(page);

      await page.setViewportSize({ width: 390, height: 800 });
      await openDiscover(page, "/places", locale);
      await page
        .getByRole("button", { name: text.filters, exact: true })
        .click();
      await expect(
        page.getByRole("dialog", { name: text.dialog }),
      ).toBeVisible();
      await expectNoSeriousViolations(page);
      await page.keyboard.press("Escape");
      await page.setViewportSize({ width: 1280, height: 900 });

      api.onSearch(() => searchReply([], null));
      await openDiscover(page, "/places?q=!!!", locale);
      await expect(
        page.getByRole("heading", { name: text.noMatch }),
      ).toBeVisible();
      await expectNoSeriousViolations(page);

      api.onSearch((params) =>
        params.get("cursor")
          ? problem(400, "stale-place-cursor")
          : pageOf(PLACES, params),
      );
      await openDiscover(page, "/places", locale);
      await page.getByRole("button", { name: text.loadMore }).click();
      await expect(page.getByRole("group", { name: text.stale })).toBeFocused();
      await expectNoSeriousViolations(page);

      api.onSearch(() => problem(503, "places-unavailable"));
      await page.goto("/places");
      await expect(
        page.getByRole("group", { name: text.unavailable }),
      ).toBeVisible();
      await expectNoSeriousViolations(page);
    });
  }
}

test.describe("layout", () => {
  test("has no horizontal overflow at the supported widths", async ({
    page,
  }) => {
    await installPlaceApi(page);
    const address =
      "/places?type=museum&district=Qu%E1%BA%ADn%201&priceLevel=2&weekday=mon&time=10:00";

    for (const width of [320, 390, 768, 1024, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      await openDiscover(page, address);
      await expect(cards(page).first()).toBeVisible();
      await expectNoOverflow(page);
    }
  });

  test("has no horizontal overflow at 320 px with text enlarged to 200%", async ({
    page,
  }) => {
    await installPlaceApi(page);
    await page.setViewportSize({ width: 320, height: 800 });
    await openDiscover(page, "/places?type=museum&weekday=mon&time=10:00");
    await page.addStyleTag({ content: "html { font-size: 200%; }" });

    await expect(cards(page).first()).toBeVisible();
    await expectNoOverflow(page);

    await page.getByRole("button", { name: /^Bộ lọc/ }).click();
    await expect(
      page.getByRole("dialog", { name: LABELS.vi.dialog }),
    ).toBeVisible();
    await expectNoOverflow(page);
    await expect(
      page.getByRole("button", { name: LABELS.vi.apply }),
    ).toBeInViewport();
  });

  test("keeps the filter column sticky on a tall viewport and not on a 480 px high one", async ({
    page,
  }) => {
    await installPlaceApi(page);
    await page.setViewportSize({ width: 1440, height: 900 });
    await openDiscover(page);
    const column = page.getByRole("complementary", { name: LABELS.vi.filters });
    const position = () =>
      column.evaluate((element) => getComputedStyle(element).position);

    expect(await position()).toBe("sticky");

    await page.setViewportSize({ width: 1440, height: 480 });
    expect(await position()).not.toBe("sticky");
  });
});
