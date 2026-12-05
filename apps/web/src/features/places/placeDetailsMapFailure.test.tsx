import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { placeDetails, PLACES_BASE_URL } from "../../../tests/support/places";
import { server } from "../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { PlaceDetailsPage } from "./pages/PlaceDetailsPage";

// The map code cannot be loaded, as when its file is not served.
vi.mock("./ui/PlaceMap", () => {
  throw new Error("Failed to fetch dynamically imported module");
});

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

describe("map that cannot be loaded (T05.12-D)", () => {
  it.each([
    ["en", "The map could not be loaded.", "Open in OpenStreetMap"],
    ["vi", "Không tải được bản đồ.", "Mở trong OpenStreetMap"],
  ] as const)(
    "keeps the text equivalent and shows a notice in %s",
    async (locale, notice, openInOsm) => {
      vi.spyOn(console, "error").mockImplementation(() => {});
      renderDetails(locale);
      await screen.findByRole("heading", { level: 1 });

      const section = await screen.findByRole("region", {
        name: locale === "en" ? "Location" : "Vị trí",
      });
      expect(await within(section).findByText(notice)).toBeVisible();
      expect(
        within(section).getByRole("link", {
          name: new RegExp(`^${openInOsm}`),
        }),
      ).toBeVisible();
      expect(section.querySelector("dl")).not.toBeNull();
      expect(section.querySelector(".leaflet-container")).toBeNull();
      expect(within(section).queryByRole("status")).toBeNull();
      // The rest of the page stays usable.
      expect(
        screen.getByRole("link", {
          name: locale === "en" ? /Back to results/ : /Quay lại/,
        }),
      ).toBeVisible();
      expect(screen.getByRole("heading", { level: 1 })).toBeVisible();
    },
  );
});
