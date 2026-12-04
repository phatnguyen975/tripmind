import { describe, expect, it } from "vitest";
import {
  DEFAULT_PLACE_IMAGE_URL,
  placeDisplayName,
  placeImageUrl,
  placeTypeLabel,
  priceLevelMarks,
  priceLevelText,
} from "./placePresentation";
import { placeMessages } from "../locales/messages";
import { placeImage } from "../../../../tests/support/places";

const museum = { code: "museum", labelVi: "Bảo tàng" };

describe("place display helpers (T04.1-E)", () => {
  it("shows nameVi in Vietnamese and nameEn in English", () => {
    const place = { nameVi: "Chợ Bến Thành", nameEn: "Ben Thanh Market" };

    expect(placeDisplayName(place, "vi")).toBe("Chợ Bến Thành");
    expect(placeDisplayName(place, "en")).toBe("Ben Thanh Market");
  });

  it("falls back to nameVi in English when there is no English name", () => {
    expect(placeDisplayName({ nameVi: "Chợ Lớn", nameEn: null }, "en")).toBe(
      "Chợ Lớn",
    );
  });

  it("uses the release's Vietnamese label in Vietnamese", () => {
    expect(placeTypeLabel(museum, "vi")).toBe("Bảo tàng");
    expect(placeTypeLabel({ code: "museum", labelVi: "Nhãn khác" }, "vi")).toBe(
      "Nhãn khác",
    );
  });

  it("uses the web message for the type code in English", () => {
    expect(placeTypeLabel(museum, "en")).toBe("Museums");
    expect(placeTypeLabel({ code: "street_food", labelVi: "x" }, "en")).toBe(
      "Street food",
    );
  });

  it("falls back to the Vietnamese label for a type code with no web message", () => {
    expect(
      placeTypeLabel({ code: "hot_spring", labelVi: "Suối nước nóng" }, "en"),
    ).toBe("Suối nước nóng");
  });

  it("has Vietnamese and English messages for every hcm-r1 type code", () => {
    const codes = [
      "art_culture",
      "cafe",
      "entertainment",
      "landmark",
      "market",
      "museum",
      "nightlife",
      "park_nature",
      "religious_site",
      "restaurant",
      "shopping_mall",
      "street_food",
    ];

    expect(Object.keys(placeMessages.en.typeLabels).sort()).toEqual(codes);
    expect(Object.keys(placeMessages.vi.typeLabels).sort()).toEqual(codes);
  });

  it("describes the price level in text and as marks", () => {
    expect(priceLevelText(2, "en")).toBe("Level 2 of 4");
    expect(priceLevelText(2, "vi")).toBe("Mức 2 trên 4");
    expect(priceLevelMarks(1)).toBe("₫");
    expect(priceLevelMarks(4)).toBe("₫₫₫₫");
  });

  it("chooses the default image when primaryImage is null", () => {
    expect(DEFAULT_PLACE_IMAGE_URL).toMatch(/svg/);
    expect(placeImageUrl({ primaryImage: null })).toBe(DEFAULT_PLACE_IMAGE_URL);
  });

  it("chooses the served primary image otherwise", () => {
    const image = placeImage("p001");

    expect(placeImageUrl({ primaryImage: image })).toBe(image.url);
  });
});
