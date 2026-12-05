import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import {
  Link,
  MemoryRouter,
  Route,
  Routes,
  useLocation,
  useParams,
} from "react-router";
import { describe, expect, it } from "vitest";
import {
  filterOptions,
  placeDetails,
  PLACES_BASE_URL,
  searchPage,
} from "../../../tests/support/places";
import { server } from "../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { DiscoverPage } from "./pages/DiscoverPage";
import { PlaceDetailsPage } from "./pages/PlaceDetailsPage";

const ADDRESS = "/places?q=bun&type=museum&district=Qu%E1%BA%ADn+1";

function LocationProbe() {
  const location = useLocation();
  return (
    <>
      <output data-testid="address">{location.search}</output>
      <output data-testid="state">
        {JSON.stringify(Object.keys((location.state as object) ?? {}))}
      </output>
    </>
  );
}

function DetailsRoute({
  httpClient,
}: {
  httpClient: ReturnType<typeof createHttpClient>;
}) {
  const { placeId = "" } = useParams();
  return (
    <>
      <Link to={ADDRESS}>Discover header</Link>
      <PlaceDetailsPage
        httpClient={httpClient}
        placeId={placeId}
        mapTileUrl="https://tiles.test/{z}/{x}/{y}.png"
      />
    </>
  );
}

function renderApp(
  initialEntry: string | { pathname: string; state: unknown },
) {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", "en");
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
        <MemoryRouter initialEntries={[initialEntry]}>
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
            <Route
              path="/places/:placeId"
              element={<DetailsRoute httpClient={httpClient} />}
            />
          </Routes>
        </MemoryRouter>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

function ids(first: number, count: number) {
  return Array.from(
    { length: count },
    (_, index) => `p${String(first + index).padStart(3, "0")}`,
  );
}

/** Three pages of 20 places, followed by cursors c1 and c2. */
function serve() {
  const searches: URLSearchParams[] = [];
  server.use(
    http.get(`${PLACES_BASE_URL}/place-filter-options`, () =>
      HttpResponse.json(filterOptions()),
    ),
    http.get(`${PLACES_BASE_URL}/places`, ({ request }) => {
      const params = new URL(request.url).searchParams;
      searches.push(params);
      const cursor = params.get("cursor");
      if (cursor === "c1")
        return HttpResponse.json(searchPage(ids(21, 20), "c2"));
      if (cursor === "c2") return HttpResponse.json(searchPage(ids(41, 20)));
      return HttpResponse.json(searchPage(ids(1, 20), "c1"));
    }),
    http.get(`${PLACES_BASE_URL}/places/:placeId`, ({ params }) =>
      HttpResponse.json(placeDetails(String(params.placeId))),
    ),
  );
  return searches;
}

async function loadThreePagesAndOpen(user: ReturnType<typeof userEvent.setup>) {
  await screen.findByRole("link", { name: "Place p001" });
  await user.click(screen.getByRole("button", { name: "Show more" }));
  await screen.findByRole("link", { name: "Place p021" });
  await user.click(screen.getByRole("button", { name: "Show more" }));
  await screen.findByRole("link", { name: "Place p041" });
  await user.click(screen.getByRole("link", { name: "Place p041" }));
  await screen.findByRole("heading", { level: 1, name: "Place p041" });
}

describe("Back to results (T05.5-C)", () => {
  it("returns to the same address and loaded pages without a new search, focusing the opened card", async () => {
    const user = userEvent.setup();
    const searches = serve();

    renderApp(ADDRESS);
    await loadThreePagesAndOpen(user);
    expect(searches).toHaveLength(3);

    await user.click(screen.getByRole("link", { name: "Back to results" }));

    const opened = await screen.findByRole("link", { name: "Place p041" });
    expect(screen.getByTestId("address")).toHaveTextContent(
      "?q=bun&type=museum&district=Qu%E1%BA%ADn+1",
    );
    expect(
      screen.getAllByRole("link", { name: /^Place p\d{3}$/ }),
    ).toHaveLength(60);
    expect(searches).toHaveLength(3);
    expect(opened).toHaveFocus();
    expect(
      screen.getByRole("heading", { level: 1, name: "Discover places" }),
    ).not.toHaveFocus();
  });

  it("offers Back to results from the unavailable and error notices too", async () => {
    const user = userEvent.setup();
    serve();
    server.use(
      http.get(`${PLACES_BASE_URL}/places/:placeId`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:places-unavailable",
            title: "x",
            status: 503,
            detail: "x",
          },
          { status: 503 },
        ),
      ),
    );

    renderApp(ADDRESS);
    await screen.findByRole("link", { name: "Place p001" });
    await user.click(screen.getByRole("link", { name: "Place p001" }));
    await screen.findByRole("heading", {
      level: 1,
      name: "Places are temporarily unavailable",
    });
    await user.click(screen.getByRole("link", { name: "Back to results" }));

    expect(
      await screen.findByRole("link", { name: "Place p001" }),
    ).toHaveFocus();
    expect(screen.getByTestId("address")).toHaveTextContent("?q=bun");
  });
});

describe("Direct entry (T05.5-D)", () => {
  it("sends Back to results to /places and focuses the Discover heading", async () => {
    const user = userEvent.setup();
    serve();

    renderApp({ pathname: "/places/p002", state: null });
    const back = await screen.findByRole("link", { name: "Back to results" });
    expect(back).toHaveAttribute("href", "/places");
    await user.click(back);

    const heading = await screen.findByRole("heading", {
      level: 1,
      name: "Discover places",
    });
    expect(heading).toHaveFocus();
    expect(screen.getByTestId("address")).toBeEmptyDOMElement();
  });

  it.each([
    ["an absolute URL", "https://evil.example/?q=x"],
    ["a protocol-relative URL", "//evil.example"],
    ["a non-string", 42],
  ])("ignores a forged origin that is %s", async (_name, forged) => {
    serve();

    renderApp({
      pathname: "/places/p002",
      state: { discoverSearch: forged, focusPlaceId: "p002" },
    });

    expect(
      await screen.findByRole("link", { name: "Back to results" }),
    ).toHaveAttribute("href", "/places");
  });

  it("returns to the origin address when it carries a query", async () => {
    serve();

    renderApp({
      pathname: "/places/p002",
      state: { discoverSearch: "?q=bun&type=museum" },
    });

    const back = await screen.findByRole("link", { name: "Back to results" });
    expect(back).toHaveAttribute("href", "/places?q=bun&type=museum");
  });
});

describe("Pages are dropped when Discover is left (T05.8-A)", () => {
  it("loads the list again when Discover is opened by any link but Back to results", async () => {
    const user = userEvent.setup();
    const searches = serve();

    renderApp(ADDRESS);
    await screen.findByRole("link", { name: "Place p001" });
    expect(searches).toHaveLength(1);
    await user.click(screen.getByRole("link", { name: "Place p001" }));
    await screen.findByRole("heading", { level: 1, name: "Place p001" });
    await user.click(screen.getByRole("link", { name: "Discover header" }));

    expect(
      await screen.findByRole("link", { name: "Place p001" }),
    ).toBeVisible();
    expect(searches).toHaveLength(2);
  });
});

const SEARCH = ADDRESS.slice("/places".length);

function snapshot(overrides: Record<string, unknown> = {}) {
  return {
    search: SEARCH,
    lang: "en",
    pages: [searchPage(["p500", "p501"], "c9")],
    ...overrides,
  };
}

function openWith(state: Record<string, unknown>) {
  return renderApp({ pathname: "/places/p002", state });
}

describe("Snapshot restore (T05.8-B)", () => {
  it("continues Show more from the restored cursor", async () => {
    const user = userEvent.setup();
    const searches = serve();

    renderApp(ADDRESS);
    await screen.findByRole("link", { name: "Place p001" });
    await user.click(screen.getByRole("button", { name: "Show more" }));
    await screen.findByRole("link", { name: "Place p021" });
    await user.click(screen.getByRole("link", { name: "Place p021" }));
    await screen.findByRole("heading", { level: 1, name: "Place p021" });
    await user.click(screen.getByRole("link", { name: "Back to results" }));
    await screen.findByRole("link", { name: "Place p040" });
    expect(searches).toHaveLength(2);

    await user.click(screen.getByRole("button", { name: "Show more" }));

    expect(
      await screen.findByRole("link", { name: "Place p060" }),
    ).toBeVisible();
    expect(searches).toHaveLength(3);
    expect(searches[2].get("cursor")).toBe("c2");
  });

  it("shows the restored pages of a valid snapshot without a search request", async () => {
    const user = userEvent.setup();
    const searches = serve();

    openWith({
      discoverSearch: SEARCH,
      discoverSnapshot: snapshot(),
    });
    await user.click(
      await screen.findByRole("link", { name: "Back to results" }),
    );

    expect(
      await screen.findByRole("link", { name: "Place p501" }),
    ).toBeVisible();
    expect(
      screen.getAllByRole("link", { name: /^Place p\d{3}$/ }),
    ).toHaveLength(2);
    expect(searches).toHaveLength(0);
  });

  it("removes the snapshot from the history entry once it is used", async () => {
    const user = userEvent.setup();
    serve();

    openWith({
      discoverSearch: SEARCH,
      discoverSnapshot: snapshot(),
    });
    await user.click(
      await screen.findByRole("link", { name: "Back to results" }),
    );
    await screen.findByRole("link", { name: "Place p501" });

    await expect.poll(() => screen.getByTestId("state").textContent).toBe("[]");
    expect(screen.getByRole("link", { name: "Place p501" })).toBeVisible();
  });
});

describe("Untrusted snapshot (T05.8-C)", () => {
  const eightPages = Array.from({ length: 9 }, (_, index) =>
    searchPage([`p${500 + index}`], `c${index}`),
  );
  const badItem = {
    ...searchPage(["p500"], null),
    items: [{ id: "p500", nameVi: "x" }],
  };

  it.each([
    ["a page that is not a search response", snapshot({ pages: [badItem] })],
    ["more than eight pages", snapshot({ pages: eightPages })],
    ["no pages", snapshot({ pages: [] })],
    [
      "pages of different releases",
      snapshot({
        pages: [
          searchPage(["p500"], "c1", "hcm-r1"),
          searchPage(["p501"], null, "hcm-r2"),
        ],
      }),
    ],
    [
      "a page followed by a page after the last cursor",
      snapshot({
        pages: [searchPage(["p500"], null), searchPage(["p501"], null)],
      }),
    ],
    ["another language", snapshot({ lang: "vi" })],
    ["another address", snapshot({ search: "?q=other" })],
    ["a non-object snapshot", "not-a-snapshot"],
  ])("ignores a snapshot with %s", async (_name, forged) => {
    const user = userEvent.setup();
    const searches = serve();

    openWith({ discoverSearch: SEARCH, discoverSnapshot: forged });
    const back = await screen.findByRole("link", { name: "Back to results" });
    expect(back).toHaveAttribute("href", `/places${SEARCH}`);
    await user.click(back);

    expect(
      await screen.findByRole("link", { name: "Place p001" }),
    ).toBeVisible();
    expect(screen.queryByRole("link", { name: "Place p500" })).toBeNull();
    expect(searches).toHaveLength(1);
    expect(
      screen.getByRole("heading", { level: 1, name: "Discover places" }),
    ).toHaveFocus();
  });
});
