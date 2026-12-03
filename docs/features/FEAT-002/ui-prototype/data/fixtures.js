// Fictional fixture places from the specification (AC-024) and the OpenAPI
// details example in docs/contracts/paths/places/place.yaml. They are not part
// of hcm-r1 and open only from the prototype panel.
const week = (periods) => Array.from({ length: 7 }, () => periods);

export const fixturePlaces = [
  {
    id: "p900",
    nameVi: "Bảo tàng Mỹ thuật Mẫu",
    nameEn: "Sample Fine Arts Museum",
    type: "museum",
    typeVi: "Bảo tàng",
    district: "Quận 1",
    address: "1 Đường Mẫu, phường Bến Thành, Quận 1, TP.HCM",
    description: "Bảo tàng mỹ thuật mẫu dùng cho ví dụ hợp đồng.",
    lat: 10.77,
    lon: 106.7,
    precision: "poi",
    listedVisitPriceVnd: 60000,
    priceLevel: 2,
    hours: week([["08:00", "17:00"]]),
    note: null,
    sources: [
      {
        url: "https://example.org/sample-fine-arts-museum",
        covers: ["address", "hours", "menu"],
      },
    ],
    checkedOn: "2026-11-24",
    images: [
      {
        author: "Example Photographer",
        license: "CC BY-SA 4.0",
        licenseUrl: "https://creativecommons.org/licenses/by-sa/4.0/",
        sourcePageUrl: "https://commons.wikimedia.org/wiki/File:Sample.jpg",
      },
    ],
    options: [
      {
        id: "m901",
        name: "Vé tham quan người lớn",
        kind: "ticket",
        priceVnd: 60000,
        relation: "coversVisit",
      },
      {
        id: "m902",
        name: "Nước suối",
        kind: "drink",
        priceVnd: 15000,
        relation: "addOn",
      },
      {
        id: "m903",
        name: "Phí chụp ảnh chuyên nghiệp",
        kind: "service",
        priceVnd: 100000,
        relation: "unresolved",
      },
    ],
  },
  {
    id: "p901",
    nameVi: "Quán Cà phê Mẫu",
    nameEn: null,
    type: "cafe",
    typeVi: "Cà phê & trà",
    district: "Quận 3",
    address: "2 Đường Mẫu, Quận 3, TP.HCM",
    description: "Quán cà phê mẫu sở hữu option m904.",
    lat: 10.78,
    lon: 106.69,
    precision: "street",
    listedVisitPriceVnd: 0,
    priceLevel: 1,
    hours: week([["07:00", "22:00"]]),
    note: null,
    sources: [{ url: "https://example.org/sample-cafe", covers: ["menu"] }],
    checkedOn: "2026-11-24",
    images: [],
    options: [
      {
        id: "m904",
        name: "Cà phê sữa đá",
        kind: "drink",
        priceVnd: 29000,
        relation: "addOn",
      },
    ],
  },
];
