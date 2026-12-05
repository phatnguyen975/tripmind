// Contract-shaped stand-in for the discovery API, for the manual sign-offs in
// discover-sign-off.md and place-details-sign-off.md. It serves the 150 hcm-r1
// place summaries, filter options, place details, place images and map tiles
// locally, so no real service is needed. It does not establish real integration.
//
//   node tests/e2e/manual/discover-mock-api.mjs [port]      (default 8080)
//
// Switch what the next requests answer with, from another terminal:
//   curl http://127.0.0.1:8080/__mock/scenario/<name>
// Scenarios: normal, slow, unavailable, unavailable-continuation, stale,
// error, options-unavailable, details-unavailable, details-error,
// image-failure. `curl .../__mock/reset` returns to normal.
//
// Place details: p002, p019, p054, p109, p900 and p901 are the contract-shaped
// fixtures of the browser suite. Any other place of the 150 is answered with
// details generated from its list summary, so every card opens. A place that
// is in neither answers `404 place-not-found`, for example p999.
//
// Map tiles are served at /tiles/{z}/{x}/{y}.png. Start the web application
// with VITE_MAP_TILE_URL=http://127.0.0.1:8080/tiles/{z}/{x}/{y}.png so the
// manual run does not call the OpenStreetMap tile service.
//
// Keyword search matches names, type, district without diacritics. Type,
// district and price filters narrow the results. Weekday and time are
// accepted and validated for shape but do not narrow the results.
import { readFileSync } from "node:fs";
import { createServer } from "node:http";

const port = Number(process.argv[2] ?? 8080);
const fixture = JSON.parse(
  readFileSync(
    new URL("../fixtures/hcm-r1-place-summaries.json", import.meta.url),
    "utf8",
  ),
);

const details = JSON.parse(
  readFileSync(
    new URL("../fixtures/hcm-r1-place-details.json", import.meta.url),
    "utf8",
  ),
);

const SCENARIOS = [
  "normal",
  "slow",
  "unavailable",
  "unavailable-continuation",
  "stale",
  "error",
  "options-unavailable",
  "details-unavailable",
  "details-error",
  "image-failure",
];
let scenario = "normal";
let release = fixture.release;

const origin = `http://127.0.0.1:${port}`;
const places = fixture.items.map((place) => ({
  ...place,
  primaryImage: place.primaryImage
    ? { ...place.primaryImage, url: `${origin}/media/${place.id}.svg` }
    : null,
}));

const WEEK = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"];
const imageUrl = (id, position) => `${origin}/media/${id}/${position}.svg`;

/** Details served for a place: its fixture, or one generated from its summary. */
function placeDetails(id) {
  const fixturePlace = details.items[id];
  if (fixturePlace) {
    return {
      ...fixturePlace,
      images: fixturePlace.images.map((image, index) => ({
        ...image,
        url: imageUrl(id, index + 1),
      })),
    };
  }
  const summary = places.find((place) => place.id === id);
  if (!summary) return null;
  return {
    release: { version: release },
    id,
    nameVi: summary.nameVi,
    nameEn: summary.nameEn,
    type: summary.type,
    district: summary.district,
    address: `Địa chỉ mẫu, ${summary.district}, TP.HCM`,
    description: "Thông tin mẫu của stand-in, tạo từ dòng trong danh sách.",
    location: { latitude: 10.7769, longitude: 106.7009, precision: "street" },
    weeklyHours: Object.fromEntries(
      WEEK.map((day) => [day, [{ opens: "08:00", closes: "17:00" }]]),
    ),
    openingHoursNote: null,
    listedVisitPriceVnd: 0,
    priceLevel: summary.priceLevel,
    images: summary.primaryImage
      ? [{ ...summary.primaryImage, url: imageUrl(id, 1) }]
      : [],
    pricedOptions: [],
    sources: [{ url: "https://example.org/stand-in", covers: ["address"] }],
    checkedOn: "2026-11-24",
  };
}

const fold = (text) =>
  text
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .replace(/đ/g, "d")
    .replace(/Đ/g, "D")
    .toLowerCase();

function problem(res, status, slug) {
  send(res, status, "application/problem+json", {
    type: `urn:tripmind:problem:${slug}`,
    title: "Problem",
    status,
    detail: "Try again later.",
  });
}

function send(res, status, type, body) {
  res.writeHead(status, {
    "content-type": type,
    "cache-control": "no-store",
  });
  res.end(typeof body === "string" ? body : JSON.stringify(body));
}

function filterOptions() {
  const types = new Map(
    places.map((place) => [place.type.code, place.type.labelVi]),
  );
  return {
    release: { version: release },
    types: [...types]
      .sort(([left], [right]) => (left < right ? -1 : 1))
      .map(([code, labelVi]) => ({ code, labelVi })),
    districts: [...new Set(places.map((place) => place.district))].sort(
      new Intl.Collator("vi").compare,
    ),
    priceLevels: [1, 2, 3, 4],
  };
}

function search(params) {
  const q = (params.get("q") ?? "").trim();
  const tokens = fold(q)
    .split(/[^\p{L}\p{N}]+/u)
    .filter(Boolean);
  const types = params.getAll("type");
  const districts = params.getAll("district");
  const levels = params.getAll("priceLevel").map(Number);
  const collator = new Intl.Collator(params.get("lang") === "en" ? "en" : "vi");
  const name = (place) =>
    params.get("lang") === "en" ? (place.nameEn ?? place.nameVi) : place.nameVi;

  let matches = places.filter(
    (place) =>
      (!types.length || types.includes(place.type.code)) &&
      (!districts.length || districts.includes(place.district)) &&
      (!levels.length || levels.includes(place.priceLevel)) &&
      (q === "" ||
        (tokens.length > 0 &&
          tokens.every((token) =>
            fold(
              `${place.nameVi} ${place.nameEn ?? ""} ${place.type.labelVi} ${place.district}`,
            ).includes(token),
          ))),
  );
  matches = matches.sort(
    (left, right) =>
      collator.compare(name(left), name(right)) ||
      (left.id < right.id ? -1 : 1),
  );

  const limit = Number(params.get("limit") ?? 20);
  const cursor = params.get("cursor");
  const offset = cursor ? Number(cursor.replace("o", "")) : 0;
  const next = offset + limit;
  return {
    release: { version: release },
    items: matches.slice(offset, next),
    nextCursor: next < matches.length ? `o${next}` : null,
  };
}

function standInImage(id, position = "") {
  const hue =
    (Number(id.replace(/\D/g, "")) * 47 + Number(position || 0) * 70) % 360;
  const label = position ? `${id} · ${position}` : id;
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><rect width="400" height="300" fill="hsl(${hue} 40% 55%)"/><text x="200" y="165" fill="#fff" font-family="system-ui,sans-serif" font-size="64" text-anchor="middle">${label}</text></svg>`;
}

function standInTile() {
  return '<svg xmlns="http://www.w3.org/2000/svg" width="256" height="256"><rect width="256" height="256" fill="#e8e0d0"/><path d="M0 128H256M128 0V256" stroke="#fff" stroke-width="8"/></svg>';
}

createServer(async (req, res) => {
  const url = new URL(req.url ?? "/", origin);
  res.setHeader("access-control-allow-origin", req.headers.origin ?? "*");
  res.setHeader("access-control-allow-credentials", "true");
  res.setHeader("access-control-allow-headers", "content-type, authorization");
  res.setHeader("access-control-allow-methods", "GET, POST, OPTIONS");
  if (req.method === "OPTIONS") return res.writeHead(204).end();

  const control = url.pathname.match(/^\/__mock\/scenario\/([\w-]+)$/);
  if (control) {
    if (!SCENARIOS.includes(control[1])) {
      return send(
        res,
        404,
        "text/plain",
        `Unknown scenario. Use: ${SCENARIOS.join(", ")}\n`,
      );
    }
    scenario = control[1];
    return send(
      res,
      200,
      "text/plain",
      `Scenario: ${scenario} (release ${release})\n`,
    );
  }
  if (url.pathname === "/__mock/reset") {
    scenario = "normal";
    release = fixture.release;
    return send(
      res,
      200,
      "text/plain",
      `Scenario: normal (release ${release})\n`,
    );
  }

  if (url.pathname === "/accounts/session/renewal") {
    return problem(res, 401, "renewal-rejected");
  }

  const image = url.pathname.match(/^\/media\/(p\d+)\.svg$/);
  if (image) return send(res, 200, "image/svg+xml", standInImage(image[1]));

  const photo = url.pathname.match(/^\/media\/(p\d+)\/(\d+)\.svg$/);
  if (photo) {
    // image-failure: the first photo of p002 cannot be loaded.
    if (scenario === "image-failure" && photo[1] === "p002" && photo[2] === "1")
      return send(res, 404, "text/plain", "Not found\n");
    return send(res, 200, "image/svg+xml", standInImage(photo[1], photo[2]));
  }

  if (/^\/tiles\/\d+\/\d+\/\d+\.png$/.test(url.pathname)) {
    return send(res, 200, "image/svg+xml", standInTile());
  }

  if (url.pathname === "/place-filter-options") {
    if (scenario === "unavailable" || scenario === "options-unavailable") {
      return problem(res, 503, "places-unavailable");
    }
    return send(res, 200, "application/json", filterOptions());
  }

  if (url.pathname === "/places") {
    const hasCursor = url.searchParams.has("cursor");
    if (scenario === "slow")
      await new Promise((done) => setTimeout(done, 1500));
    if (scenario === "unavailable")
      return problem(res, 503, "places-unavailable");
    if (scenario === "error") return problem(res, 500, "internal-error");
    if (hasCursor && scenario === "unavailable-continuation") {
      return problem(res, 503, "places-unavailable");
    }
    if (hasCursor && scenario === "stale") {
      // Another release becomes active; the next first page shows it.
      release = "hcm-r2";
      scenario = "normal";
      return problem(res, 400, "stale-place-cursor");
    }
    return send(res, 200, "application/json", search(url.searchParams));
  }

  const place = url.pathname.match(/^\/places\/([^/]+)$/);
  if (place) {
    if (scenario === "details-unavailable")
      return problem(res, 503, "places-unavailable");
    if (scenario === "details-error")
      return problem(res, 500, "internal-error");
    const found = placeDetails(decodeURIComponent(place[1]));
    return found
      ? send(res, 200, "application/json", found)
      : problem(res, 404, "place-not-found");
  }

  return send(res, 404, "text/plain", "Not found\n");
}).listen(port, "127.0.0.1", () => {
  console.log(`Discover mock API on ${origin} (scenario: ${scenario})`);
  console.log(
    `Switch with: curl ${origin}/__mock/scenario/<${SCENARIOS.join("|")}>`,
  );
});
