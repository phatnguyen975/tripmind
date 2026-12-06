import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  filterOptions,
  PLACES_BASE_URL,
  searchPage,
} from "../../../tests/support/places";
import { server } from "../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { DiscoverPage } from "./pages/DiscoverPage";

function LocationProbe() {
  const location = useLocation();
  return <output data-testid="address">{location.search}</output>;
}

function setViewport(layout: "desktop" | "narrow") {
  window.matchMedia = ((query: string) => ({
    matches: layout === "desktop" && query === "(min-width: 900px)",
    media: query,
    onchange: null,
    addListener: () => {},
    removeListener: () => {},
    addEventListener: () => {},
    removeEventListener: () => {},
    dispatchEvent: () => false,
  })) as typeof window.matchMedia;
}

function renderDiscover(
  path = "/places",
  {
    layout = "desktop",
    locale,
  }: { layout?: "desktop" | "narrow"; locale?: "en" } = {},
) {
  localStorage.clear();
  if (locale) localStorage.setItem("tripmind-locale", locale);
  setViewport(layout);
  const httpClient = createHttpClient({
    baseUrl: PLACES_BASE_URL,
    sessionManager: createSessionManager({ baseUrl: PLACES_BASE_URL }),
  });
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <LocaleProvider>
        <MemoryRouter initialEntries={[path]}>
          <Routes>
            <Route
              path="/places"
              element={
                <>
                  <DiscoverPage httpClient={httpClient} />
                  <LocationProbe />
                </>
              }
            />
          </Routes>
        </MemoryRouter>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

function serve(
  respond: (params: URLSearchParams) => Response = () =>
    HttpResponse.json(searchPage(["p001"])),
  options: Record<string, unknown> = {},
) {
  const searches: URLSearchParams[] = [];
  server.use(
    http.get(`${PLACES_BASE_URL}/place-filter-options`, () =>
      HttpResponse.json(filterOptions(options)),
    ),
    http.get(`${PLACES_BASE_URL}/places`, ({ request }) => {
      const params = new URL(request.url).searchParams;
      searches.push(params);
      return respond(params);
    }),
  );
  return searches;
}

const MANY_DISTRICTS = [
  "Bình Thạnh",
  "Củ Chi",
  "Gò Vấp",
  "Quận 1",
  "Quận 3",
  "Quận 4",
  "Quận 5",
  "Quận 7",
  "Quận 10",
  "Quận 12",
];

function expandFilterGroups(root: ParentNode | null) {
  if (!root) return;
  for (const btn of root.querySelectorAll<HTMLButtonElement>(
    'fieldset > legend > button[aria-expanded="false"]',
  )) {
    fireEvent.click(btn);
  }
}

async function firstPage() {
  await screen.findByRole("link", { name: "Địa điểm p001" });
  expandFilterGroups(screen.queryByRole("complementary"));
}

const weekdayTrigger = () => screen.getByRole("combobox", { name: /^Thứ/ });
const chipList = () =>
  screen.getByRole("list", { name: "Bộ lọc đang áp dụng" });

beforeEach(() => {
  document.title = "";
});

afterEach(() => {
  vi.useRealTimers();
});

describe("Filter groups (T04.3-A)", () => {
  it("builds checkbox groups with legends from the served options", async () => {
    serve();

    renderDiscover();
    await firstPage();

    const types = screen.getByRole("group", { name: "Loại địa điểm" });
    expect(
      within(types)
        .getAllByRole("checkbox")
        .map((box) => (box as HTMLInputElement).value),
    ).toEqual(expect.arrayContaining(["market", "museum", "nightlife"]));
    expect(
      within(types).getByRole("checkbox", { name: "Bảo tàng" }),
    ).toBeVisible();
    const districts = screen.getByRole("group", { name: "Quận" });
    expect(
      within(districts)
        .getAllByRole("checkbox")
        .map((box) => (box as HTMLInputElement).value),
    ).toEqual(["Củ Chi", "Quận 1", "Quận 3"]);
  });

  it("uses English labels from the web messages for types and keeps districts unchanged", async () => {
    serve();

    renderDiscover("/places", { locale: "en" });
    await screen.findByRole("link", { name: "Place p001" });
    expandFilterGroups(screen.queryByRole("complementary"));

    const types = screen.getByRole("group", { name: "Place type" });
    expect(
      within(types).getByRole("checkbox", { name: "Museums" }),
    ).toBeVisible();
    expect(
      within(types).getByRole("checkbox", { name: "Markets" }),
    ).toBeVisible();
    expect(
      within(screen.getByRole("group", { name: "District" })).getByRole(
        "checkbox",
        {
          name: "Củ Chi",
        },
      ),
    ).toBeVisible();
  });

  it("shows the first eight districts and a Show all toggle", async () => {
    const user = userEvent.setup();
    serve(undefined, { districts: MANY_DISTRICTS });

    renderDiscover();
    await firstPage();

    const group = screen.getByRole("group", { name: "Quận" });
    expect(within(group).getAllByRole("checkbox")).toHaveLength(8);
    const toggle = screen.getByRole("button", { name: "Hiện tất cả 10 quận" });
    expect(toggle).toHaveAttribute("aria-expanded", "false");

    await user.click(toggle);

    expect(within(group).getAllByRole("checkbox")).toHaveLength(10);
    expect(
      screen.getByRole("button", { name: "Thu gọn danh sách quận" }),
    ).toHaveAttribute("aria-expanded", "true");
  });

  it("keeps the list expanded when a selected district is hidden", async () => {
    serve(undefined, { districts: MANY_DISTRICTS });

    renderDiscover("/places?district=Qu%E1%BA%ADn%2012");
    await firstPage();

    const group = screen.getByRole("group", { name: "Quận" });
    expect(within(group).getAllByRole("checkbox")).toHaveLength(10);
    expect(
      within(group).getByRole("checkbox", { name: "Quận 12" }),
    ).toBeChecked();
    expect(
      screen.getByRole("button", { name: "Thu gọn danh sách quận" }),
    ).toHaveAttribute("aria-expanded", "true");
  });

  it("offers price levels 1 to 4 as toggle chips backed by checkboxes", async () => {
    serve();

    renderDiscover();
    await firstPage();

    const levels = screen.getByRole("group", { name: "Mức giá" });
    expect(
      within(levels)
        .getAllByRole("checkbox")
        .map(
          (box) =>
            box.getAttribute("aria-label") ?? box.closest("label")?.textContent,
        ),
    ).toEqual([
      expect.stringContaining("Mức 1 trên 4"),
      expect.stringContaining("Mức 2 trên 4"),
      expect.stringContaining("Mức 3 trên 4"),
      expect.stringContaining("Mức 4 trên 4"),
    ]);
  });
});

describe("Combining filters (T04.3-B)", () => {
  it("sends one search with every value repeated and keeps focus on the changed control", async () => {
    const user = userEvent.setup();
    const searches = serve(() =>
      HttpResponse.json(searchPage(["p001", "p002"])),
    );

    renderDiscover();
    await firstPage();

    await user.click(screen.getByRole("checkbox", { name: "Bảo tàng" }));
    await user.click(screen.getByRole("checkbox", { name: "Chợ" }));
    await user.click(screen.getByRole("checkbox", { name: "Quận 1" }));
    await user.click(screen.getByRole("checkbox", { name: /Mức 1 trên 4/ }));
    const level2 = screen.getByRole("checkbox", { name: /Mức 2 trên 4/ });
    await user.click(level2);

    await screen.findByRole("link", { name: "Địa điểm p002" });
    const last = searches.at(-1);
    expect(last?.getAll("type")).toEqual(["museum", "market"]);
    expect(last?.getAll("district")).toEqual(["Quận 1"]);
    expect(last?.getAll("priceLevel")).toEqual(["1", "2"]);
    expect(last?.get("cursor")).toBeNull();
    expect(level2).toHaveFocus();
    expect(screen.getByTestId("address").textContent).toContain("type=museum");
    expect(screen.getAllByRole("link", { name: /^Địa điểm p/ })).toHaveLength(
      2,
    );
  });
});

describe("Opening time (T04.3-C)", () => {
  it("commits a weekday with the Select keyboard rules and sends weekday alone", async () => {
    const user = userEvent.setup();
    const searches = serve();

    renderDiscover();
    await firstPage();

    weekdayTrigger().focus();
    await user.keyboard("{Enter}");
    await user.keyboard("{ArrowDown}{Enter}");

    expect(weekdayTrigger()).toHaveTextContent("Thứ Hai");
    await vi.waitFor(() => expect(searches.at(-1)?.get("weekday")).toBe("mon"));
    expect(searches.at(-1)?.get("time")).toBeNull();
    expect(weekdayTrigger()).toHaveFocus();
  });

  it("closes the Select with Escape and returns focus to its trigger", async () => {
    const user = userEvent.setup();
    const searches = serve();

    renderDiscover();
    await firstPage();

    weekdayTrigger().focus();
    await user.keyboard("{Enter}");
    expect(screen.getByRole("listbox")).toBeVisible();
    await user.keyboard("{Escape}");

    expect(screen.queryByRole("listbox")).not.toBeInTheDocument();
    expect(weekdayTrigger()).toHaveFocus();
    expect(searches).toHaveLength(1);
  });

  it("sends time alone, then weekday and time together", async () => {
    const user = userEvent.setup();
    const searches = serve();

    renderDiscover();
    await firstPage();

    const time = screen.getByLabelText("Giờ");
    fireEvent.change(time, { target: { value: "20:00" } });
    fireEvent.blur(time);
    await vi.waitFor(() => expect(searches.at(-1)?.get("time")).toBe("20:00"));
    expect(searches.at(-1)?.get("weekday")).toBeNull();

    weekdayTrigger().focus();
    await user.keyboard("{Enter}{ArrowDown}{Enter}");
    await vi.waitFor(() => expect(searches.at(-1)?.get("weekday")).toBe("mon"));
    expect(searches.at(-1)?.get("time")).toBe("20:00");
  });

  it("sends neither value for Any day with an empty time", async () => {
    const user = userEvent.setup();
    const searches = serve();

    renderDiscover("/places?weekday=mon");
    await firstPage();

    weekdayTrigger().focus();
    await user.keyboard("{Enter}{ArrowUp}{Enter}");

    await vi.waitFor(() => expect(searches).toHaveLength(2));
    expect(searches[1].get("weekday")).toBeNull();
    expect(searches[1].get("time")).toBeNull();
    expect(screen.getByTestId("address")).toHaveTextContent(/^$/);
  });

  it("fills Open now with the Ho Chi Minh City weekday and time", async () => {
    const user = userEvent.setup();
    const searches = serve();

    renderDiscover();
    await firstPage();
    // Sunday 18:30 UTC is already Monday 01:30 in Ho Chi Minh City.
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-12-06T18:30:00Z"));

    await user.click(screen.getByRole("button", { name: "Đang mở bây giờ" }));

    await vi.waitFor(() => expect(searches.at(-1)?.get("weekday")).toBe("mon"));
    expect(searches.at(-1)?.get("time")).toBe("01:30");
    expect(screen.getByLabelText("Giờ")).toHaveValue("01:30");
    expect(weekdayTrigger()).toHaveTextContent("Thứ Hai");
  });
});

describe("Active filters (T04.3-D)", () => {
  const ADDRESS =
    "/places?q=cafe&type=museum&district=Qu%E1%BA%ADn%201&priceLevel=2&weekday=mon&time=10:00";

  it("restores the controls and chips from a shared address", async () => {
    serve();

    renderDiscover(ADDRESS);
    await firstPage();

    expect(screen.getByRole("checkbox", { name: "Bảo tàng" })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: "Quận 1" })).toBeChecked();
    expect(
      screen.getByRole("checkbox", { name: /Mức 2 trên 4/ }),
    ).toBeChecked();
    expect(weekdayTrigger()).toHaveTextContent("Thứ Hai");
    expect(screen.getByLabelText("Giờ")).toHaveValue("10:00");
    const chips = within(chipList()).getAllByRole("listitem");
    expect(chips.map((chip) => chip.textContent)).toEqual([
      "Bảo tàng",
      "Quận 1",
      "Mức 2 trên 4",
      "Thứ Hai",
      "10:00",
    ]);
  });

  it("removes one value from its chip and updates the address", async () => {
    const user = userEvent.setup();
    const searches = serve();

    renderDiscover(ADDRESS);
    await firstPage();

    await user.click(screen.getByRole("button", { name: "Bỏ lọc Quận 1" }));

    await vi.waitFor(() => expect(searches).toHaveLength(2));
    expect(searches[1].getAll("district")).toEqual([]);
    expect(searches[1].getAll("type")).toEqual(["museum"]);
    expect(screen.getByTestId("address").textContent).not.toContain("district");
    expect(screen.getByRole("checkbox", { name: "Quận 1" })).not.toBeChecked();
  });

  it("clears every filter and keeps the keyword", async () => {
    const user = userEvent.setup();
    const searches = serve();

    renderDiscover(ADDRESS);
    await firstPage();

    await user.click(screen.getByRole("button", { name: "Xóa bộ lọc" }));

    await vi.waitFor(() => expect(searches).toHaveLength(2));
    expect(Object.fromEntries(searches[1])).toMatchObject({ q: "cafe" });
    expect([...searches[1].keys()].sort()).toEqual(["lang", "limit", "q"]);
    expect(screen.getByTestId("address")).toHaveTextContent(/^\?q=cafe$/);
    expect(screen.getByRole("searchbox")).toHaveValue("cafe");
    expect(
      screen.queryByRole("list", { name: "Bộ lọc đang áp dụng" }),
    ).toBeNull();
  });
});

describe("Filter dialog (T04.3-E)", () => {
  const filtersButton = () =>
    screen.getByRole("button", { name: /^Bộ lọc( \(\d+\))?$/ });

  it("opens a modal dialog from Filters and stages changes until Apply", async () => {
    const user = userEvent.setup();
    const searches = serve();

    renderDiscover("/places", { layout: "narrow" });
    await firstPage();
    expect(screen.queryByRole("group", { name: "Loại địa điểm" })).toBeNull();

    await user.click(filtersButton());

    const dialog = await screen.findByRole("dialog", { name: "Lọc địa điểm" });
    expandFilterGroups(dialog);
    expect(within(dialog).getByRole("button", { name: "Đóng" })).toBeVisible();
    await user.click(
      within(dialog).getByRole("checkbox", { name: "Bảo tàng" }),
    );
    await user.click(
      within(dialog).getByRole("checkbox", { name: /Mức 3 trên 4/ }),
    );
    expect(searches).toHaveLength(1);

    await user.click(within(dialog).getByRole("button", { name: "Áp dụng" }));

    await vi.waitFor(() => expect(searches).toHaveLength(2));
    expect(searches[1].getAll("type")).toEqual(["museum"]);
    expect(searches[1].getAll("priceLevel")).toEqual(["3"]);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(filtersButton()).toHaveTextContent("Bộ lọc (2)");
  });

  it("closes on Escape, returns focus to Filters and discards staged changes", async () => {
    const user = userEvent.setup();
    const searches = serve();

    renderDiscover("/places?type=museum", { layout: "narrow" });
    await firstPage();

    await user.click(filtersButton());
    const dialog = await screen.findByRole("dialog");
    expandFilterGroups(dialog);
    await user.click(within(dialog).getByRole("checkbox", { name: "Chợ" }));
    await user.keyboard("{Escape}");

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(filtersButton()).toHaveFocus();
    expect(searches).toHaveLength(1);
    expect(screen.getByTestId("address")).toHaveTextContent("?type=museum");

    await user.click(filtersButton());
    const reopened = await screen.findByRole("dialog");
    expandFilterGroups(reopened);
    expect(
      within(reopened).getByRole("checkbox", { name: "Chợ" }),
    ).not.toBeChecked();
    expect(
      within(reopened).getByRole("checkbox", { name: "Bảo tàng" }),
    ).toBeChecked();
  });

  it("contains focus inside the dialog", async () => {
    const user = userEvent.setup();
    serve();

    renderDiscover("/places", { layout: "narrow" });
    await firstPage();

    await user.click(filtersButton());
    const dialog = await screen.findByRole("dialog");
    expandFilterGroups(dialog);
    for (let step = 0; step < 40; step += 1) {
      await user.tab();
      expect(dialog).toContainElement(document.activeElement as HTMLElement);
    }
  });

  it("empties only the staged set with Clear filters in the dialog", async () => {
    const user = userEvent.setup();
    const searches = serve();

    renderDiscover("/places?q=cafe&type=museum", { layout: "narrow" });
    await firstPage();

    await user.click(filtersButton());
    const dialog = await screen.findByRole("dialog");
    expandFilterGroups(dialog);
    await user.click(
      within(dialog).getByRole("button", { name: "Xóa bộ lọc" }),
    );

    expect(
      within(dialog).getByRole("checkbox", { name: "Bảo tàng" }),
    ).not.toBeChecked();
    expect(searches).toHaveLength(1);
    expect(screen.getByTestId("address")).toHaveTextContent("type=museum");
    await user.click(within(dialog).getByRole("button", { name: "Áp dụng" }));
    await vi.waitFor(() => expect(searches).toHaveLength(2));
    expect(searches[1].get("q")).toBe("cafe");
    expect(searches[1].getAll("type")).toEqual([]);
  });
});

describe("No matching results (T04.3-F)", () => {
  it("shows the no-match panel, not an error, for a valid combination with no items", async () => {
    const user = userEvent.setup();
    const searches = serve((params) =>
      HttpResponse.json(
        params.getAll("type").includes("nightlife")
          ? searchPage([])
          : searchPage(["p001"]),
      ),
    );

    renderDiscover("/places?type=nightlife&district=C%E1%BB%A7%20Chi");

    expect(
      await screen.findByRole("heading", { name: "Không có địa điểm phù hợp" }),
    ).toBeVisible();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.queryByText("Dữ liệu hcm-r1")).toBeVisible();

    const panel = screen.getByRole("heading", {
      name: "Không có địa điểm phù hợp",
    }).parentElement as HTMLElement;
    await user.click(within(panel).getByRole("button", { name: "Xóa bộ lọc" }));

    expect(
      await screen.findByRole("link", { name: "Địa điểm p001" }),
    ).toBeVisible();
    expect(searches.at(-1)?.getAll("type")).toEqual([]);
  });

  it("offers Clear filters for a keyword with no match and none when nothing is active", async () => {
    serve(() => HttpResponse.json(searchPage([])));

    renderDiscover("/places?q=!!!");
    const panel = (
      await screen.findByRole("heading", { name: "Không có địa điểm phù hợp" })
    ).parentElement as HTMLElement;
    expect(
      within(panel).getByRole("button", { name: "Xóa bộ lọc" }),
    ).toBeVisible();
  });

  it("does not offer Clear filters when no filter or keyword is active", async () => {
    serve(() => HttpResponse.json(searchPage([])));

    renderDiscover("/places");
    const panel = (
      await screen.findByRole("heading", { name: "Không có địa điểm phù hợp" })
    ).parentElement as HTMLElement;
    expect(within(panel).queryByRole("button")).toBeNull();
  });
});
