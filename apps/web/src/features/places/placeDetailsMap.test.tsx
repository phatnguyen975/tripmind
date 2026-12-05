import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { placeDetails, PLACES_BASE_URL } from "../../../tests/support/places";
import { server } from "../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { PlaceDetailsPage } from "./pages/PlaceDetailsPage";

const TILE_URL = "https://tiles.test/{z}/{x}/{y}.png";
const NAME = "Museum of Vietnamese History - Ho Chi Minh City";

function renderDetails(placeId: string, locale: "vi" | "en" = "en") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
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
        <MemoryRouter>
          <PlaceDetailsPage
            httpClient={httpClient}
            placeId={placeId}
            mapTileUrl={TILE_URL}
          />
        </MemoryRouter>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

function serve(body: Record<string, unknown>) {
  server.use(
    http.get(`${PLACES_BASE_URL}/places/:placeId`, () =>
      HttpResponse.json(body),
    ),
  );
}

const p002 = () =>
  placeDetails("p002", {
    nameEn: NAME,
    address: "2 Nguyễn Bỉnh Khiêm, phường Sài Gòn, Quận 1, TP.HCM",
    location: { latitude: 10.78484, longitude: 106.70759, precision: "poi" },
  });

const p054 = () =>
  placeDetails("p054", {
    nameEn: NAME,
    location: { latitude: 10.7712, longitude: 106.6981, precision: "street" },
  });

async function locationSection() {
  await screen.findByRole("heading", { level: 1 });
  const section = screen.getByRole("region", { name: "Location" });
  // The map code loads on demand.
  await waitFor(() =>
    expect(section.querySelector(".leaflet-container")).not.toBeNull(),
  );
  return section;
}

/** Waits for the map of a page that is shown in another language. */
async function mapLoaded() {
  await screen.findByRole("heading", { level: 1 });
  await waitFor(() =>
    expect(document.querySelector(".leaflet-container")).not.toBeNull(),
  );
}

afterEach(() => vi.restoreAllMocks());

describe("map tiles and attribution (T05.4-A)", () => {
  it("renders the tile layer from the configured endpoint", async () => {
    serve(p002());

    renderDetails("p002");
    const section = await locationSection();

    const tiles = section.querySelectorAll("img.leaflet-tile");
    expect(tiles.length).toBeGreaterThan(0);
    for (const tile of tiles) {
      expect(tile.getAttribute("src")).toMatch(
        /^https:\/\/tiles\.test\/\d+\/\d+\/\d+\.png$/,
      );
    }
  });

  it("shows OpenStreetMap attribution on the map, linked to its copyright page", async () => {
    serve(p002());

    renderDetails("p002");
    const section = await locationSection();

    const map = section.querySelector(".leaflet-container") as HTMLElement;
    const link = within(map).getByRole("link", { name: "OpenStreetMap" });
    expect(link).toHaveAttribute(
      "href",
      "https://www.openstreetmap.org/copyright",
    );
    expect(map.querySelector(".leaflet-control-attribution")).toHaveTextContent(
      "© OpenStreetMap contributors",
    );
  });

  it("localizes the attribution wording and keeps the link", async () => {
    serve(p002());

    renderDetails("p002", "vi");
    await mapLoaded();

    const attribution = document.querySelector(
      ".leaflet-control-attribution",
    ) as HTMLElement;
    expect(attribution).toHaveTextContent("Những người đóng góp OpenStreetMap");
    expect(
      within(attribution).getByRole("link", { name: "OpenStreetMap" }),
    ).toHaveAttribute("href", "https://www.openstreetmap.org/copyright");
  });
});

describe("approximate location (T05.4-B)", () => {
  it("adds the approximate-area ring and a note for a street-precision location", async () => {
    serve(p054());

    renderDetails("p054");
    const section = await locationSection();

    expect(section.querySelector("path.place-map-ring")).not.toBeNull();
    expect(
      within(section).getByText("Approximate location based on the street."),
    ).toBeVisible();
  });

  it("shows neither the ring nor the note for a poi location", async () => {
    serve(p002());

    renderDetails("p002");
    const section = await locationSection();

    expect(section.querySelector("path.place-map-ring")).toBeNull();
    expect(
      within(section).queryByText("Approximate location based on the street."),
    ).toBeNull();
  });
});

describe("text equivalent (T05.4-C)", () => {
  it("gives the map a localized accessible name", async () => {
    serve(p002());

    const { unmount } = renderDetails("p002");
    const section = await locationSection();
    expect(within(section).getByRole("group", { name: `Map of ${NAME}` })).toBe(
      section.querySelector(".leaflet-container"),
    );
    unmount();

    serve(p002());
    renderDetails("p002", "vi");
    await mapLoaded();
    expect(
      screen.getByRole("group", { name: /^Bản đồ vị trí / }),
    ).toBeInTheDocument();
  });

  it("follows the map with the address, coordinates and an OpenStreetMap link", async () => {
    serve(p002());

    renderDetails("p002");
    const section = await locationSection();

    const map = section.querySelector(".leaflet-container") as HTMLElement;
    const address = within(section).getByText(
      "2 Nguyễn Bỉnh Khiêm, phường Sài Gòn, Quận 1, TP.HCM",
    );
    const coordinates = within(section).getByText("10.78484, 106.70759");
    const link = within(section).getByRole("link", {
      name: `Open in OpenStreetMap – ${NAME}`,
    });
    expect(link).toHaveAttribute(
      "href",
      "https://www.openstreetmap.org/?mlat=10.78484&mlon=106.70759#map=17/10.78484/106.70759",
    );
    for (const element of [address, coordinates, link]) {
      expect(
        map.compareDocumentPosition(element) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
  });

  it("loads the marker icon from a bundled asset, not Leaflet's relative default", async () => {
    serve(p002());

    renderDetails("p002");
    const section = await locationSection();

    const marker = section.querySelector("img.leaflet-marker-icon");
    expect(marker).not.toBeNull();
    expect(marker!.getAttribute("src")).toMatch(/^\/.*marker-icon.*\.png$/);
    expect(marker).toHaveAttribute("alt", "");
  });
});

describe("no external calls (T05.4-D)", () => {
  it("sends no request apart from the place details", async () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch");
    serve(p054());

    renderDetails("p054");
    await locationSection();

    const urls = fetchSpy.mock.calls.map(([input]) =>
      input instanceof Request ? input.url : String(input),
    );
    expect(urls.length).toBeGreaterThan(0);
    for (const url of urls) {
      expect(url.startsWith(PLACES_BASE_URL)).toBe(true);
    }
  });
});
