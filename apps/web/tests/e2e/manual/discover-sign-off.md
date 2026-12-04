# Discover — Manual Keyboard, Screen Reader and Responsive Sign-Off

This procedure supports FEAT-002-T04.6. The responsible verifier confirms keyboard, screen-reader, touch and responsive use of Discover (`/places`) against WCAG 2.2 AA and the [Global UI Design](../../../../../docs/blueprint/ui-design/README.md#accessibility-and-verification). Automated axe and layout checks run in [`place-discovery.spec.ts`](../place-discovery.spec.ts) and cannot judge the points below.

The responses come from a local stand-in, not from the backend. A pass here does not establish real integration; that evidence belongs to FEAT-002-T07.

## Setup

Run each command from `apps/web/`, in its own terminal.

```sh
node tests/e2e/manual/discover-mock-api.mjs    # contract-shaped API on http://127.0.0.1:8080
npm run dev                                    # web application, Vite prints the address
```

Open the address Vite prints, then `/places`. The mock serves the 150 `hcm-r1` places, filter options and stand-in photos locally. Weekday and time are accepted but do not narrow results; type, district, price level and keyword do.

Switch what the next requests answer with, from a third terminal:

| Command                                                  | Effect                                                                                |
| -------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| `curl http://127.0.0.1:8080/__mock/scenario/normal`      | Normal answers.                                                                       |
| `curl http://127.0.0.1:8080/__mock/scenario/slow`        | Searches answer after 1.5 seconds, to see loading.                                    |
| `curl http://127.0.0.1:8080/__mock/scenario/unavailable` | Searches and filter options answer `503` (no active release).                         |
| `…/scenario/unavailable-continuation`                    | Only the next page (with a cursor) answers `503`.                                     |
| `…/scenario/stale`                                       | The next **Show more** answers `stale-place-cursor`; then release `hcm-r2` is active. |
| `…/scenario/error`                                       | Searches answer `500`.                                                                |
| `…/scenario/options-unavailable`                         | Filter options answer `503`.                                                          |
| `curl http://127.0.0.1:8080/__mock/reset`                | Back to normal and release `hcm-r1`.                                                  |

Use `Language` and `Theme` in the header to switch Vietnamese or English and System, Light or Dark.

## Step 1 — Keyboard only, then VoiceOver

Do the flows below twice: first with the keyboard only, then with macOS VoiceOver (`Cmd+F5`) and the keyboard. Add a second pass in English.

1. Reach **Discover** (Khám phá) from the header. Check that the page heading is announced and the browser tab title is descriptive.
2. Search `ben thanh`, then `!!!` (no-match), then clear the keyword and search again.
3. On the desktop column (window at least 900 px wide), apply and remove each filter: a type, a district, **Show all** districts, a price level, a weekday with the Select, a time, and **Open now**. Check that focus stays on the control you changed.
4. Remove a value from its chip, then use **Clear filters**.
5. Narrow the window to 390 px. Open **Filters**, change several values, check that nothing is requested until **Apply**, then apply. Open it again, use **Clear filters** in the dialog, and close it with **Escape**.
6. Page with **Show more** until the end. Check that focus lands on the first new card and that the all-shown message is announced.
7. Recover from each state:
   - `unavailable` with the first page, then `normal` and **Try again**;
   - `unavailable-continuation` then **Show more**, then `normal` and **Try again**;
   - `stale` then **Show more**, then **Start again**;
   - `error` then **Try again** after `normal`;
   - `options-unavailable` then reload, and **Try again** in the filter area after `normal`;
   - a no-match keyword and **Clear filters** in the panel.

## Step 2 — Layout and settings

Repeat the layout checks at 320, 390, 768, 1024 and 1440 CSS px. Use the browser's responsive mode, and repeat with each setting:

- 200% zoom (at 320 px, `Cmd +` until 200%);
- viewport height of 480 px, then 600 px (the filter column stops being sticky and the dialog keeps **Clear filters** and **Apply** visible);
- `prefers-reduced-motion: reduce` (DevTools → Rendering → Emulate CSS media feature);
- System, Light and Dark themes;
- Vietnamese and English;
- touch emulation (DevTools device toolbar with touch).

## Expected result

- Focus is visible and the order is logical, with no keyboard trap. Focus stays on a desktop filter after it applies, returns to **Filters** after the dialog closes, lands on the first appended card, and lands on a notice that replaces **Show more**.
- VoiceOver announces legends, checkbox states, the **Show all** expanded state, the weekday Select value, chip removal, result counts, appended pages, and the no-match, release-change, unavailable and error notices, clearly and politely in Vietnamese and English.
- There is no unintended horizontal overflow and no clipped control. Every standalone target is at least 44×44 CSS px. Dialog actions stay visible on short screens. Card images, including the default image, keep the 4:3 area.

## Recording the result

The responsible verifier (phatnguyen975, Project Owner) records, on the FEAT-002-T04.6 issue, for each of T04.6-A, T04.6-B and T04.6-C: pass or fail, the browser and operating-system versions, the screen reader and its version, and any defect with the step and state where it occurred. A failure returns the task to `IN-PROGRESS` for a fix before it is signed off again.
