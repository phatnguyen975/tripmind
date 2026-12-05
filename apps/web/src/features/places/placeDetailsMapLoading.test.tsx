import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { placeDetails, PLACES_BASE_URL } from "../../../tests/support/places";
import { server } from "../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { PlaceDetailsPage } from "./pages/PlaceDetailsPage";

// The map module is held back until the test releases it, so the page can be
// inspected while the map is still loading.
const gate = vi.hoisted(() => {
  let release!: () => void;
  const opened = new Promise<void>((resolve) => {
    release = resolve;
  });
  return { opened, release };
});

vi.mock("./ui/PlaceMap", async (importActual) => {
  await gate.opened;
  return importActual();
});

const ADDRESS = "2 Nguyễn Bỉnh Khiêm, phường Sài Gòn, Quận 1, TP.HCM";

function renderDetails(locale: "vi" | "en") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  server.use(
    http.get(`${PLACES_BASE_URL}/places/:placeId`, () =>
      HttpResponse.json(
        placeDetails("p002", {
          nameEn: "Museum of Vietnamese History",
          address: ADDRESS,
          location: {
            latitude: 10.78484,
            longitude: 106.70759,
            precision: "poi",
          },
        }),
      ),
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

describe("map loaded on demand (T05.12-C)", () => {
  it("shows the text equivalent and a placeholder of the map's size while the map loads", async () => {
    renderDetails("en");
    await screen.findByRole("heading", { level: 1 });
    const section = screen.getByRole("region", { name: "Location" });

    // The map module is still held back.
    expect(within(section).getByText(ADDRESS)).toBeVisible();
    expect(within(section).getByText("10.78484, 106.70759")).toBeVisible();
    const link = within(section).getByRole("link", {
      name: /^Open in OpenStreetMap/,
    });
    expect(section.querySelector(".leaflet-container")).toBeNull();
    const placeholder = within(section).getByRole("status");
    expect(placeholder).toHaveTextContent("Loading map…");
    expect(placeholder).toHaveClass("h-64");
    const textEquivalent = section.querySelector("dl");
    expect(placeholder.nextElementSibling).toBe(textEquivalent);

    gate.release();

    await waitFor(() =>
      expect(section.querySelector(".leaflet-container")).not.toBeNull(),
    );
    const map = section.querySelector(".leaflet-container") as HTMLElement;
    expect(within(section).queryByRole("status")).toBeNull();
    expect(map).toHaveClass("h-64");
    expect(map.nextElementSibling).toBe(textEquivalent);
    expect(
      within(section).getByRole("group", {
        name: "Map of Museum of Vietnamese History",
      }),
    ).toBe(map);
    expect(within(section).getByText(ADDRESS)).toBeVisible();
    expect(link).toBeVisible();
  });

  it("names the placeholder in Vietnamese", async () => {
    renderDetails("vi");
    await screen.findByRole("heading", { level: 1 });

    expect(
      await screen.findByRole("group", { name: /^Bản đồ vị trí / }),
    ).toBeInTheDocument();
  });
});
