# Feature UI Design — FEAT-013 Production Planner Operations

> **Specification:** [spec.md](../spec.md)
> **API Contract:** [GET /version](../../../contracts/paths/system/version.yaml), [API Contract Notes](../api-contract.md)
> **Global UI Design:** [Global UI Design](../../../blueprint/ui-design/README.md), [Shared Tokens](../../../blueprint/ui-design/styles.css)

## Scope and Foundations

`FEAT-013` adds no new product pages or routes. Its owned UI surface is the **Release Revision indicator** in the shared `AppShell` footer (`FR-002`, `BR-001`, `AC-019`) and the public **Agent Mode exposure flag** (`VITE_AGENT_MODE`, `FR-021`, `BR-003`, `AC-022`).

Approved decisions from the UI design session:

- **Compact Footer Trigger + Detail Popover:** The footer displays a compact button with the build label and `shortRevision` in monospace, paired with an anchored popover showing the full 40-character Web bundle SHA, the live Backend `GET /version` SHA, `builtAt`, parity status (`Matched` / `Mismatch` / `API unavailable`), and Copy/Recheck controls.
- **Non-Blocking Degradation:** Transient `GET /version` failures or revision mismatches never block product workflows or raise intrusive error toasts. A mismatch adds a compact status chip on the footer trigger and details inside the popover; an unavailable API shows `Unavailable` only inside the popover.
- **Global Design Inheritance:** Uses semantic tokens from `docs/blueprint/ui-design/styles.css`, `>= 44x44 CSS px` interactive targets, `System` / `Light` / `Dark` themes, and `vi` / `en` localization.

## Screens and Navigation

- **Shared `AppShell` Footer (All Product & Auth Routes):**
  - Left side: Existing product tagline (`t("common.footer")`).
  - Right side: Existing `Credits` link (`/credits`), the new **Revision Trigger** (`Phiên bản <shortRevision>` / `Build <shortRevision>`), and copyright notice.
  - Responsive layout: Flex-wraps cleanly at `320px` and `390px` with `>= 44px` target heights; aligns horizontally on the right at `>= 640px`.
  - Popover placement: Opens above the footer (`inset-block-end: calc(100% + 0.5rem)`), aligned to the start on narrow screens and to the end on `>= 40rem`, bounded by `min(24rem, calc(100vw - 2 * var(--gutter)))`.
- **Cross-Feature Touchpoint (`/plans` & Planning Entry Points):**
  - Controlled by `VITE_AGENT_MODE` (`env.ts` -> `agentMode`). When `false` in public builds, Agent Mode entry points stay hidden while Manual Mode and all other features remain usable (`FR-021`, `AC-022`).

## Flows and States

1. **Initial Load & Revision Parity (`AC-019`, `AC-027`):**
   - Web renders its build-time `shortRevision` immediately without waiting on the API.
   - Client queries `GET /version` (`Cache-Control: no-store`).
   - **Matched:** Both full `revision` strings match -> no warning chip on trigger; popover shows `Matched` (`chip--ok`).
   - **Mismatch:** `GET /version` returns a different `revision` (e.g., after a partial deploy or rollback) -> trigger shows compact `Mismatch` chip (`chip--err`); popover compares both full SHAs.
   - **API Unavailable:** Network error or `5xx` -> trigger shows no error badge; popover shows `API unavailable` (`chip--warn`), disables API copy button, and offers `Recheck API`.
2. **Popover Open, Copy & Dismissal:**
   - Activating the trigger opens the dialog (`aria-expanded="true"`), moves focus to the Close button, supports `Escape` or outside click to close, and restores focus to the trigger on close.
   - Activating `Copy` copies the full 40-character SHA and announces confirmation via `aria-live="polite"`.
3. **Exposure Gate (`AC-022`):**
   - `VITE_AGENT_MODE=false` hides Agent Mode entry points while Manual Mode stays available.

## Feature Interaction Criteria

- **Touch Targets & Reflow:** Trigger button, Close button, `Copy`, `Recheck API`, and `Credits` link all meet `>= 44 CSS px` height; full 40-character SHAs use `word-break: break-all` inside the popover so `320px` and `200%` text enlargement cause zero horizontal page overflow.
- **Accessibility:** Semantic `role="dialog"` with `aria-labelledby`, `aria-expanded` on trigger, `Escape` dismissal with focus restoration, visible `:focus-visible` outlines, status chips paired with text labels (never color alone), and polite live-region announcements for copy/recheck actions.
- **Localization & Themes:** Supports `vi` (default) and `en`, plus `system`, `light`, and `dark` themes.

## Demonstration and Replay

Start a local static server from the repository root:

```sh
python -m http.server 4180 --bind 127.0.0.1 --directory docs/features/FEAT-013/ui-prototype
```

Open `http://127.0.0.1:4180/` in Chromium, select any scenario from the top **Scenario** selector (`data/scenarios.json`), or click **Reset** to replay.

| Scenario ID                | Focus & Acceptance | Expected Result                                                                        |
| -------------------------- | ------------------ | -------------------------------------------------------------------------------------- |
| `matched-public`           | `AC-019`, `AC-022` | Footer shows `07f990ef`, popover shows `Matched`, Agent Mode is hidden (`Manual` on).  |
| `matched-agent-authorized` | `AC-019`, `AC-022` | Footer shows `07f990ef`, popover shows `Matched`, Agent Mode is enabled.               |
| `revision-mismatch`        | `AC-019`, `AC-027` | Footer shows `Mismatch` chip; popover compares Web `07f990ef...` vs API `e5f6a7b8...`. |
| `api-unavailable`          | `AC-005`, `AC-019` | Footer stays non-blocking; popover shows `API unavailable` and enables `Recheck API`.  |
| `local-dev`                | `AC-019`           | Footer shows `dev`; popover shows `dev` and `Unbuilt (dev)` for `builtAt`.             |

### Verification Evidence & Limitations

- **Verified:** Prettier formatting check (`docs/contracts/node_modules/.bin/prettier.cmd --check`) and live Chromium browser inspection across viewports (`320px`, `390px`, `768px`, `1440px`), `vi`/`en` locales, `light`/`dark` themes, keyboard `Escape` + focus restoration, and all five scenarios.
- **Limitations:** `GET /version` responses and `VITE_AGENT_MODE` state are simulated from `data/scenarios.json`; production React + Tailwind implementation in `apps/web/src/app/layouts/AppShell.tsx` remains separate work.
