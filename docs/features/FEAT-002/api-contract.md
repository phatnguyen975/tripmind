# FEAT-002 — API Contract Notes

This document maps the [approved behavior](spec.md) to the [OpenAPI contract](../../contracts/openapi.yaml). The path fragments own wire shapes, parameters, response codes, problem types and pagination rules.

## Operations

| Operation                                                                       | Use                                                                                    |
| ------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| [`GET /places`](../../contracts/paths/places/places.yaml)                       | Search and browse the active release with keyword, filters and cursor pagination.      |
| [`GET /place-filter-options`](../../contracts/paths/places/filter-options.yaml) | Types, districts and price levels accepted by search for the active release.           |
| [`GET /places/{placeId}`](../../contracts/paths/places/place.yaml)              | Place details, including weekly hours, images, priced options, sources and check date. |

All three operations are public (`security: []`) and ignore `Authorization`, so the web client calls them without the session-aware request path. Responses carry no account data. Successful responses use `Cache-Control: no-cache` so a newly activated release is never hidden by a stored response; problem responses use `no-store`.

## Client Responsibilities

- Send `nextCursor` with exactly the same `q`, filters and `lang`. On `stale-place-cursor`, drop the cursor and load the first page again. Details always read the active release, so a place listed on a page of an earlier release can return `place-not-found`.
- Choose the display name from `nameVi` or `nameEn`, falling back to `nameVi`. Show `type.labelVi` in Vietnamese and localize `type.code` for English. Show districts unchanged.
- When `primaryImage` is null, `images` is empty or an image fails to load, show the default image without image attribution. Show each published image's author, license and source page with the image.
- Mark options with `visitChargeRelation: unresolved` as unavailable for planning.
- Show `location.precision: street` as approximate.

## External Boundaries

- **Media service.** Image URLs are public HTTPS URLs on the media domain, derived from release-scoped object keys. They are stable for a release and fetched directly by the browser.
- **Base map tiles.** The browser loads OpenStreetMap standard tiles from the configurable tile endpoint and must display OpenStreetMap attribution on every map. The authoritative usage terms are the [OSM Tile Usage Policy](https://operations.osmfoundation.org/policies/tiles/), reviewed on 2026-12-03. The policy has no fixed revision.
- **Credits.** The OpenStreetMap, Wikimedia and Open-Meteo credits are web content and need no API operation.

## Open Items for Later Steps

- **Release retention.** A cursor is rejected as stale only when its release is no longer retained. Database Design does not yet define when an unreferenced checked release may be removed. The data step decides whether discovery needs a retention rule.
- **Browse collation.** Browse order uses the display name, then `id`. No approved collation exists for Vietnamese names; the data step selects one.
- **Abuse limits.** No approved rate limit exists for public reads. The contract defines no `429` response. Adding one later is an additive change.

## Conformance Map

| Behavior Coverage                     | Contract Operations                                                                                                   | Evidence to Collect During Build                                                                                                                                                                                                                              |
| ------------------------------------- | --------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| AC-001, AC-002, AC-012, AC-013        | [Search](../../contracts/paths/places/places.yaml)                                                                    | Browse order by `lang`, complete traversal of 150 places, empty `items`, repeated-value alternatives and combined filters on `hcm-r1`.                                                                                                                        |
| AC-014–AC-016, AC-028                 | [Search](../../contracts/paths/places/places.yaml)                                                                    | Period start and end minutes, breaks, closed days, overnight periods across Sunday into Monday, and weekday-only or time-only filters.                                                                                                                        |
| AC-017–AC-019                         | [Search](../../contracts/paths/places/places.yaml)                                                                    | Diacritic-insensitive tokens, relevance then `id` order, no-token keyword and blank keyword browse.                                                                                                                                                           |
| AC-003                                | [Search](../../contracts/paths/places/places.yaml)                                                                    | `400 invalid-place-query` naming each rejected parameter, including unknown parameters, unknown values, malformed time, over-long `q` and bad cursor. Spec names map to wire names: keyword is `q`, price level is `priceLevel` and continuation is `cursor`. |
| AC-004, AC-027, AC-011                | [Search](../../contracts/paths/places/places.yaml), [details](../../contracts/paths/places/place.yaml)                | Cursor bound to its release across activation, `stale-place-cursor` for a removed release, and inactive-only places hidden from new searches and details.                                                                                                     |
| AC-005                                | [Filter options](../../contracts/paths/places/filter-options.yaml)                                                    | Types with Vietnamese labels, districts and price levels of the active release, and their acceptance by search.                                                                                                                                               |
| AC-006–AC-008, AC-010, AC-021, AC-024 | [Details](../../contracts/paths/places/place.yaml)                                                                    | Required facts, weekly hours, street precision, ordered images with attribution, place-scoped options with relation, and `404 place-not-found`.                                                                                                               |
| AC-009                                | All three operations                                                                                                  | `503 places-unavailable` when no release is active, distinct from an empty result.                                                                                                                                                                            |
| AC-020                                | All three operations                                                                                                  | Identical results with no, valid, expired or suspended-account credentials, and no account data.                                                                                                                                                              |
| AC-022, AC-023, AC-025, AC-026        | [Search](../../contracts/paths/places/places.yaml), [details](../../contracts/paths/places/place.yaml) and web client | Null `primaryImage` and empty `images` for `p019`; default image on load failure, credits and map attribution in the browser.                                                                                                                                 |
