# FEAT-002 — Data Impact

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-03

## Scope and Baseline

FEAT-002 reads checked planning data from PostgreSQL for public place search, filter values and place details. It writes no application data and stores nothing in the browser. The importer remains the only writer of checked releases. This analysis covers the reads that FEAT-002 adds, the release invariants those reads depend on, and the importer checks that FEAT-002 adds to protect them. Cloudflare R2 serves published images. FEAT-002 derives image URLs from stored object keys and does not change R2 objects.

| Evidence              | Revision                                   | Finding                                                                                                                                                                                                                                                                                                                            |
| --------------------- | ------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Integrated Repository | `51f01da6836bd069d88845a012db1eb9cc11b957` | Migration `00001` creates every structure FEAT-002 reads. Later migrations add account tables only. The importer inserts and activates releases and never deletes them. [Migration](../../../apps/backend/db/migrations/00001_planning_data.sql) · [Importer Queries](../../../apps/backend/db/queries/dataimport/publication.sql) |
| Behavior Baseline     | `6b89e4e9b18a766d65956723af59ae9b9ed3b869` | BR-001–BR-008 and FR-001–FR-009 define release scope, filters, opening-time matching, ordering, pagination and details. Revision 2 requires every keyword token to match. [Behavior](spec.md)                                                                                                                                      |
| API Baseline          | `89da23ebab568defbe2b7d81860131536a643659` | Defines search, filter values and details, with response bounds and the pagination cursor. The open items on release retention and browse collation are resolved below. [API Notes](api-contract.md)                                                                                                                               |
| Checked Data          | `hcm-r1` at the integrated revision        | 150 places across 12 type codes and 20 districts. Every place has all seven weekdays, 49 periods close after 24:00, and 12 places have no English name. [Checked Data](../../../data/checked-data/README.md)                                                                                                                       |

The integrated Agenix Artifacts and CI Orchestration runs passed on the baseline. [Artifact CI](https://github.com/phatnguyen975/tripmind/actions/runs/47100941547) · [Application CI](https://github.com/phatnguyen975/tripmind/actions/runs/47100941630)

**Limits:** Ordering and keyword checks ran on a disposable PostgreSQL 18.7 container (`postgres@sha256:64c8b0d31e4ab6ea665e8426ea406a94bf52de3c05b3a4a8bf713704eefa9328`) with migration `00001`, the `hcm-r1` place names, and search documents built from `hcm-r1` place fields the way the trigger builds them. They did not cover Neon. Neon's database collation, ICU availability, applied migrations and role privileges are unverified. No query plan was inspected.

## Requirements and Data Impact

| Requirement                                 | Data and Access Pattern                                                                                                                                                                                                                                        | Disposition and Enforcement                                                                                                                                                                                                             |
| ------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| BR-001, FR-007 · Release Scope              | Read the active row of `checked_releases` for a new search, for filter values and for details. Read the release named by a continuation for a later page. Report the release `version`.                                                                        | Supported as is. The partial unique index `checked_releases_active_idx` allows at most one active release. No active row means the service is unavailable. See [Release Consistency](#release-consistency).                             |
| FR-001, BR-002 · Structured Filters         | Read `checked_places` for one release, filtered by `category`, `district` and `price_level`, each as a set of alternatives.                                                                                                                                    | Supported as is. The primary key `(release_id, place_id)` limits the scan to one release of about 150 rows. No new index is needed.                                                                                                     |
| BR-003 · Opening Time                       | For each candidate place, test `place_opening_periods` for the selected weekday and the previous weekday's overnight periods.                                                                                                                                  | Supported as is. The primary key `(release_id, place_id, weekday, opens_at_minute)` serves the per-place lookup. Use `EXISTS` so that a place with several periods appears once. See [Opening-Time Predicate](#opening-time-predicate). |
| BR-004 · Keyword                            | Match `checked_places.search_document` with a query built from the NFC-normalized keyword under `public.tripmind_search`. Rank the matches for relevance ordering.                                                                                             | Supported as is. The write trigger keeps the document. `checked_places_search_idx` covers all releases, and the release filter reduces the result. The checks under [Keyword Search](#keyword-search) passed.                           |
| BR-004, FR-002, FR-008 · Ordering and Pages | Order browse results by the display name in the requested language, then by place ID. Order keyword results by rank, then by place ID. Page through a fixed release.                                                                                           | Supported without schema change. The query names its collations explicitly, as approved in D-01. See [Ordering and Pagination](#ordering-and-pagination).                                                                               |
| FR-002 · Stale Continuation                 | Look up the continuation's release by its immutable identity.                                                                                                                                                                                                  | Supported as is. A continuation is stale only when its release row does not exist. See [Release Retention](#release-retention).                                                                                                         |
| FR-004 · Filter Values                      | Read distinct `category` with `category_vi`, and distinct `district`, from `checked_places` of the active release. The four price levels are fixed.                                                                                                            | The data requires each type code to have one Vietnamese label in a release. The importer does not check this yet. I-01 adds the check.                                                                                                  |
| FR-005, BR-006, BR-007 · Details            | Read one `checked_places` row, its `place_opening_periods`, `place_images` ordered by `position`, and `priced_options`, all by `(release_id, place_id)` in the active release. Derive each image URL from `object_key` and the configured public media origin. | Supported as is through the existing primary keys. Order options by `option_id` in byte order. `place_holiday_hours` and `travel_legs` are not read. The response bounds in the contract rely on I-01.                                  |
| FR-006 · Unknown Place                      | A missing `(active release_id, place_id)` row means not found, even if the place exists in another release.                                                                                                                                                    | Supported as is. Discovery never falls back to an inactive release for details.                                                                                                                                                         |
| BR-005 · Public Access                      | No account table is read or joined.                                                                                                                                                                                                                            | Supported as is. Discovery responses cannot contain account data.                                                                                                                                                                       |

FEAT-002 adds no browser persistence. The UI step may keep filter state in the page address. That is navigation state, not stored data.

## Read Rules

### Release Consistency

- Resolve the release once per request: the active release for a new search, filter values or details, or the continuation's release for a later page. Scope every later read in that request by the resolved `release_id`. One response then never mixes releases, even if activation commits during the request.
- The importer activates a release in one transaction that deactivates the previous one. A reader sees the old or the new active release, never both and never neither, unless no release was ever published.
- Release content is immutable by importer convention. The importer rejects a different digest under an existing version. The database does not prevent an update to a published release. FEAT-002 relies on immutability for stable pagination and must not write to checked tables.

### Opening-Time Predicate

`place_opening_periods` stores ISO weekdays 1–7, `opens_at_minute` from 0 to 1439 and `closes_at_minute` up to 2880. A selected weekday `d` and minute `t` match a place when either of these periods exists in the resolved release:

- a period on `d` with `opens_at_minute <= t < closes_at_minute`; or
- a period on the previous weekday with `t + 1440 < closes_at_minute`, where Sunday (7) is the previous weekday for Monday (1).

The first case also covers an overnight period's evening part on its own day. A period that closes exactly at 1440 does not spill into the next day. A weekday-only filter matches when either case holds for any minute of `d`. A place open only through the previous day's overnight period therefore matches. A time-only filter matches when either case holds for some weekday. Holiday hours are not applied.

FEAT-005 stop validation reads the same table with date-specific holiday hours. FEAT-002 owns this weekly predicate for discovery. FEAT-005 should reuse its overnight expansion rather than define a second one.

### Keyword Search

- Normalize the keyword to NFC and build the query with `public.tripmind_search`, as the trigger does for documents. Every searchable token must match, as BR-004 requires.
- In the disposable store, `ben thanh` matched 33 places, including `p079` and `p080`, and excluded `p043`, which matches only `ben`. `duong sach` matched `Đường sách Thành phố Hồ Chí Minh`, and uppercase or NFD-composed `Dinh Độc Lập` matched its document.
- A keyword without searchable tokens, such as `!!! ...`, produces an empty query that matches no document. The backend must return no place in this case and must not fall back to browsing.
- The configuration does not stem words. `museums` does not match `Museum`, which BR-004 permits because matching is token-based.

### Ordering and Pagination

**D-01 · Browse collation (approved 2026-12-03).** Order browse results by `coalesce(name, name_vi)` for English or `name_vi` for Vietnamese with `COLLATE "vi-x-icu"`, then by `place_id COLLATE "C"`. Use byte order (`COLLATE "C"`) for every place ID and option ID comparison. Name the collations in the query and do not rely on the database default.

| Collation Checked on `hcm-r1` | Result                                                                                                                          |
| ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| libc `en_US.utf8` (default)   | Interleaves names starting with Đ among names starting with D. 34 of 150 positions differ from `vi-x-icu`.                      |
| `C`                           | Places every name starting with Đ after names starting with E. 142 of 150 positions differ from `vi-x-icu`.                     |
| `vi-x-icu`                    | Places D before Đ, as in the Vietnamese alphabet.                                                                               |
| `vi-x-icu` and `und-x-icu`    | The 136 English display names that contain only ASCII letters sort identically under both. One collation serves both languages. |

Rows tied on the name stay distinct because the place ID decides the order. No index is needed for sorting about 150 rows per release.

A continuation must identify its release, the normalized query and its position. Because the release is immutable, either a position in the ordered result or the last row's sort key returns each matching place once. A sort key that holds the relevance rank must keep its exact value through encoding. An ICU version change between two pages can move a row. That affects only a continuation in flight during a database upgrade.

### Release Retention

The importer has no delete path for checked releases. The [Retention and Recovery](../../blueprint/database-design.md#retention-and-recovery) rules keep releases while a run, schedule or report depends on them. In the baseline, a published release is therefore retained indefinitely. A continuation becomes stale only when its release row is missing, for example when the cursor names an unknown release or the store was restored to a state without it. An inactive release is not stale.

FEAT-002 introduces no purge. A future purge policy need not keep a release for open continuations, because FR-002 defines the stale path for them.

## Model and Importer Changes

FEAT-002 changes no schema and needs no migration. It changes one importer check.

### I-01 · Release Checks for Discovery

- **Before and After:** The importer requires nonblank labels but does not relate them. It does not bound list sizes. After the change, release validation rejects a release in which a `category` code has more than one `category_vi` label. It also rejects a place with more than 20 images, more than 200 priced options, more than 20 sources, or more than 8 opening periods on a weekday. These are the list bounds of the API contract.
- **Consumers and Compatibility:** The importer is the only writer. FEAT-002 discovery and FEAT-005 planning read these tables. `hcm-r1` passes the new checks: each code has one label, and the largest counts are 3 images, 8 options, 6 sources and 3 periods per weekday. Existing releases are not revalidated or changed.
- **Owner and Prerequisites:** A FEAT-002 implementation ticket owns the change in `apps/backend/internal/dataimport`. No other change is needed first.
- **Rollout and Recovery:** Validation runs before publication. A rejected release leaves the active release unchanged. No data changes, so there is nothing to undo.
- **Decision and Integration:** Approved on 2026-12-03. Not yet implemented. The importer also does not check other contract constraints, such as the place ID and type code patterns and unique `covers` topics. `hcm-r1` satisfies them. Response conformance tests cover them, and I-01 does not include them.

### Pending Shared Design Amendment

The [Bilingual Full-Text Search](../../blueprint/database-design.md#bilingual-full-text-search) row for place discovery says to "filter to the active checked release". Approved FR-002 lets a continuation read the release of its first page after another release becomes active. The proposed wording is: "Filter a new search to the active checked release; a continuation reads the release of its first page."

On 2026-12-03 the stakeholder chose to record this amendment without changing Database Design yet. Until the owner approves it, the behavior specification governs FEAT-002 pagination, and Database Design describes only a new search. This analysis does not change Database Design.

## Parallel Work and Ownership

No open pull request or remote branch changes checked-data tables or the importer at the refreshed baseline. FEAT-001 account migrations `00002` and `00003` share no structure with FEAT-002. FEAT-002 adds no migration, so it needs no migration ordering. FEAT-005 depends on the same release tables and the opening-time expansion. Recheck I-01 against FEAT-005 importer changes before either merges.

The application role needs `SELECT` on `checked_releases`, `checked_places`, `place_opening_periods`, `place_images` and `priced_options`. The migrations do not grant privileges. Verify the role grants in the target environment before release.

## Verification Plan

| Verification                | Expected Evidence                                                                                                                                                                                                                                                                                                                  |
| --------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Clean Initialization        | On disposable PostgreSQL 18, apply all migrations, publish `hcm-r1` and the specification fixtures, and run the discovery integration tests. Run Goose validation and sqlc generation and vet with the new queries.                                                                                                                |
| Release Consistency         | Activate a second release between the first and later pages. Later pages return the first release only, and a new search returns the new release. Concurrent activation never yields a response that mixes releases. With no active release, search, filter values and details report unavailability.                              |
| Stale Continuation          | In a disposable store only, remove the continuation's release, or use a cursor that names an unknown release. The request is rejected as stale. A continuation for an inactive but retained release still succeeds.                                                                                                                |
| Opening Time                | Cover period starts and ends, breaks, closed weekdays, a period ending exactly at 24:00, the 49 overnight periods in `hcm-r1`, Sunday into Monday, weekday only, time only, and no duplicate result rows.                                                                                                                          |
| Keyword                     | Cover diacritic-free and NFD input, uppercase input, English names, a keyword without searchable tokens, a blank keyword, and the order by rank then place ID.                                                                                                                                                                     |
| Ordering and Pagination     | Traverse all 150 places in both languages with several page sizes. Each place appears once, in the `vi-x-icu` order. Keyword pages also return each match once. Verify that the target store lists `vi-x-icu` in `pg_collation` before release.                                                                                    |
| Importer Checks (I-01)      | Reject a release with two Vietnamese labels for one type code, and each list over its contract bound. `hcm-r1` still validates and publishes.                                                                                                                                                                                      |
| Details and Response Bounds | Images follow `position`, options follow byte-order `option_id`, and both are scoped to the place and release. A place absent from the active release returns not found. Every search, filter-value and details response for all `hcm-r1` places validates against the contract, including ID patterns and unique `covers` topics. |

These are build and release obligations under the [Test Strategy](../../blueprint/test-strategy.md). The executed evidence for this analysis is limited to the container checks under **Limits**. Neon collation, role grants and production data remain release checks.

## Open Decisions

| Decision                      | Consequence                                                                                                                                                                                 | Needed to Resolve                                                                                                                                                                                                                                 |
| ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Database Design release scope | The place discovery row in Database Design names only the active release, while approved FR-002 lets a continuation read an inactive one. Shared design and the approved behavior disagree. | Owner approval of the [pending amendment](#pending-shared-design-amendment) through the baseline amendment procedure, or explicit acceptance at the final specification check before the phase merges. It does not block implementation planning. |
