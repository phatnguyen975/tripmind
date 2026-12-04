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
