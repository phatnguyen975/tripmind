import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import {
  filterOptions,
  PLACES_BASE_URL,
  placeSummary,
  searchPage,
} from "../../../tests/support/places";
import { server } from "../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider, useLocale } from "@/shared/i18n";
import { DEFAULT_PLACE_IMAGE_URL } from "./model/placePresentation";
import { DiscoverPage } from "./pages/DiscoverPage";

function LocationProbe() {
  const location = useLocation();
  return <output data-testid="address">{location.search}</output>;
}

function LocaleSwitch() {
  const { setLocale } = useLocale();
  return (
    <button type="button" onClick={() => setLocale("en")}>
      Switch to English
    </button>
  );
}

function renderDiscover(path = "/places", locale?: "en") {
  localStorage.clear();
  if (locale) localStorage.setItem("tripmind-locale", locale);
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
                  <LocaleSwitch />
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

function serve(respond: (params: URLSearchParams) => Response) {
  const searches: URLSearchParams[] = [];
  server.use(
    http.get(`${PLACES_BASE_URL}/place-filter-options`, () =>
      HttpResponse.json(filterOptions()),
    ),
    http.get(`${PLACES_BASE_URL}/places`, ({ request }) => {
      const params = new URL(request.url).searchParams;
      searches.push(params);
      return respond(params);
    }),
  );
  return searches;
}

function ids(first: number, count: number) {
  return Array.from(
    { length: count },
    (_, index) => `p${String(first + index).padStart(3, "0")}`,
  );
}

function cards() {
  return screen.getAllByRole("link", { name: /^Địa điểm p/ });
}

beforeEach(() => {
  document.title = "";
});

describe("Discover page (T04.2-A)", () => {
  it("focuses the page heading and sets a descriptive title", async () => {
    serve(() => HttpResponse.json(searchPage(ids(1, 2))));

    renderDiscover();

    const heading = await screen.findByRole("heading", {
      level: 1,
      name: "Khám phá địa điểm",
    });
    expect(heading).toHaveFocus();
    expect(document.title).toBe("Khám phá địa điểm · TripMind");
  });

  it("shows loading placeholders before the first page", async () => {
    let release: () => void = () => {};
    const gate = new Promise<void>((resolve) => (release = resolve));
    server.use(
      http.get(`${PLACES_BASE_URL}/place-filter-options`, () =>
        HttpResponse.json(filterOptions()),
      ),
      http.get(`${PLACES_BASE_URL}/places`, async () => {
        await gate;
        return HttpResponse.json(searchPage(ids(1, 1)));
      }),
    );

    renderDiscover();

    expect(await screen.findByText("Đang tải địa điểm…")).toBeVisible();
    release();
    expect(
      await screen.findByRole("link", { name: "Địa điểm p001" }),
    ).toBeVisible();
    expect(screen.queryByText("Đang tải địa điểm…")).not.toBeInTheDocument();
  });
});

describe("Browse and page (T04.2-B)", () => {
  it("renders the first page in served order with the release chip", async () => {
    const searches = serve(() =>
      HttpResponse.json(searchPage(ids(1, 20), "c1")),
    );

    renderDiscover();

    await screen.findByRole("link", { name: "Địa điểm p001" });
    expect(cards().map((link) => link.getAttribute("href"))).toEqual(
      ids(1, 20).map((id) => `/places/${id}`),
    );
    expect(screen.getByText("Dữ liệu hcm-r1")).toBeVisible();
    expect(searches).toHaveLength(1);
    expect(searches[0].get("cursor")).toBeNull();
    expect(searches[0].get("lang")).toBe("vi");
    expect(searches[0].get("limit")).toBe("20");
  });

  it("appends the next page with the served cursor, focuses its first card and ends with a message", async () => {
    const user = userEvent.setup();
    const searches = serve((params) =>
      params.get("cursor") === "c1"
        ? HttpResponse.json(searchPage(["p020", ...ids(21, 4)], null))
        : HttpResponse.json(searchPage(ids(1, 20), "c1")),
    );

    renderDiscover("/places?q=cafe&type=cafe");
    await screen.findByRole("link", { name: "Địa điểm p001" });

    await user.click(screen.getByRole("button", { name: "Xem thêm" }));

    await waitFor(() => expect(cards()).toHaveLength(24));
    expect(searches).toHaveLength(2);
    expect(Object.fromEntries(searches[1])).toEqual({
      ...Object.fromEntries(searches[0]),
      cursor: "c1",
    });
    expect(screen.getByRole("link", { name: "Địa điểm p021" })).toHaveFocus();
    expect(
      screen.queryByRole("button", { name: "Xem thêm" }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByText("Đã hiển thị tất cả địa điểm phù hợp."),
    ).toBeVisible();
  });

  it("shows each place once when a later page repeats an item", async () => {
    const user = userEvent.setup();
    serve((params) =>
      params.get("cursor")
        ? HttpResponse.json(searchPage(["p002", "p003"], null))
        : HttpResponse.json(searchPage(["p001", "p002"], "c1")),
    );

    renderDiscover();
    await screen.findByRole("link", { name: "Địa điểm p001" });
    await user.click(screen.getByRole("button", { name: "Xem thêm" }));

    await screen.findByRole("link", { name: "Địa điểm p003" });
    expect(cards().map((link) => link.getAttribute("href"))).toEqual([
      "/places/p001",
      "/places/p002",
      "/places/p003",
    ]);
  });
});

describe("Keyword (T04.2-C)", () => {
  it("writes the keyword to the address and replaces the results", async () => {
    const user = userEvent.setup();
    const searches = serve((params) =>
      HttpResponse.json(
        params.get("q") === "ben thanh"
          ? searchPage(["p079"], null)
          : searchPage(ids(1, 3), null),
      ),
    );

    renderDiscover();
    await screen.findByRole("link", { name: "Địa điểm p001" });

    await user.type(screen.getByRole("searchbox"), "  ben thanh ");
    await user.click(screen.getByRole("button", { name: "Tìm" }));

    expect(
      await screen.findByRole("link", { name: "Địa điểm p079" }),
    ).toBeVisible();
    expect(
      screen.queryByRole("link", { name: "Địa điểm p001" }),
    ).not.toBeInTheDocument();
    expect(screen.getByTestId("address")).toHaveTextContent("?q=ben+thanh");
    expect(searches.at(-1)?.get("q")).toBe("ben thanh");
    expect(searches.at(-1)?.get("cursor")).toBeNull();
  });

  it("browses without q for a blank keyword and keeps the active filters", async () => {
    const user = userEvent.setup();
    const searches = serve(() => HttpResponse.json(searchPage(ids(1, 2))));

    renderDiscover("/places?q=ben%20thanh&type=museum");
    await screen.findByRole("link", { name: "Địa điểm p001" });

    const input = screen.getByRole("searchbox");
    await user.clear(input);
    await user.type(input, "   ");
    await user.click(screen.getByRole("button", { name: "Tìm" }));

    await waitFor(() => expect(searches).toHaveLength(2));
    expect(searches[1].get("q")).toBeNull();
    expect(searches[1].getAll("type")).toEqual(["museum"]);
    expect(screen.getByTestId("address")).toHaveTextContent(/^\?type=museum$/);
  });

  it("restores the keyword from a shared address and limits it to 100 characters", async () => {
    const searches = serve(() => HttpResponse.json(searchPage(ids(1, 1))));

    renderDiscover("/places?q=B%E1%BA%BFn%20Th%C3%A0nh");

    await screen.findByRole("link", { name: "Địa điểm p001" });
    expect(screen.getByRole("searchbox")).toHaveValue("Bến Thành");
    expect(screen.getByRole("searchbox")).toHaveAttribute("maxlength", "100");
    expect(searches[0].get("q")).toBe("Bến Thành");
  });
});

describe("Place cards (T04.2-D)", () => {
  it("renders one link per place named by its display name and described by its facts", async () => {
    serve(() => HttpResponse.json(searchPage(["p001"])));

    renderDiscover();

    const link = await screen.findByRole("link", { name: "Địa điểm p001" });
    expect(link).toHaveAttribute("href", "/places/p001");
    expect(link).toHaveAccessibleDescription(/Bảo tàng/);
    expect(link).toHaveAccessibleDescription(/Quận 1/);
    expect(link).toHaveAccessibleDescription(/Mức 2 trên 4/);
    expect(link.closest("li")).toHaveTextContent("Giá 2/4 · 50k–150k");
  });

  it("reserves a 4:3 image area and uses the primary image", async () => {
    serve(() => HttpResponse.json(searchPage(["p001"])));

    renderDiscover();

    const link = await screen.findByRole("link", { name: "Địa điểm p001" });
    const image = link.closest("li")?.querySelector("img");
    expect(image).toHaveAttribute(
      "src",
      "https://media.tripmind.example/checked-data/hcm-r1/images/p001/1.jpg",
    );
    expect(image).toHaveAttribute("width", "400");
    expect(image).toHaveAttribute("height", "300");
    expect(image).toHaveAttribute("alt", "");
  });

  it("uses the default image when primaryImage is null", async () => {
    serve(() =>
      HttpResponse.json({
        ...searchPage([]),
        items: [placeSummary("p019", { primaryImage: null })],
      }),
    );

    renderDiscover();

    const link = await screen.findByRole("link", { name: "Địa điểm p019" });
    expect(link.closest("li")?.querySelector("img")).toHaveAttribute(
      "src",
      DEFAULT_PLACE_IMAGE_URL,
    );
  });

  it("replaces an image that fails to load with the default image", async () => {
    serve(() => HttpResponse.json(searchPage(["p002"])));

    renderDiscover();

    const link = await screen.findByRole("link", { name: "Địa điểm p002" });
    const image = link.closest("li")?.querySelector("img");
    if (!image) throw new Error("Expected the card to have an image");
    fireEvent.error(image);

    await waitFor(() =>
      expect(link.closest("li")?.querySelector("img")).toHaveAttribute(
        "src",
        DEFAULT_PLACE_IMAGE_URL,
      ),
    );
  });
});

describe("Language (T04.2-E)", () => {
  it("requests page one again with the matching lang, keeping the keyword and filters", async () => {
    const user = userEvent.setup();
    const searches = serve(() => HttpResponse.json(searchPage(["p001"], "c1")));

    renderDiscover("/places?q=cafe&type=museum&district=Qu%E1%BA%ADn%201");
    await screen.findByRole("link", { name: "Địa điểm p001" });

    await user.click(screen.getByRole("button", { name: "Switch to English" }));

    expect(
      await screen.findByRole("link", { name: "Place p001" }),
    ).toBeVisible();
    expect(searches).toHaveLength(2);
    expect(searches[1].get("lang")).toBe("en");
    expect(searches[1].get("q")).toBe("cafe");
    expect(searches[1].getAll("type")).toEqual(["museum"]);
    expect(searches[1].getAll("district")).toEqual(["Quận 1"]);
    expect(searches[1].get("cursor")).toBeNull();
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
      "Discover places",
    );
  });

  it("shows English names with a Vietnamese fallback and English type labels", async () => {
    serve(() =>
      HttpResponse.json({
        ...searchPage([]),
        items: [
          placeSummary("p001"),
          placeSummary("p092", { nameVi: "Chợ Lớn", nameEn: null }),
        ],
      }),
    );

    renderDiscover("/places", "en");

    const english = await screen.findByRole("link", { name: "Place p001" });
    expect(english).toHaveAccessibleDescription(/Museums/);
    expect(english).toHaveAccessibleDescription(/Level 2 of 4/);
    expect(screen.getByRole("link", { name: "Chợ Lớn" })).toBeVisible();
  });
});
