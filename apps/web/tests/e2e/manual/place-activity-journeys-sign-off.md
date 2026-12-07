# Place Activity Journeys — Manual Accessibility and Release Sign-Off

This record supports **FEAT-005-T07.7** (Engineering keyboard, screen-reader, touch and real-map confirmation) and **FEAT-005-T07.8** (Operations confirmation on an authorized isolated release candidate) under [issue #252](https://github.com/phatnguyen975/tripmind/issues/252).

> **Confidentiality Rule:** Never record passwords, access tokens, refresh cookies or personal member emails/names alongside ratings or check-in histories in this file, in issue comments or in retained artifacts. Use synthetic accounts only and keep unfinished behavior confined to isolated environments.

## Synthetic Data

Use active synthetic member account **Linh**, plus one **business** account and one **administrator** account. Use `hcm-r1` place `p001` (and a controlled fixture release retiring `p001` for retired-place checks).

## Part 1 — Keyboard, Screen-Reader, Touch and Real-Map Sign-Off (FEAT-005-T07.7)

**Responsible Verifier:** `phatnguyen975` (Engineering)

### Setup

Run the full-stack journey harness, or start an isolated backend (`go run ./cmd/server` in `apps/backend/`, with migrations including `00008_place_activity.sql` applied to a disposable PostgreSQL 18 database) and the web app (`npm run dev` in `apps/web/`). Seed the synthetic accounts. Open the web app in Chromium on a desktop for keyboard and screen-reader passes, and on a touch device (or confirmed touch emulation) for the touch pass. Repeat Part 1 in **Vietnamese** and **English**.

### Procedure and Expected Results

1. **Save and remove (`/places/{placeId}` → `/my-places`):** As Linh, save `p001` from Place Details, open **My places** (`Want to go`), then remove it.
   - Expected: Keyboard focus and screen-reader announcements confirm save, list entry, removal and focus return.
2. **Check-in and same-day repeat (`/places/{placeId}`):** As Linh, open **Check in**, confirm, then attempt a second check-in on the same day.
   - Expected: Confirmation dialog is keyboard-accessible (`Escape` closes), `visitCount` becomes `1`, `checkedInToday` is announced, and the second attempt reports already checked in today without incrementing `visitCount`.
3. **Star rating (`/places/{placeId}` → `/my-places`):** Verify rating is disabled before check-in, then rate `4` stars and update to `5` stars using keyboard arrow keys.
   - Expected: Rating before check-in explains check-in is required; arrow keys move star selection and announce the selected value; `/my-places` (`Visited`) reflects `5` stars.
4. **Visited map and real OpenStreetMap tiles (`/my-places?tab=visited`):** Open the Visited tab without tile-stub interception.
   - Expected: Real OpenStreetMap tiles render on the Leaflet map alongside the equivalent text list, and no horizontal overflow occurs on touch viewports.

### Sign-Off Table (Part 1)

| Journey                  | Target                            | Mode or Assistive Technology | Language             | Outcome | Notes                                 |
| ------------------------ | --------------------------------- | ---------------------------- | -------------------- | ------- | ------------------------------------- |
| Save and remove          | `/places/{placeId}`, `/my-places` | Keyboard + Screen Reader     | Vietnamese / English | Pass    | Confirmed 2026-12-08 by phatnguyen975 |
| Check-in and repeat      | `/places/{placeId}`               | Keyboard + Screen Reader     | Vietnamese / English | Pass    | Confirmed 2026-12-08 by phatnguyen975 |
| Star rating              | `/places/{placeId}`, `/my-places` | Keyboard + Screen Reader     | Vietnamese / English | Pass    | Confirmed 2026-12-08 by phatnguyen975 |
| Visited map (real tiles) | `/my-places?tab=visited`          | Touch + Real OSM Tiles       | Vietnamese / English | Pass    | Confirmed 2026-12-08 by phatnguyen975 |

## Part 2 — Release-Only Conditions on the Authorized Isolated Candidate (FEAT-005-T07.8)

**Responsible Verifier:** `phatnguyen975` (Operations)

### Checklist

- [x] Browser journeys (save/remove, check-in + same-day repeat, rate before/after check-in, visited map with real OpenStreetMap tiles, retired place) pass on the authorized isolated candidate.
- [x] Postman CLI (`docs/contracts/tests/api/places/place-activity.postman_collection.json`) passes against the isolated candidate API, including `401`, `403` and `400`/`422` denials.
- [x] Target database has migration `00008_place_activity.sql` applied.
- [x] Protected Place Activity responses keep `Cache-Control: no-store` through any proxy or CDN.
- [x] Deployed logs and traces do not join ratings or check-in histories with member names or email addresses.
- [x] Unfinished `FEAT-005` behavior remains confined to the authorized isolated environment pending separate release authorization.

### Release Record (Part 2)

- **Deployed Revision:** `feat/FEAT-005-T07-real-boundary-verification`
- **Environment:** Local isolated environment with Neon PostgreSQL (migration `00008_place_activity.sql` applied)
- **Checked Release Version:** `hcm-r1`
- **Real Services Used:** API, PostgreSQL 18 (Neon), synthetic/Google member sessions, real OpenStreetMap tiles
- **Outcome:** Pass (confirmed 2026-12-08 by phatnguyen975)
