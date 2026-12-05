import { describe, expect, it } from "vitest";
import {
  pricedOption as pricedOptionFixture,
  weeklyHours,
} from "../../../../tests/support/places";
import {
  formatCheckedDate,
  formatPeriod,
  formatVnd,
  isApproximateLocation,
  listedPriceText,
  presentPricedOption,
  sourceHostname,
  sourceTopicLabels,
  weeklyHoursRows,
} from "./placeDetailsPresentation";
import { WEEKDAYS } from "./discoveryQuery";
import type { PlaceDetails, PricedOption } from "./placeSchema";

function pricedOption(
  id: string,
  overrides: Record<string, unknown> = {},
): PricedOption {
  return pricedOptionFixture(id, overrides) as PricedOption;
}

const NBSP = " ";
const p002Hours: PlaceDetails["weeklyHours"] = weeklyHours({
  mon: [],
  tue: [
    { opens: "08:00", closes: "11:30" },
    { opens: "13:00", closes: "17:00" },
  ],
}) as PlaceDetails["weeklyHours"];

describe("weekly hours (T05.1-C)", () => {
  it("lists Monday to Sunday in order with localized day names", () => {
    const vi = weeklyHoursRows(p002Hours, "vi");
    const en = weeklyHoursRows(p002Hours, "en");

    expect(vi.map((row) => row.weekday)).toEqual([...WEEKDAYS]);
    expect(WEEKDAYS[0]).toBe("mon");
    expect(vi.map((row) => row.dayLabel)).toEqual([
      "Thứ Hai",
      "Thứ Ba",
      "Thứ Tư",
      "Thứ Năm",
      "Thứ Sáu",
      "Thứ Bảy",
      "Chủ Nhật",
    ]);
    expect(en[6].dayLabel).toBe("Sunday");
  });

  it("marks a weekday with no periods as closed", () => {
    const [monday] = weeklyHoursRows(p002Hours, "vi");
    const [mondayEn] = weeklyHoursRows(p002Hours, "en");

    expect(monday).toMatchObject({
      closed: true,
      periods: [],
      text: "Đóng cửa",
    });
    expect(mondayEn.text).toBe("Closed");
  });

  it("keeps a break as two separate periods", () => {
    const tuesday = weeklyHoursRows(p002Hours, "en")[1];

    expect(tuesday.closed).toBe(false);
    expect(tuesday.periods).toEqual(["08:00–11:30", "13:00–17:00"]);
    expect(tuesday.text).toBe("08:00–11:30, 13:00–17:00");
  });

  it("shows a closing time after 24:00 as the next morning with a label", () => {
    const late = { opens: "18:00", closes: "26:00" };

    expect(formatPeriod(late, "vi")).toBe("18:00–02:00 (hôm sau)");
    expect(formatPeriod(late, "en")).toBe("18:00–02:00 (next day)");
    expect(formatPeriod({ opens: "00:00", closes: "48:00" }, "en")).toBe(
      "00:00–00:00 (next day)",
    );
  });

  it("shows a closing time of exactly 24:00 as midnight without a label", () => {
    expect(formatPeriod({ opens: "09:00", closes: "24:00" }, "en")).toBe(
      "09:00–00:00",
    );
  });

  it("marks the current Ho Chi Minh City weekday, whatever the browser zone", () => {
    // Monday 20:00 UTC is already Tuesday 03:00 in Ho Chi Minh City.
    const now = new Date("2026-12-07T20:00:00Z");
    const rows = weeklyHoursRows(p002Hours, "en", now);

    expect(rows.filter((row) => row.isToday).map((row) => row.weekday)).toEqual(
      ["tue"],
    );
  });

  it("marks the current weekday from the clock when no time is given", () => {
    const rows = weeklyHoursRows(p002Hours, "vi");

    expect(rows.filter((row) => row.isToday)).toHaveLength(1);
  });
});

describe("prices (T05.1-D)", () => {
  it("formats whole VND with the locale's grouping", () => {
    expect(formatVnd(60000, "vi")).toBe(`60.000${NBSP}₫`);
    expect(formatVnd(1250000, "vi")).toBe(`1.250.000${NBSP}₫`);
    expect(formatVnd(60000, "en")).toBe("₫60,000");
    expect(formatVnd(1250000, "en")).toBe("₫1,250,000");
    expect(formatVnd(500, "en")).toBe("₫500");
  });

  it("shows a free listed price and free options as Free", () => {
    expect(listedPriceText(0, "vi")).toBe("Miễn phí");
    expect(listedPriceText(0, "en")).toBe("Free");
    expect(listedPriceText(60000, "en")).toBe("₫60,000");
    expect(
      presentPricedOption(pricedOption("m1", { priceVnd: 0 }), "en").priceText,
    ).toBe("Free");
  });

  it.each([
    ["ticket", "Vé", "Ticket"],
    ["food", "Món ăn", "Food"],
    ["drink", "Đồ uống", "Drink"],
    ["service", "Dịch vụ", "Service"],
  ])("labels a %s option in both languages", (kind, vi, en) => {
    const option = pricedOption("m1", {
      kind,
    });

    expect(presentPricedOption(option, "vi").kindLabel).toBe(vi);
    expect(presentPricedOption(option, "en").kindLabel).toBe(en);
  });

  it("describes how an option relates to the visit charge", () => {
    const covers = pricedOption("m1", {
      visitChargeRelation: "coversVisit",
    });
    const addOn = pricedOption("m2", {
      visitChargeRelation: "addOn",
    });

    expect(presentPricedOption(covers, "vi")).toMatchObject({
      relationText: "Thay cho vé vào cửa",
      unavailableForPlanning: false,
    });
    expect(presentPricedOption(covers, "en").relationText).toBe(
      "Replaces admission",
    );
    expect(presentPricedOption(addOn, "vi")).toMatchObject({
      relationText: "Tính thêm",
      unavailableForPlanning: false,
    });
    expect(presentPricedOption(addOn, "en").relationText).toBe(
      "Charged separately",
    );
  });

  it("marks an unresolved option as unavailable for planning", () => {
    const option = pricedOption("m3", {
      visitChargeRelation: "unresolved",
    });

    expect(presentPricedOption(option, "vi")).toMatchObject({
      relationText: "Chưa dùng được khi lập kế hoạch",
      unavailableForPlanning: true,
    });
    expect(presentPricedOption(option, "en")).toMatchObject({
      relationText: "Not available for planning",
      unavailableForPlanning: true,
    });
  });

  it("carries the option's id and name unchanged", () => {
    const option = pricedOption("m9", {
      name: "Nước suối",
    });

    expect(presentPricedOption(option, "en")).toMatchObject({
      id: "m9",
      name: "Nước suối",
    });
  });
});

describe("sources and location (T05.1-D)", () => {
  it("labels the known source topics in both languages", () => {
    const topics = ["address", "hours", "menu", "prices", "status"];

    expect(sourceTopicLabels(topics, "vi")).toEqual([
      "địa chỉ",
      "giờ mở cửa",
      "thực đơn",
      "giá",
      "tình trạng hoạt động",
    ]);
    expect(sourceTopicLabels(topics, "en")).toEqual([
      "address",
      "opening hours",
      "menu",
      "prices",
      "operating status",
    ]);
  });

  it("omits topics it does not recognize", () => {
    expect(sourceTopicLabels(["hours", "parking", "toString"], "en")).toEqual([
      "opening hours",
    ]);
    expect(sourceTopicLabels(["parking"], "vi")).toEqual([]);
  });

  it("flags only a street-precision location as approximate", () => {
    expect(isApproximateLocation({ precision: "street" })).toBe(true);
    expect(isApproximateLocation({ precision: "poi" })).toBe(false);
  });
});

describe("check date and source host (T05.2-A)", () => {
  it("formats a check date as a long date in each language", () => {
    expect(formatCheckedDate("2026-11-24", "en")).toBe("November 24, 2026");
    expect(formatCheckedDate("2026-11-24", "vi")).toBe("24 tháng 11, 2026");
    expect(formatCheckedDate("2026-01-01", "en")).toBe("January 1, 2026");
  });

  it("shows a source host without a leading www", () => {
    expect(sourceHostname("https://www.example.org/a/b?c=1")).toBe(
      "example.org",
    );
    expect(sourceHostname("https://commons.wikimedia.org/wiki/X")).toBe(
      "commons.wikimedia.org",
    );
  });
});
