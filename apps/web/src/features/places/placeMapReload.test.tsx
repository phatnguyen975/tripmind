import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { placeDetails, PLACES_BASE_URL } from "../../../tests/support/places";
import { server } from "../../../tests/support/server";

// The map code cannot be loaded while `chunk.available` is false, as when its
// file is not served. Each import of the module reads it.
const chunk = vi.hoisted(() => ({ available: false, requests: 0 }));

// Registered again for every test, because a mock keeps the module it has
// returned once, and each test needs the map to be not loaded yet.
function mockMapCode() {
  vi.doMock("./ui/PlaceMap", async (importActual) => {
    chunk.requests += 1;
    if (!chunk.available) {
      throw new Error("Failed to fetch dynamically imported module");
    }
    return importActual();
  });
}

const COPY = {
  en: {
    notice: "The map could not be loaded.",
    retry: "Try again",
    location: "Location",
    back: /Back to results/,
  },
  vi: {
    notice: "Không tải được bản đồ.",
    retry: "Thử lại",
    location: "Vị trí",
    back: /Quay lại/,
  },
} as const;

// Every test starts with modules that have not loaded the map yet, so the order
// of the tests does not matter.
async function loadModules() {
  const [{ createHttpClient, createSessionManager }, i18n, page] =
    await Promise.all([
      import("@/shared/api"),
      import("@/shared/i18n"),
      import("./pages/PlaceDetailsPage"),
    ]);
  return {
    createHttpClient,
    createSessionManager,
    LocaleProvider: i18n.LocaleProvider,
    PlaceDetailsPage: page.PlaceDetailsPage,
  };
}

async function renderDetails(locale: "vi" | "en") {
  const {
    createHttpClient,
    createSessionManager,
    LocaleProvider,
    PlaceDetailsPage,
  } = await loadModules();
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

async function locationSection(locale: "vi" | "en") {
  await screen.findByRole("heading", { level: 1 });
  return screen.findByRole("region", { name: COPY[locale].location });
}

describe("map that loads again after a failed load (T05.16)", () => {
  beforeEach(() => {
    vi.resetModules();
    mockMapCode();
    chunk.available = false;
    chunk.requests = 0;
    vi.spyOn(console, "error").mockImplementation(() => {});
  });

  it.each(["en", "vi"] as const)(
    "keeps the notice after a failed retry and the rest of the page usable in %s (T05.16-C)",
    async (locale) => {
      const copy = COPY[locale];
      const user = userEvent.setup();
      await renderDetails(locale);
      const section = await locationSection(locale);
      expect(await within(section).findByText(copy.notice)).toBeVisible();

      await user.click(
        within(section).getByRole("button", { name: copy.retry }),
      );

      expect(await within(section).findByText(copy.notice)).toBeVisible();
      expect(
        within(section).getByRole("button", { name: copy.retry }),
      ).toBeVisible();
      expect(chunk.requests).toBe(2);
      expect(section.querySelector("dl")).not.toBeNull();
      expect(section.querySelector(".leaflet-container")).toBeNull();
      expect(screen.getByRole("link", { name: copy.back })).toBeVisible();
    },
  );

  it.each(["en", "vi"] as const)(
    "opens the place again with the map once the code is available, without reloading in %s (T05.16-B)",
    async (locale) => {
      const first = await renderDetails(locale);
      const section = await locationSection(locale);
      expect(
        await within(section).findByText(COPY[locale].notice),
      ).toBeVisible();
      first.unmount();

      chunk.available = true;
      await renderDetails(locale);
      const again = await locationSection(locale);

      await waitFor(() =>
        expect(again.querySelector(".leaflet-container")).not.toBeNull(),
      );
      expect(within(again).queryByText(COPY[locale].notice)).toBeNull();
    },
  );

  it.each(["en", "vi"] as const)(
    "mounts the map on the same page with Try again once the code is available in %s (T05.16-A)",
    async (locale) => {
      const copy = COPY[locale];
      const user = userEvent.setup();
      chunk.available = false;
      await renderDetails(locale);
      const section = await locationSection(locale);
      expect(await within(section).findByText(copy.notice)).toBeVisible();

      chunk.available = true;
      await user.click(
        within(section).getByRole("button", { name: copy.retry }),
      );

      await waitFor(() =>
        expect(section.querySelector(".leaflet-container")).not.toBeNull(),
      );
      expect(
        section.querySelector(".leaflet-control-attribution"),
      ).not.toBeNull();
      expect(within(section).queryByText(copy.notice)).toBeNull();
      expect(
        within(section).queryByRole("button", { name: copy.retry }),
      ).toBeNull();
    },
  );
});
