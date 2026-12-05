import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { placeDetails, PLACES_BASE_URL } from "../../../tests/support/places";
import { server } from "../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider, useLocale } from "@/shared/i18n";
import { PlaceDetailsPage } from "./pages/PlaceDetailsPage";
import { placeMessages } from "./locales/messages";

// Every control of the map takes its name and title from the message
// resources, so none is named in English in the Vietnamese interface.

function LocaleSwitch() {
  const { setLocale } = useLocale();
  return (
    <>
      <button type="button" onClick={() => setLocale("en")}>
        to-en
      </button>
      <button type="button" onClick={() => setLocale("vi")}>
        to-vi
      </button>
    </>
  );
}

function renderDetails(locale: "vi" | "en") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  server.use(
    http.get(`${PLACES_BASE_URL}/places/:placeId`, () =>
      HttpResponse.json(placeDetails("p002")),
    ),
  );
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
          <LocaleSwitch />
          <PlaceDetailsPage
            httpClient={httpClient}
            placeId="p002"
            mapTileUrl="https://tiles.test/{z}/{x}/{y}.png"
          />
        </MemoryRouter>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

async function mapOf() {
  await screen.findByRole("heading", { level: 1 });
  await waitFor(() =>
    expect(document.querySelector(".leaflet-container")).not.toBeNull(),
  );
  return document.querySelector(".leaflet-container") as HTMLElement;
}

describe("localized names of the map controls (T05.11-A, T05.11-B)", () => {
  it("names the zoom buttons in Vietnamese from the message resources", async () => {
    renderDetails("vi");
    const map = await mapOf();

    const { mapZoomIn, mapZoomOut } = placeMessages.vi;
    expect(mapZoomIn).not.toBe("Zoom in");
    for (const name of [mapZoomIn, mapZoomOut]) {
      const button = within(map).getByRole("button", { name });
      expect(button).toHaveAttribute("title", name);
      expect(button).toHaveAttribute("aria-label", name);
    }
    expect(within(map).queryByRole("button", { name: "Zoom in" })).toBeNull();
    expect(within(map).queryByRole("button", { name: "Zoom out" })).toBeNull();
  });

  it("names the zoom buttons Zoom in and Zoom out in English", async () => {
    renderDetails("en");
    const map = await mapOf();

    for (const name of ["Zoom in", "Zoom out"]) {
      const button = within(map).getByRole("button", { name });
      expect(button).toHaveAttribute("title", name);
    }
    expect(placeMessages.en.mapZoomIn).toBe("Zoom in");
    expect(placeMessages.en.mapZoomOut).toBe("Zoom out");
  });

  it("localizes the title of the Leaflet link and keeps the attribution", async () => {
    renderDetails("vi");
    const map = await mapOf();

    const attribution = map.querySelector(
      ".leaflet-control-attribution",
    ) as HTMLElement;
    const leaflet = within(attribution).getByRole("link", { name: /Leaflet/ });
    expect(leaflet).toHaveAttribute("href", "https://leafletjs.com");
    expect(leaflet).toHaveAttribute("title", placeMessages.vi.mapLibraryTitle);
    expect(leaflet.getAttribute("title")).not.toMatch(/JavaScript library/);
    expect(attribution).toHaveTextContent("Những người đóng góp OpenStreetMap");
    expect(
      within(attribution).getByRole("link", { name: "OpenStreetMap" }),
    ).toHaveAttribute("href", "https://www.openstreetmap.org/copyright");
  });

  it("titles the Leaflet link in English", async () => {
    renderDetails("en");
    const map = await mapOf();

    expect(within(map).getByRole("link", { name: /Leaflet/ })).toHaveAttribute(
      "title",
      placeMessages.en.mapLibraryTitle,
    );
    expect(map.querySelector(".leaflet-control-attribution")).toHaveTextContent(
      "© OpenStreetMap contributors",
    );
  });

  it("updates every name when the language changes while the place is shown", async () => {
    const user = userEvent.setup();
    renderDetails("en");
    await mapOf();

    await act(async () => {
      await user.click(screen.getByRole("button", { name: "to-vi" }));
    });
    let map = await mapOf();
    expect(
      within(map).getByRole("button", { name: placeMessages.vi.mapZoomIn }),
    ).toBeInTheDocument();
    expect(within(map).getByRole("link", { name: /Leaflet/ })).toHaveAttribute(
      "title",
      placeMessages.vi.mapLibraryTitle,
    );

    await act(async () => {
      await user.click(screen.getByRole("button", { name: "to-en" }));
    });
    map = await mapOf();
    expect(
      within(map).getByRole("button", { name: "Zoom in" }),
    ).toBeInTheDocument();
    expect(within(map).getByRole("link", { name: /Leaflet/ })).toHaveAttribute(
      "title",
      placeMessages.en.mapLibraryTitle,
    );
  });
});
