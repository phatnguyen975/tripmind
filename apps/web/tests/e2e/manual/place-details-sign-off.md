# Place Details — Manual Keyboard, Screen Reader and Responsive Sign-Off

This procedure supports FEAT-002-T05.7. The responsible verifier confirms keyboard, screen-reader, touch and responsive use of Place Details (`/places/{placeId}`) and Not Found against WCAG 2.2 AA and the [Global UI Design](../../../../../docs/blueprint/ui-design/README.md#accessibility-and-verification). Automated axe and layout checks run in [`place-details.spec.ts`](../place-details.spec.ts) and cannot judge the points below.

The responses come from a local stand-in, not from the backend, the media service or the tile service. A pass here does not establish real integration; that evidence belongs to FEAT-002-T07.

## Setup

Run each command from `apps/web/`, in its own terminal.

```sh
node tests/e2e/manual/discover-mock-api.mjs                                    # contract-shaped API on http://127.0.0.1:8080
VITE_MAP_TILE_URL='http://127.0.0.1:8080/tiles/{z}/{x}/{y}.png' npm run dev    # web application, Vite prints the address
```

The second command makes the map load its tiles from the stand-in, so the run does not call the OpenStreetMap tile service. Open the address Vite prints, then `/places`.

The stand-in serves:

- the 150 `hcm-r1` places for Discover;
- the contract-shaped details of `p002`, `p019`, `p054`, `p109`, `p900` and `p901`, the same fixtures as the browser suite. `p900` and `p901` are not in the 150, so open them by address (`/places/p900`);
- generated details for every other card, so each card opens. Their facts are placeholders (one street-precision location, daily 08:00–17:00 hours, no options), so judge the real content on the six fixtures above;
- `404 place-not-found` for any other address, such as `/places/p999` or `/places/a%2Fb`;
- stand-in photos and map tiles.

Switch what the next requests answer with, from a third terminal:

| Command                                                          | Effect                                                           |
| ---------------------------------------------------------------- | ---------------------------------------------------------------- |
| `curl http://127.0.0.1:8080/__mock/scenario/normal`              | Normal answers.                                                  |
| `curl http://127.0.0.1:8080/__mock/scenario/details-unavailable` | Place details answer `503` (no active release).                  |
| `curl http://127.0.0.1:8080/__mock/scenario/details-error`       | Place details answer `500`.                                      |
| `curl http://127.0.0.1:8080/__mock/scenario/image-failure`       | The first photo of `p002` answers `404`, so it cannot be loaded. |
| `curl http://127.0.0.1:8080/__mock/reset`                        | Back to normal and release `hcm-r1`.                             |

The Discover scenarios in [discover-sign-off.md](discover-sign-off.md) work too. Use `Language` and `Theme` in the header to switch Vietnamese or English and System, Light or Dark. Reload the page after switching a scenario so the next request meets it.

## Step 1 — Keyboard only, then VoiceOver

Do the flows below twice: first with the keyboard only, then with macOS VoiceOver (`Cmd+F5`) and the keyboard. Add a second pass in English.

1. Use **Show more** on Discover at least once, open `p002` from its card, then use **Back to results**. Repeat with a card from a later page. Check that the page heading takes focus on arrival, the tab title names the place, and focus returns to the opened card with the same loaded pages and no new loading state.
2. Open `p109` in English, then `p054`, `p019` and `p900`, each by address and from its card.
3. Trigger the failed `p002` image with `image-failure`, then reload `/places/p002`.
4. Open `/places/p999`. Then use `details-unavailable` and `details-error`, reload a place each time, and recover from each with **Try again** after `normal`.

In every flow, reach with the keyboard: **Back to results**, every photo attribution link, the source links, the map, **Open in OpenStreetMap**, the Not Found link and **Try again**.

## Step 2 — Layout and settings

Repeat the layout checks on `p002` and `p054` at 320, 390, 768, 1024 and 1440 CSS px. Use the browser's responsive mode, and repeat with each setting:

- 200% zoom (at 320 px, `Cmd +` until 200%);
- `prefers-reduced-motion: reduce` (DevTools → Rendering → Emulate CSS media feature);
- System, Light and Dark themes;
- Vietnamese and English;
- touch emulation (DevTools device toolbar with touch).

## What to judge

- **T05.7-A, keyboard:** the listed targets are reachable. Focus is visible, the order is logical, the map does not trap focus, and **Back to results** returns focus to the opened card.
- **T05.7-B, screen reader (VI and EN):** the heading, the chips, the price level text, the hours table with closed days and next-day closings, the unresolved option status, the photo attribution, the approximate-location note and the text equivalent of the map are announced clearly.
- **T05.7-C, layout:** no clipped content at the widths and at 200% zoom on 320 px. The hours table keeps two columns. Photos and the default image keep the 4:3 area, also after a load failure. Reduced motion, the three themes and touch emulation behave. Every standalone target is at least 44×44 CSS px.

## Expected result

Visible focus and logical order without traps, focus on the heading on arrival and on the opened card after **Back to results**, and clear, localized announcements of every fact listed under T05.7-B. There is no unintended horizontal overflow, every standalone target is at least 44×44 CSS px, and the map is supplementary to its text equivalent.

Known limit going in: the zoom buttons of the map keep English labels ("Zoom in", "Zoom out") in the Vietnamese interface. Record how it sounds with VoiceOver rather than treating it as a surprise.

## Recording the result

The responsible verifier (phatnguyen975, Project Owner) records, on the FEAT-002-T05.7 issue (#128), for each of T05.7-A, T05.7-B and T05.7-C: pass or fail, the browser and operating-system versions, the screen reader and its version, and any defect with the step and state where it occurred. A failure returns the task to `IN-PROGRESS` for a fix before it is signed off again.
