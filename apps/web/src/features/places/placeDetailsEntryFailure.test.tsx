import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { placeDetails, PLACES_BASE_URL } from "../../../tests/support/places";
import { server } from "../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { PlaceDetailsEntry } from "./pages/PlaceDetailsEntry";

// The code of the details page cannot be loaded while `chunk.available` is
// false, as when its file is not served. Each import of the module reads it.
const chunk = vi.hoisted(() => ({ available: false, requests: 0 }));

vi.mock("./pages/PlaceDetailsPage", async (importActual) => {
  chunk.requests += 1;
  if (!chunk.available) {
    throw new Error("Failed to fetch dynamically imported module");
  }
  return importActual();
});

const COPY = {
  en: {
    notice: /could not be loaded/i,
    reload: "Try again",
    discover: "Back to Discover",
  },
  vi: {
    notice: /không tải được/i,
    reload: "Thử lại",
    discover: "Về trang khám phá",
  },
} as const;

function renderEntry(locale: "vi" | "en") {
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
        <MemoryRouter initialEntries={["/places/p002"]}>
          <header>Shell</header>
          <Routes>
            <Route
              path="/places/:placeId"
              element={
                <PlaceDetailsEntry
                  httpClient={httpClient}
                  placeId="p002"
                  mapTileUrl="https://tiles.test/{z}/{x}/{y}.png"
                />
              }
            />
            <Route path="/places" element={<h1>Discover page</h1>} />
          </Routes>
        </MemoryRouter>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("details page code that cannot be loaded (T05.13)", () => {
  beforeEach(() => {
    chunk.available = false;
    chunk.requests = 0;
    vi.spyOn(console, "error").mockImplementation(() => {});
  });

  it.each(["en", "vi"] as const)(
    "keeps the shell and shows a notice with a reload action and a link to Discover in %s (T05.13-A)",
    async (locale) => {
      const copy = COPY[locale];
      renderEntry(locale);

      const notice = await screen.findByRole("alert");
      expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
        copy.notice,
      );
      expect(screen.getByRole("heading", { level: 1 })).toHaveFocus();
      expect(
        within(notice).getByRole("button", { name: copy.reload }),
      ).toBeVisible();
      expect(
        within(notice).getByRole("link", { name: copy.discover }),
      ).toHaveAttribute("href", "/places");
      // The application shell stays in place and the page is not empty.
      expect(screen.getByText("Shell")).toBeVisible();
      expect(document.body).not.toBeEmptyDOMElement();
    },
  );

  it("opens Discover with the link of the notice (T05.13-B)", async () => {
    const user = userEvent.setup();
    renderEntry("en");
    await user.click(
      await screen.findByRole("link", { name: COPY.en.discover }),
    );

    expect(
      await screen.findByRole("heading", { name: "Discover page" }),
    ).toBeVisible();
  });

  // Last: once the code has loaded, the module stays loaded for later tests.
  it("brings the place back with the reload action once the code is available (T05.13-B)", async () => {
    const user = userEvent.setup();
    renderEntry("en");
    await user.click(
      await screen.findByRole("button", { name: COPY.en.reload }),
    );
    // The reload that fails again keeps the notice.
    expect(
      await screen.findByRole("button", { name: COPY.en.reload }),
    ).toBeVisible();
    expect(screen.getByRole("alert")).toBeVisible();
    expect(chunk.requests).toBe(2);

    chunk.available = true;
    await user.click(screen.getByRole("button", { name: COPY.en.reload }));

    expect(
      await screen.findByRole("heading", { level: 1, name: "Place p002" }),
    ).toBeVisible();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByText("Shell")).toBeVisible();
  });
});
