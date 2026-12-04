// Derives the 150 place summaries served by the Discover browser suite from
// the FEAT-002 display fixture of release hcm-r1. Run from apps/web:
//   node tests/e2e/fixtures/generate-hcm-r1-summaries.mjs
import { writeFileSync } from "node:fs";
import { pathToFileURL } from "node:url";
import { resolve } from "node:path";

const source = resolve(
  import.meta.dirname,
  "../../../../../docs/features/FEAT-002/ui-prototype/data/hcm-r1.js",
);
const { release, places } = await import(pathToFileURL(source).href);

const collator = new Intl.Collator("vi");
const items = places
  .map((place) => ({
    id: place.id,
    nameVi: place.nameVi,
    nameEn: place.nameEn ?? null,
    type: { code: place.type, labelVi: place.typeVi },
    district: place.district,
    priceLevel: place.priceLevel,
    primaryImage: place.images.length
      ? {
          url: `https://media.tripmind.example/checked-data/${release}/images/${place.id}/1.jpg`,
          ...place.images[0],
        }
      : null,
  }))
  // Browse order: display name in Vietnamese collation, then id.
  .sort(
    (left, right) =>
      collator.compare(left.nameVi, right.nameVi) ||
      (left.id < right.id ? -1 : 1),
  );

writeFileSync(
  resolve(import.meta.dirname, "hcm-r1-place-summaries.json"),
  `${JSON.stringify({ release, items }, null, 2)}\n`,
);
console.log(`${items.length} place summaries for ${release}`);
