import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { describe, expect, it } from "vitest";
import {
  filterOptions,
  PLACES_BASE_URL,
  problemBody,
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

const staleCursor = () =>
  HttpResponse.json(problemBody("stale-place-cursor", 400), { status: 400 });
const unavailable = () =>
  HttpResponse.json(problemBody("places-unavailable", 503), { status: 503 });
const serverError = () =>
  HttpResponse.json(problemBody("internal-error", 500), { status: 500 });

function serve(
  respond: (params: URLSearchParams, call: number) => Response,
  optionsRespond: () => Response = () => HttpResponse.json(filterOptions()),
) {
  const searches: URLSearchParams[] = [];
  const optionRequests: number[] = [];
  server.use(
    http.get(`${PLACES_BASE_URL}/place-filter-options`, () => {
      optionRequests.push(optionRequests.length);
      return optionsRespond();
    }),
    http.get(`${PLACES_BASE_URL}/places`, ({ request }) => {
      const params = new URL(request.url).searchParams;
      searches.push(params);
      return respond(params, searches.length);
    }),
  );
  return { searches, optionRequests };
}

function ids(first: number, count: number) {
  return Array.from(
    { length: count },
    (_, index) => `p${String(first + index).padStart(3, "0")}`,
  );
}

const cards = () => screen.getAllByRole("link", { name: /^Địa điểm p/ });
const announcer = () => screen.getByTestId("place-announcer");

async function showMore(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole("button", { name: "Xem thêm" }));
}

describe("Release change (T04.4-A)", () => {
  it("keeps the loaded cards, focuses a notice and restarts on the new release", async () => {
    const user = userEvent.setup();
    const { searches } = serve((_params, call) => {
      if (call === 2) return staleCursor();
      return HttpResponse.json(
        call === 1
          ? searchPage(ids(1, 20), "c1")
          : searchPage(["p500"], null, "hcm-r2"),
      );
    });

    renderDiscover("/places?q=cafe&type=museum");
    await screen.findByRole("link", { name: "Địa điểm p001" });
    expect(screen.getByText("Dữ liệu hcm-r1")).toBeVisible();

    await showMore(user);

    const notice = await screen.findByRole("group", {
      name: "Danh sách địa điểm vừa được cập nhật",
    });
    expect(notice).toHaveFocus();
    expect(cards()).toHaveLength(20);
    expect(
      screen.queryByRole("button", { name: "Xem thêm" }),
    ).not.toBeInTheDocument();

    await user.click(
      within(notice).getByRole("button", { name: "Tải lại từ đầu" }),
    );

    expect(
      await screen.findByRole("link", { name: "Địa điểm p500" }),
    ).toBeVisible();
    expect(screen.getByText("Dữ liệu hcm-r2")).toBeVisible();
    expect(cards()).toHaveLength(1);
    expect(searches).toHaveLength(3);
    expect(searches[2].get("cursor")).toBeNull();
    expect(searches[2].get("q")).toBe("cafe");
    expect(searches[2].getAll("type")).toEqual(["museum"]);
    expect(
      screen.queryByRole("group", {
        name: "Danh sách địa điểm vừa được cập nhật",
      }),
    ).not.toBeInTheDocument();
  });
});

describe("Unavailable first page (T04.4-B)", () => {
  it("shows the unavailable notice, not the no-match panel, and recovers with Try again", async () => {
    const user = userEvent.setup();
    serve((_params, call) =>
      call === 1 ? unavailable() : HttpResponse.json(searchPage(ids(1, 2))),
    );

    renderDiscover();

    const notice = await screen.findByRole("group", {
      name: "Tạm thời chưa xem được địa điểm",
    });
    expect(
      screen.queryByRole("heading", { name: "Không có địa điểm phù hợp" }),
    ).not.toBeInTheDocument();

    await user.click(within(notice).getByRole("button", { name: "Thử lại" }));

    expect(
      await screen.findByRole("link", { name: "Địa điểm p001" }),
    ).toBeVisible();
    expect(
      screen.queryByRole("group", { name: "Tạm thời chưa xem được địa điểm" }),
    ).toBeNull();
  });
});

describe("Unavailable continuation (T04.4-C)", () => {
  it("keeps the loaded cards, shows the unavailable notice and retries the same continuation", async () => {
    const user = userEvent.setup();
    const { searches } = serve((_params, call) => {
      if (call === 1) return HttpResponse.json(searchPage(ids(1, 20), "c1"));
      if (call === 2) return unavailable();
      return HttpResponse.json(searchPage(ids(21, 3), null));
    });

    renderDiscover();
    await screen.findByRole("link", { name: "Địa điểm p001" });
    await showMore(user);

    const notice = await screen.findByRole("group", {
      name: "Tạm thời chưa xem được địa điểm",
    });
    expect(notice).toHaveFocus();
    expect(cards()).toHaveLength(20);
    expect(
      screen.queryByRole("group", {
        name: "Danh sách địa điểm vừa được cập nhật",
      }),
    ).not.toBeInTheDocument();

    await user.click(within(notice).getByRole("button", { name: "Thử lại" }));

    await waitFor(() => expect(cards()).toHaveLength(23));
    expect(searches[2].get("cursor")).toBe("c1");
    expect(screen.getByRole("link", { name: "Địa điểm p021" })).toHaveFocus();
    expect(
      screen.queryByRole("group", { name: "Tạm thời chưa xem được địa điểm" }),
    ).toBeNull();
    expect(
      screen.getByText("Đã hiển thị tất cả địa điểm phù hợp."),
    ).toBeVisible();
  });
});

describe("Unavailable filter options (T04.4-D)", () => {
  it("shows the unavailable state in place of the filter controls and keeps the results usable", async () => {
    const user = userEvent.setup();
    let optionCalls = 0;
    const { optionRequests } = serve(
      () => HttpResponse.json(searchPage(ids(1, 2))),
      () =>
        ++optionCalls === 1
          ? unavailable()
          : HttpResponse.json(filterOptions()),
    );

    renderDiscover();

    const notice = await screen.findByRole("group", {
      name: "Tạm thời chưa xem được địa điểm",
    });
    expect(screen.queryByRole("group", { name: "Loại địa điểm" })).toBeNull();
    expect(
      await screen.findByRole("link", { name: "Địa điểm p001" }),
    ).toBeVisible();

    await user.click(within(notice).getByRole("button", { name: "Thử lại" }));

    expect(
      await screen.findByRole("group", { name: "Loại địa điểm" }),
    ).toBeVisible();
    expect(optionRequests).toHaveLength(2);
    expect(screen.getAllByRole("link", { name: /^Địa điểm p/ })).toHaveLength(
      2,
    );
  });

  it("shows the same state inside the filter dialog", async () => {
    const user = userEvent.setup();
    serve(
      () => HttpResponse.json(searchPage(ids(1, 2))),
      () => unavailable(),
    );

    renderDiscover("/places", { layout: "narrow" });
    await screen.findByRole("link", { name: "Địa điểm p001" });

    await user.click(screen.getByRole("button", { name: /^Bộ lọc/ }));

    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByRole("group", {
        name: "Tạm thời chưa xem được địa điểm",
      }),
    ).toBeVisible();
  });
});

describe("Errors (T04.4-E)", () => {
  it("shows a localized error with Try again for a 500 and keeps the keyword, filters and address", async () => {
    const user = userEvent.setup();
    serve((_params, call) =>
      call === 1 ? serverError() : HttpResponse.json(searchPage(ids(1, 1))),
    );

    renderDiscover("/places?q=cafe&type=museum");

    const notice = await screen.findByRole("group", {
      name: "Không tải được địa điểm",
    });
    expect(screen.getByRole("searchbox")).toHaveValue("cafe");
    const typeToggle = screen.getByRole("button", { name: "Loại địa điểm" });
    if (typeToggle.getAttribute("aria-expanded") === "false") {
      await user.click(typeToggle);
    }
    expect(screen.getByRole("checkbox", { name: "Bảo tàng" })).toBeChecked();
    expect(screen.getByTestId("address")).toHaveTextContent(
      "?q=cafe&type=museum",
    );

    await user.click(within(notice).getByRole("button", { name: "Thử lại" }));

    expect(
      await screen.findByRole("link", { name: "Địa điểm p001" }),
    ).toBeVisible();
    expect(screen.getByTestId("address")).toHaveTextContent(
      "?q=cafe&type=museum",
    );
  });

  it("treats a network failure like a server error", async () => {
    serve((_params, call) =>
      call === 1
        ? HttpResponse.error()
        : HttpResponse.json(searchPage(ids(1, 1))),
    );

    renderDiscover();

    expect(
      await screen.findByRole("group", { name: "Không tải được địa điểm" }),
    ).toBeVisible();
  });

  it("treats a rejected search as an error and leaves the address unchanged", async () => {
    serve(() =>
      HttpResponse.json(
        problemBody("invalid-place-query", 400, {
          invalidParameters: [
            { name: "type", code: "unknownValue", message: "Unknown type." },
          ],
        }),
        { status: 400 },
      ),
    );

    renderDiscover("/places?type=unknown");

    expect(
      await screen.findByRole("group", { name: "Không tải được địa điểm" }),
    ).toBeVisible();
    expect(screen.getByTestId("address")).toHaveTextContent("?type=unknown");
  });

  it("replaces Show more with a focused error for a failed continuation and retries it", async () => {
    const user = userEvent.setup();
    const { searches } = serve((_params, call) => {
      if (call === 1) return HttpResponse.json(searchPage(ids(1, 20), "c1"));
      if (call === 2) return serverError();
      return HttpResponse.json(searchPage(ids(21, 2), null));
    });

    renderDiscover();
    await screen.findByRole("link", { name: "Địa điểm p001" });
    await showMore(user);

    const notice = await screen.findByRole("group", {
      name: "Không tải được địa điểm",
    });
    expect(notice).toHaveFocus();
    expect(cards()).toHaveLength(20);

    await user.click(within(notice).getByRole("button", { name: "Thử lại" }));

    await waitFor(() => expect(cards()).toHaveLength(22));
    expect(searches[2].get("cursor")).toBe("c1");
  });

  it("shows the notices in English", async () => {
    const user = userEvent.setup();
    serve((_params, call) =>
      call === 1
        ? HttpResponse.json(searchPage(ids(1, 20), "c1"))
        : staleCursor(),
    );

    renderDiscover("/places", { locale: "en" });
    await screen.findByRole("link", { name: "Place p001" });
    await user.click(await screen.findByRole("button", { name: "Show more" }));

    const notice = await screen.findByRole("group", {
      name: "The place list has just been updated",
    });
    expect(
      within(notice).getByRole("button", { name: "Start again" }),
    ).toBeVisible();
  });
});

describe("Live announcements (T04.4-F)", () => {
  it("announces the result count after a search without moving focus", async () => {
    const user = userEvent.setup();
    serve((params) =>
      HttpResponse.json(
        params.get("q") === "zzz" ? searchPage([]) : searchPage(ids(1, 3)),
      ),
    );

    renderDiscover();
    await screen.findByRole("link", { name: "Địa điểm p001" });
    expect(announcer()).toHaveAttribute("aria-live", "polite");
    await waitFor(() =>
      expect(announcer()).toHaveTextContent(
        "Đã cập nhật kết quả: 3 địa điểm đầu tiên.",
      ),
    );

    await user.type(screen.getByRole("searchbox"), "zzz");
    const button = screen.getByRole("button", { name: "Tìm" });
    await user.click(button);

    await waitFor(() =>
      expect(announcer()).toHaveTextContent("Không có địa điểm phù hợp"),
    );
    expect(button).toHaveFocus();
  });

  it("announces appended pages and failures", async () => {
    const user = userEvent.setup();
    serve((_params, call) => {
      if (call === 1) return HttpResponse.json(searchPage(ids(1, 20), "c1"));
      if (call === 2) return HttpResponse.json(searchPage(ids(21, 4), "c2"));
      return unavailable();
    });

    renderDiscover();
    await screen.findByRole("link", { name: "Địa điểm p001" });

    await showMore(user);
    await waitFor(() =>
      expect(announcer()).toHaveTextContent("Đã tải thêm 4 địa điểm."),
    );

    await showMore(user);
    await waitFor(() =>
      expect(announcer()).toHaveTextContent("Tạm thời chưa xem được địa điểm"),
    );
  });

  it("announces in English", async () => {
    serve(() => HttpResponse.json(searchPage(ids(1, 2))));

    renderDiscover("/places", { locale: "en" });

    await waitFor(() =>
      expect(announcer()).toHaveTextContent("Results updated: first 2 places."),
    );
  });
});
