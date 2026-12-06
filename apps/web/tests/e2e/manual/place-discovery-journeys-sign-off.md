# Place Discovery Journeys — Manual Accessibility and Release Sign-Off

This record supports **FEAT-002-T07.8** (Engineering keyboard and screen-reader confirmation) and **FEAT-002-T07.9** (Operations real-boundary release-candidate confirmation) under [issue #76](https://github.com/phatnguyen975/tripmind/issues/76).

> **Exposure Boundary:** Keep unfinished discovery behavior confined to isolated development, CI, or authorized release verification environments until separate release authorization is granted.

## Part 1 — Keyboard and Screen-Reader Sign-Off (FEAT-002-T07.8)

**Responsible Verifier:** `phatnguyen975` (Engineering)

### Setup

Run `npm run e2e:journeys` in `apps/web/` (or start `npm run dev` against an isolated Go backend seeded with `hcm-r1`). Open `/places` in Chromium without signing in.

### Procedure and Expected Results

Complete each flow twice in Vietnamese and English: first using **keyboard only** (`Tab`, `Shift+Tab`, `Enter`, `Space`, `ArrowUp`/`ArrowDown`, `Home`/`End`, `Escape`), then with a **screen reader** enabled:

1. **Discover Browse and Paging (`/places`):**
   - Navigate to Discover from the shared header, page with **Show more**, and confirm the all-shown announcement.
   - Expected: Visible focus indicator; focus lands on the first appended card after **Show more**; polite live region announces page updates.
2. **Combined Filters, Opening Time and Keyword Search (`/places`):**
   - Apply type, district (**Show all**), price levels, weekday Select, time, and keyword search (`ben thanh`, `!!!`), then remove chips and **Clear filters**. On 390 px, open **Filters**, apply, and close with `Escape`.
   - Expected: Desktop filter focus stays on the changed control; mobile dialog returns focus to **Filters** on `Escape`; screen reader announces legends, expanded states, and result counts.
3. **Place Details, Image Fallback and Map Text Equivalent (`/places/p002`):**
   - Open `p002`, inspect attributed photos (and default-image fallback when an image fails), read the opening hours table and map text equivalent (address, coordinates, OpenStreetMap link), then activate **Back to results**.
   - Expected: Focus returns to the `p002` card on Discover; location text equivalent is usable without the visual map.
4. **Credits (`/credits`):**
   - Reach `/credits` from the footer without signing in and verify links to OpenStreetMap, Wikimedia, and Open-Meteo.

### Keyboard and Screen-Reader Result Table

| Interaction                       | Target         | Assistive Technology | Outcome | Notes |
| --------------------------------- | -------------- | -------------------- | ------- | ----- |
| Browse and paging                 | `/places`      | Keyboard only        | Pending |       |
| Browse and paging                 | `/places`      | Screen reader        | Pending |       |
| Filters, opening time and keyword | `/places`      | Keyboard only        | Pending |       |
| Filters, opening time and keyword | `/places`      | Screen reader        | Pending |       |
| Place details, fallback and map   | `/places/p002` | Keyboard only        | Pending |       |
| Place details, fallback and map   | `/places/p002` | Screen reader        | Pending |       |
| Public credits                    | `/credits`     | Keyboard only        | Pending |       |
| Public credits                    | `/credits`     | Screen reader        | Pending |       |

**Confirmation to post on issue #76 for FEAT-002-T07.8:** Post a comment on `#76` confirming `FEAT-002-T07.8` keyboard and screen-reader checks passed in Vietnamese and English, naming the assistive technology used.

---

## Part 2 — Isolated Candidate Release Sign-Off (FEAT-002-T07.9)

**Responsible Verifier:** `phatnguyen975` (Operations)

### Environment Metadata

- **Deployed Revision:** `<commit-sha>`
- **Environment:** `<authorized-isolated-environment-name-and-url>`
- **Checked Release Version:** `hcm-r1`
- **Verifier:** `phatnguyen975`

### Procedure and Expected Results

1. **UJ-01 Public Discovery Without Sign-In (`AC-001`, `AC-006`, `AC-013`, `AC-017`, `AC-025`):**
   - Exercise browse, combined filters with opening time, keyword search, `p002` details, and `/credits` in Chromium without signing in, and repeat representative searches over HTTP with Postman CLI (`docs/contracts/tests/api/places/place-discovery.postman_collection.json`).
2. **Real Media Service Images (`AC-021`):**
   - Verify `p002` and place cards load real published images from the configured media service with attribution.
3. **Real OpenStreetMap Tiles (`AC-026`):**
   - Verify the `p002` Leaflet map renders real OpenStreetMap tiles with on-map attribution under the tile usage policy.
4. **PostgreSQL Collation and Role Grants:**
   - Confirm `vi-x-icu` exists in `pg_collation` and the application role holds `SELECT` on `checked_releases`, `checked_places`, `place_opening_periods`, `place_images`, and `priced_options`.

### Release Verification Result Table

| Handoff / Check                  | Service Used (Real / Controlled) | Outcome | Notes |
| -------------------------------- | -------------------------------- | ------- | ----- |
| UJ-01 browser discovery          | Real API + PostgreSQL (`hcm-r1`) | Pending |       |
| Postman CLI representative API   | Real API + PostgreSQL (`hcm-r1`) | Pending |       |
| Place images                     | Real media service               | Pending |       |
| Base map tiles                   | Real OpenStreetMap tiles         | Pending |       |
| `vi-x-icu` in `pg_collation`     | Isolated PostgreSQL              | Pending |       |
| Application role `SELECT` grants | Isolated PostgreSQL              | Pending |       |

**Confirmation to post on issue #76 for FEAT-002-T07.9:** Post a comment on `#76` with the deployed revision, isolated environment, `hcm-r1` release version, outcome of each handoff (stating which real services were exercised), and confirmation that unfinished behavior remains within the exposure boundary.
