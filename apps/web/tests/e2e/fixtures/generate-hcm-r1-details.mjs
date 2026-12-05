// Derives the contract-shaped place details served by the place details
// browser suite from the FEAT-002 display fixtures: p002, p019, p054 and p109
// from release hcm-r1, and the fictional p900 and p901. Run from apps/web:
//   node tests/e2e/fixtures/generate-hcm-r1-details.mjs
//
// The display fixture does not record how an option relates to the visit
// charge. An option without a relation is served as `unresolved`, the contract
// value that planning must not use, so no relation is invented.
import { writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";

const data = resolve(
  import.meta.dirname,
  "../../../../../docs/features/FEAT-002/ui-prototype/data",
);
const { release, places } = await import(
  pathToFileURL(resolve(data, "hcm-r1.js")).href
);
const { fixturePlaces } = await import(
  pathToFileURL(resolve(data, "fixtures.js")).href
);

const WEEKDAYS = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"];
const SELECTED_FROM_RELEASE = ["p002", "p019", "p054", "p109"];

function details(place) {
  return {
    release: { version: release },
    id: place.id,
    nameVi: place.nameVi,
    nameEn: place.nameEn ?? null,
    type: { code: place.type, labelVi: place.typeVi },
    district: place.district,
    address: place.address,
    description: place.description,
    location: {
      latitude: place.lat,
      longitude: place.lon,
      precision: place.precision,
    },
    weeklyHours: Object.fromEntries(
      WEEKDAYS.map((weekday, index) => [
        weekday,
        place.hours[index].map(([opens, closes]) => ({ opens, closes })),
      ]),
    ),
    openingHoursNote: place.note ?? null,
    listedVisitPriceVnd: place.listedVisitPriceVnd,
    priceLevel: place.priceLevel,
    images: place.images.map((image, index) => ({
      url: `https://media.tripmind.example/checked-data/${release}/images/${place.id}/${index + 1}.jpg`,
      author: image.author,
      license: image.license,
      licenseUrl: image.licenseUrl ?? null,
      sourcePageUrl: image.sourcePageUrl,
    })),
    pricedOptions: place.options.map((option) => ({
      id: option.id,
      name: option.name,
      kind: option.kind,
      priceVnd: option.priceVnd,
      visitChargeRelation: option.relation ?? "unresolved",
    })),
    sources: place.sources.map((source) => ({
      url: source.url,
      covers: [...source.covers],
    })),
    checkedOn: place.checkedOn,
  };
}

const selected = [
  ...SELECTED_FROM_RELEASE.map((id) => {
    const place = places.find((candidate) => candidate.id === id);
    if (!place) throw new Error(`Place ${id} is not in ${release}`);
    return place;
  }),
  ...fixturePlaces,
];

writeFileSync(
  resolve(import.meta.dirname, "hcm-r1-place-details.json"),
  `${JSON.stringify(
    {
      release,
      items: Object.fromEntries(selected.map((p) => [p.id, details(p)])),
    },
    null,
    2,
  )}\n`,
);
console.log(`${selected.length} place details for ${release}`);
