import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  placeDetails,
  PLACES_BASE_URL,
  pricedOption,
  weeklyHours,
} from "../../../tests/support/places";
import { server } from "../../../tests/support/server";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { PlaceDetailsPage } from "./pages/PlaceDetailsPage";

function renderDetails(placeId: string, locale: "vi" | "en" = "vi") {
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
            mapTileUrl="https://tiles.test/{z}/{x}/{y}.png"
          />
        </MemoryRouter>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

function serve(body: Record<string, unknown>, delayMs = 0) {
  const requests: Request[] = [];
  server.use(
    http.get(`${PLACES_BASE_URL}/places/:placeId`, async ({ request }) => {
      requests.push(request);
      if (delayMs) await new Promise((resolve) => setTimeout(resolve, delayMs));
      return HttpResponse.json(body);
    }),
  );
  return requests;
}

const p002 = () =>
  placeDetails("p002", {
    nameVi: "Bảo tàng Lịch sử Thành phố Hồ Chí Minh",
    nameEn: "Museum of Vietnamese History - Ho Chi Minh City",
    district: "Quận 1",
    address: "2 Nguyễn Bỉnh Khiêm, phường Sài Gòn, Quận 1, TP.HCM",
    description: "Bảo tàng lịch sử đặt trong tòa nhà kiến trúc Đông Dương.",
    listedVisitPriceVnd: 60000,
    priceLevel: 2,
    weeklyHours: weeklyHours({
      mon: [],
      tue: [
        { opens: "08:00", closes: "11:30" },
        { opens: "13:00", closes: "17:00" },
      ],
    }),
    openingHoursNote: "Quầy vé đóng lúc 16:30.",
    pricedOptions: [],
    sources: [
      {
        url: "https://www.example.org/history-museum",
        covers: ["address", "hours", "parking"],
      },
      { url: "https://commons.example.org/p002", covers: ["prices"] },
    ],
    checkedOn: "2026-11-24",
  });

describe("place facts (T05.2-A)", () => {
  it("shows the name, chips, description, address, price and sources in English", async () => {
    serve(p002());

    renderDetails("p002", "en");

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Museum of Vietnamese History - Ho Chi Minh City",
      }),
    ).toBeVisible();
    expect(
      screen.getByText("Bảo tàng Lịch sử Thành phố Hồ Chí Minh"),
    ).toHaveAttribute("lang", "vi");
    expect(screen.getByText("Museums")).toBeVisible();
    expect(screen.getByText("Quận 1")).toBeVisible();
    expect(screen.getByText("Level 2 of 4, ₫50k–₫150k")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Bảo tàng lịch sử đặt trong tòa nhà kiến trúc Đông Dương.",
      ),
    ).toHaveAttribute("lang", "vi");
    expect(
      screen.getByText("2 Nguyễn Bỉnh Khiêm, phường Sài Gòn, Quận 1, TP.HCM"),
    ).toBeVisible();
    expect(screen.getByText("₫60,000")).toBeVisible();
  });

  it("lists each source with its localized topics and the check date", async () => {
    serve(p002());

    renderDetails("p002", "en");
    await screen.findByRole("heading", { level: 1 });

    const sources = screen.getByRole("region", { name: "Sources" });
    const first = within(sources).getByRole("link", {
      name: "example.org",
    });
    expect(first).toHaveAttribute(
      "href",
      "https://www.example.org/history-museum",
    );
    expect(within(sources).getByText("address, opening hours")).toBeVisible();
    expect(within(sources).getByText("prices")).toBeVisible();
    const checked = within(sources).getByText("November 24, 2026");
    expect(checked.closest("time")).toHaveAttribute("datetime", "2026-11-24");
    expect(within(sources).getByText(/Checked on/)).toBeVisible();
    expect(within(sources).getByText("Data hcm-r1")).toBeVisible();
  });

  it("shows the Vietnamese labels and price when the language is Vietnamese", async () => {
    serve(p002());

    renderDetails("p002", "vi");

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Bảo tàng Lịch sử Thành phố Hồ Chí Minh",
      }),
    ).toBeVisible();
    expect(
      screen.getByText("Museum of Vietnamese History - Ho Chi Minh City"),
    ).toHaveAttribute("lang", "en");
    expect(screen.getByText("Mức 2 trên 4, 50k–150k")).toBeInTheDocument();
    // Testing Library normalizes the non-breaking space to a plain one.
    expect(screen.getByText("60.000 ₫")).toBeVisible();
    expect(screen.getByText("24 tháng 11, 2026")).toBeVisible();
  });

  it("shows a free listed price as Free", async () => {
    serve(placeDetails("p050", { listedVisitPriceVnd: 0 }));

    renderDetails("p050", "en");
    await screen.findByRole("heading", { level: 1 });

    const prices = screen.getByRole("region", { name: "Prices" });
    expect(within(prices).getAllByText("Free")[0]).toBeVisible();
  });
});

describe("opening hours (T05.2-B)", () => {
  beforeEach(() => {
    // Monday 20:00 UTC is already Tuesday in Ho Chi Minh City.
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-12-07T20:00:00Z"));
  });
  afterEach(() => vi.useRealTimers());

  it("shows a two-column table of every weekday with breaks and closed days", async () => {
    serve(p002());

    renderDetails("p002", "en");
    await screen.findByRole("heading", { level: 1 });

    const hours = screen.getByRole("region", { name: "Opening hours" });
    const rows = within(hours).getAllByRole("row");
    expect(rows).toHaveLength(7);
    for (const row of rows) {
      expect(within(row).getAllByRole("cell")).toHaveLength(1);
      expect(within(row).getAllByRole("rowheader")).toHaveLength(1);
    }
    expect(
      rows.map((row) => within(row).getByRole("rowheader").textContent),
    ).toEqual(expect.arrayContaining(["Monday", "Tuesday", "Sunday"]));
    expect(within(rows[0]).getByRole("cell")).toHaveTextContent("Closed");
    expect(within(rows[1]).getByRole("cell")).toHaveTextContent(
      "08:00–11:30, 13:00–17:00",
    );
    expect(
      within(hours).getByText("Gaps between periods are breaks."),
    ).toBeVisible();
  });

  it("marks the current Ho Chi Minh City weekday", async () => {
    serve(p002());

    renderDetails("p002", "en");
    await screen.findByRole("heading", { level: 1 });

    const hours = screen.getByRole("region", { name: "Opening hours" });
    const current = within(hours)
      .getAllByRole("row")
      .filter((row) => row.getAttribute("aria-current") === "date");
    expect(current).toHaveLength(1);
    expect(within(current[0]).getByRole("rowheader")).toHaveTextContent(
      "Tuesday",
    );
    expect(within(current[0]).getByText("(Today)")).toBeInTheDocument();
  });

  it("labels a closing time after 24:00 as the next day", async () => {
    serve(
      placeDetails("p098", {
        weeklyHours: weeklyHours({
          sun: [{ opens: "18:00", closes: "26:00" }],
        }),
      }),
    );

    renderDetails("p098", "en");
    await screen.findByRole("heading", { level: 1 });

    expect(screen.getByText("18:00–02:00 (next day)")).toBeVisible();
  });

  it("shows the hours note when present and omits it otherwise", async () => {
    serve(p002());
    const { unmount } = renderDetails("p002", "en");
    const note = await screen.findByText("Quầy vé đóng lúc 16:30.");
    expect(note).toHaveAttribute("lang", "vi");
    unmount();

    serve(placeDetails("p003", { openingHoursNote: null }));
    renderDetails("p003", "en");
    await screen.findByRole("heading", { level: 1 });
    expect(screen.queryByText("Quầy vé đóng lúc 16:30.")).toBeNull();
  });

  it("omits the break note when no day has a break", async () => {
    serve(placeDetails("p003"));

    renderDetails("p003", "en");
    await screen.findByRole("heading", { level: 1 });

    expect(screen.queryByText("Gaps between periods are breaks.")).toBeNull();
  });
});

describe("names and type labels (T05.2-C)", () => {
  const p109 = () =>
    placeDetails("p109", {
      nameVi: "Bún riêu Gánh Bến Thành - Lê Thánh Tôn",
      nameEn: null,
      type: { code: "street_food", labelVi: "Ẩm thực đường phố" },
    });

  it("falls back to the Vietnamese name in English and shows no second name", async () => {
    serve(p109());

    renderDetails("p109", "en");

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Bún riêu Gánh Bến Thành - Lê Thánh Tôn",
      }),
    ).toBeVisible();
    expect(screen.getByText("Street food")).toBeVisible();
    expect(
      screen.getAllByText("Bún riêu Gánh Bến Thành - Lê Thánh Tôn"),
    ).toHaveLength(1);
  });

  it("uses the release's Vietnamese type label in Vietnamese", async () => {
    serve(p109());

    renderDetails("p109", "vi");

    await screen.findByRole("heading", {
      level: 1,
      name: "Bún riêu Gánh Bến Thành - Lê Thánh Tôn",
    });
    expect(screen.getByText("Ẩm thực đường phố")).toBeVisible();
  });
});

describe("priced options (T05.2-D)", () => {
  const p900 = () =>
    placeDetails("p900", {
      pricedOptions: [
        pricedOption("m901", {
          name: "Vé tham quan người lớn",
          kind: "ticket",
          priceVnd: 60000,
          visitChargeRelation: "coversVisit",
        }),
        pricedOption("m902", {
          name: "Nước suối",
          kind: "drink",
          priceVnd: 15000,
          visitChargeRelation: "addOn",
        }),
        pricedOption("m903", {
          name: "Phí chụp ảnh chuyên nghiệp",
          kind: "service",
          priceVnd: 100000,
          visitChargeRelation: "unresolved",
        }),
      ],
    });

  it("lists each option with its name, kind, price and relation", async () => {
    serve(p900());

    renderDetails("p900", "en");
    await screen.findByRole("heading", { level: 1 });

    const list = screen.getByRole("list", {
      name: "Tickets, items and services",
    });
    const items = within(list).getAllByRole("listitem");
    expect(items).toHaveLength(3);
    expect(items[0]).toHaveTextContent("Vé tham quan người lớn");
    expect(items[0]).toHaveTextContent("Ticket");
    expect(items[0]).toHaveTextContent("₫60,000");
    expect(items[0]).toHaveTextContent("Replaces admission");
    expect(items[1]).toHaveTextContent("Nước suối");
    expect(items[1]).toHaveTextContent("Drink");
    expect(items[1]).toHaveTextContent("₫15,000");
    expect(items[1]).toHaveTextContent("Charged separately");
  });

  it("marks an unresolved option with a pending chip saying it is unavailable for planning", async () => {
    serve(p900());

    renderDetails("p900", "en");
    await screen.findByRole("heading", { level: 1 });

    const list = screen.getByRole("list", {
      name: "Tickets, items and services",
    });
    const [, , unresolved] = within(list).getAllByRole("listitem");
    const chip = within(unresolved).getByText("Not available for planning");
    expect(chip.className).toContain("--pending");
    const [first] = within(list).getAllByRole("listitem");
    expect(within(first).queryByText("Not available for planning")).toBeNull();
  });

  it("shows a free option as Free", async () => {
    serve(
      placeDetails("p901", {
        pricedOptions: [pricedOption("m1", { priceVnd: 0 })],
      }),
    );

    renderDetails("p901", "en");
    await screen.findByRole("heading", { level: 1 });

    const list = screen.getByRole("list", {
      name: "Tickets, items and services",
    });
    expect(within(list).getByText("Free")).toBeVisible();
  });

  it("lists only the options in the response and says when there are none", async () => {
    serve(placeDetails("p019", { pricedOptions: [] }));

    renderDetails("p019", "en");
    await screen.findByRole("heading", { level: 1 });

    expect(
      screen.queryByRole("list", { name: "Tickets, items and services" }),
    ).toBeNull();
    expect(screen.getByText("No checked prices yet.")).toBeVisible();
  });
});

describe("arrival (T05.2-E)", () => {
  it("shows a loading state, then moves focus to the heading and names the place in the title", async () => {
    serve(p002(), 50);

    renderDetails("p002", "en");

    expect(screen.getByRole("status")).toHaveTextContent(
      "Loading place details…",
    );
    expect(document.title).toBe("Loading place details… · TripMind");
    const heading = await screen.findByRole("heading", { level: 1 });
    expect(heading).toHaveFocus();
    expect(document.title).toBe(
      "Museum of Vietnamese History - Ho Chi Minh City · TripMind",
    );
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("reads the place without credentials", async () => {
    const requests = serve(p002());

    renderDetails("p002", "en");
    await screen.findByRole("heading", { level: 1 });

    expect(requests).toHaveLength(1);
    expect(requests[0].headers.get("Authorization")).toBeNull();
  });
});
