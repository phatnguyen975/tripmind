export const PLACES_BASE_URL = "http://127.0.0.1:8080";

export function placeImage(
  id: string,
  overrides: Record<string, unknown> = {},
) {
  return {
    url: `https://media.tripmind.example/checked-data/hcm-r1/images/${id}/1.jpg`,
    author: "Example Photographer",
    license: "CC BY-SA 4.0",
    licenseUrl: "https://creativecommons.org/licenses/by-sa/4.0/",
    sourcePageUrl: "https://commons.wikimedia.org/wiki/File:Sample.jpg",
    ...overrides,
  };
}

export function placeSummary(
  id: string,
  overrides: Record<string, unknown> = {},
) {
  return {
    id,
    nameVi: `Địa điểm ${id}`,
    nameEn: `Place ${id}`,
    type: { code: "museum", labelVi: "Bảo tàng" },
    district: "Quận 1",
    priceLevel: 2,
    primaryImage: placeImage(id),
    ...overrides,
  };
}

export function searchPage(
  ids: readonly string[],
  nextCursor: string | null = null,
  version = "hcm-r1",
) {
  return {
    release: { version },
    items: ids.map((id) => placeSummary(id)),
    nextCursor,
  };
}

export function filterOptions(overrides: Record<string, unknown> = {}) {
  return {
    release: { version: "hcm-r1" },
    types: [
      { code: "market", labelVi: "Chợ" },
      { code: "museum", labelVi: "Bảo tàng" },
      { code: "nightlife", labelVi: "Quán bar và đời sống về đêm" },
    ],
    districts: ["Củ Chi", "Quận 1", "Quận 3"],
    priceLevels: [1, 2, 3, 4],
    ...overrides,
  };
}

export function problemBody(
  type: string,
  status: number,
  extra: Record<string, unknown> = {},
) {
  return {
    type: `urn:tripmind:problem:${type}`,
    title: "Problem",
    status,
    detail: "Detail",
    ...extra,
  };
}

export function weeklyHours(overrides: Record<string, unknown> = {}) {
  const day = [{ opens: "08:00", closes: "17:00" }];
  return {
    mon: day,
    tue: day,
    wed: day,
    thu: day,
    fri: day,
    sat: day,
    sun: day,
    ...overrides,
  };
}

export function pricedOption(
  id: string,
  overrides: Record<string, unknown> = {},
) {
  return {
    id,
    name: `Vé ${id}`,
    kind: "ticket",
    priceVnd: 60000,
    visitChargeRelation: "coversVisit",
    ...overrides,
  };
}

/** One contract-shaped place details response. */
export function placeDetails(
  id: string,
  overrides: Record<string, unknown> = {},
) {
  return {
    release: { version: "hcm-r1" },
    id,
    nameVi: `Địa điểm ${id}`,
    nameEn: `Place ${id}`,
    type: { code: "museum", labelVi: "Bảo tàng" },
    district: "Quận 1",
    address: "1 Đường Mẫu, phường Bến Thành, Quận 1, TP.HCM",
    description: "Bảo tàng mỹ thuật mẫu dùng cho ví dụ hợp đồng.",
    location: { latitude: 10.77, longitude: 106.7, precision: "poi" },
    weeklyHours: weeklyHours(),
    openingHoursNote: null,
    listedVisitPriceVnd: 60000,
    priceLevel: 2,
    images: [placeImage(id)],
    pricedOptions: [pricedOption("m901")],
    sources: [
      {
        url: "https://example.org/sample-fine-arts-museum",
        covers: ["address", "hours", "menu"],
      },
    ],
    checkedOn: "2026-11-24",
    ...overrides,
  };
}
