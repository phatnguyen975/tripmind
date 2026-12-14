# FEAT-008 — Daily Agent Mode Usage Limits UI

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-14

## Scope and Foundations

This prototype designs the two FEAT-008 surfaces:

- an administrator page for the daily Agent Mode limits and their change history;
- the remaining-allowance display beside Start in the Agent Mode workspace.

It applies the [Global UI Design](../../../blueprint/ui-design/README.md) and its [token stylesheet](../../../blueprint/ui-design/styles.css), and reuses the shared [Select and tooltip controls](../../../blueprint/ui-design/controls.js). Its sources are the approved [behavior spec](../spec.md), [API notes](../api-contract.md) and [data impact](../data-impact.md). The OpenAPI paths own all wire shapes: [limits](../../../contracts/paths/planning/admin-agent-usage-limits.yaml), [limit change](../../../contracts/paths/planning/admin-agent-usage-limit.yaml), [history](../../../contracts/paths/planning/admin-agent-usage-limit-changes.yaml), [allowance](../../../contracts/paths/planning/agent-allowance.yaml) and [start](../../../contracts/paths/planning/agent-runs.yaml).

The stakeholder confirmed these decisions on 2026-12-14:

- **Administrator route.** A dedicated `/admin/agent-limits` page holds both limit cards and the change history. It is reached through a **Giới hạn Agent Mode** / **Agent Mode limits** link in the administrator navigation.
- **Start at zero.** When the workspace shows no runs left, Start is disabled. A text reason, a refresh action and a path to Manual Mode sit next to it. Refreshing re-enables Start if runs are actually available.
- **Confirmation.** Saving a value from 1 to 100 needs no confirmation, because it is easy to change back. Saving 0 opens a confirmation dialog, because it pauses new starts for that scope at once.

## Screens and Navigation

| Screen or Surface          | Route and Entry                                                                                                         | Content and Handoff                                                                                                                                                                                                                                                           |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Agent Mode Limits          | `/admin/agent-limits`, through the administrator links in `AppShell`, next to the FEAT-009, FEAT-010 and FEAT-016 links | Page heading and an introduction stating the reset time and that changes take effect immediately. Two limit cards, Individual and Group, are stacked when narrow and side by side from 48rem. A change history panel follows, with a scope Select, a table and **Show more**. |
| Limit Card                 | One per scope                                                                                                           | The current value with a **Default**, **Changed** or **Paused** chip, the last change time or the default note, and the revision. A labelled whole-number field with its rule, a save action named for the scope, and inline feedback.                                        |
| Pause Confirmation         | Saving 0 on a card whose value is above 0                                                                               | A named modal that states what is refused and what continues, with **Cancel** and a destructive **Pause … runs** action.                                                                                                                                                      |
| Access States              | Same route                                                                                                              | Signed-out visitors get the sign-in state. Members and business accounts get **Administrator access required** with a link to their plans. No limit or history data is shown.                                                                                                 |
| Agent Mode Panel Allowance | `/plans/:sessionId`, inside the existing FEAT-006 `AgentPanel` above Start                                              | A bordered allowance group: heading, status chip, refresh icon button, and the sentence for runs left with the reset time. A group session names the group and says the runs are shared. The reason, Manual Mode link and start feedback appear between the group and Start.  |

The FEAT-004 and FEAT-006 itinerary editor, spending and Save stay below the panel and do not change. The prototype shows them only as a labelled placeholder. Creating a manual plan uses the existing FEAT-004 `/plans/new` flow, which the prototype simulates.

### Prototype-Only Elements

The following parts of the demonstration exist only to replay scenarios or to stand in for screens owned elsewhere. Do not implement them. Production keeps the existing `AppShell` header, navigation and footer, and adds only the administrator navigation link and the two surfaces above.

- **Prototype controls footer.** This covers the scenario Select, **Reset scenario**, **Move the clock past midnight**, and the simulated clock and viewer line. The prototype marks this area as not part of the product UI.
- **Editor placeholder.** The dashed panel below the Agent Mode panel and the plan titles stand in for the existing FEAT-004 and FEAT-006 workspace.
- **Simulated navigation and links.** The other administrator links, the **Plans** link, the brand link and the Manual Mode link only announce “Simulated”. Production uses the existing routes.
- **Simulated responses and timing.** The in-page provider, the fixed clock and the delay before results stand in for the real API, the server clock and real latency.

## Flows and States

| Flow                    | Visible Feedback and Recovery                                                                                                                                                                                                                                                                                                          | Behavior and Contract                                                                                                             |
| ----------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| View limits             | Both cards show their value. A value never changed shows **Default** with “Not changed yet; using the default of N”. A changed value shows the last change time and revision. An empty history states that both limits use their defaults.                                                                                             | AC-001. `getAgentUsageLimits`.                                                                                                    |
| Change a limit          | Client-side validation mirrors the `422` rule: missing, non-integer, negative or above-100 values keep the entry, mark the field invalid, show the error text and return focus to the field. A successful save shows “Saved: 5 → 8”, advances the revision and adds the change to the top of the history. Focus moves to the feedback. | AC-002, AC-004. `changeAgentUsageLimit`.                                                                                          |
| Save an unchanged value | The status message says the value is unchanged and that nothing was recorded. The history does not change.                                                                                                                                                                                                                             | AC-006.                                                                                                                           |
| Stale revision          | An alert reports the value and revision now current. The card refreshes, and the administrator's entry stays in the field for review.                                                                                                                                                                                                  | AC-005. `409 agent-usage-limit-revision-stale`.                                                                                   |
| Pause a scope           | Saving 0 opens the confirmation. **Cancel** or Escape keeps the value and returns focus to the save action. Confirming saves 0, shows the **Paused** chip and records the change.                                                                                                                                                      | AC-021, AC-023.                                                                                                                   |
| Browse history          | Newest first. The scope Select filters to **All**, **Individual** or **Group** and resets paging. **Show more** loads the next five. A filter with no matches offers **Show all scopes**. Production loads pages with `nextCursor`.                                                                                                    | AC-007. `listAgentUsageLimitChanges`. The Select offers only valid scopes, so the invalid-filter rejection of AC-008 is API-only. |
| Access denied           | A member or business account sees the access state and no administrator navigation link.                                                                                                                                                                                                                                               | AC-003. `401`, `403 access-denied`.                                                                                               |
| Runs left               | **Runs left** chip. “2 of 5 individual runs left today. Resets at …” or “1 of 10 shared runs left today for &lt;group&gt;”. Start is enabled. A successful start shows the FEAT-006 queued feedback and the count drops by one.                                                                                                        | AC-009, AC-014. `getAgentAllowance`, `startAgentRun` `202`.                                                                       |
| Used up                 | **Used up today** chip. Start is disabled and described by a reason giving the reset time, with a link to edit the draft or create a manual plan.                                                                                                                                                                                      | AC-010, AC-024. `status: exhausted`.                                                                                              |
| Paused                  | **Paused** chip. The sentence omits the reset time. The reason says an administrator paused new runs and that the reset does not restore them. Start is disabled.                                                                                                                                                                      | AC-023. `status: disabled`.                                                                                                       |
| Stale display           | Start is enabled from an older read. A `429` response shows an alert that the runs are used up and the draft is unchanged, with the reset time. The allowance refreshes to 0, Start becomes disabled and focus moves to the alert.                                                                                                     | AC-016. `429 agent-daily-allowance-exhausted` or `-disabled`.                                                                     |
| Reset                   | After local midnight, refreshing shows the new day's full allowance and enables Start. The allowance is not refreshed automatically at midnight; reloading or refreshing reads it again.                                                                                                                                               | AC-012, AC-027.                                                                                                                   |

The backend owns admission, charging and replay. The prototype simulates their visible results with synthetic data. FEAT-006 owns the run progress and result surfaces that follow a successful start.

## Feature Interaction Criteria

- **UI-AC-001 — Limit Form.** Each card has a visible label, a format hint and an error, all associated with the field through `aria-describedby`, and `aria-invalid` when invalid. The input uses `inputmode="numeric"`. Enter submits the form. While a save is pending, the action shows **Saving…** and ignores repeat submissions. The entry is kept after any error.
- **UI-AC-002 — Feedback and Focus.** Save results are a `status` region and conflicts an `alert`. Focus moves to the result after a save. Routine count refreshes are announced without moving focus. A rejected start moves focus to its alert, because Start becomes disabled.
- **UI-AC-003 — Pause Dialog.** The dialog is a modal `dialog` named by its heading. Focus starts on **Cancel**. The icon-only close button has a localized name. Escape and **Cancel** restore focus to the save action.
- **UI-AC-004 — Disabled Start.** A disabled Start references the visible reason with `aria-describedby`. The reason always offers the Manual Mode path. The refresh icon button has a localized accessible name and a tooltip that is available on hover and focus.
- **UI-AC-005 — History Table.** From 48rem the history is a table inside a named, keyboard-scrollable region. Narrower layouts stack each change with visible cell labels, as the global table rules define. Times use the active locale in Ho Chi Minh City time. Changes read “previous → new”. Times read “00:00 ngày 21/12/2026” or “00:00 on 21 Dec 2026”, and the time and date never wrap apart. The heading and the scope filter share one centered row, with the filter's label inline before its Select. The filter is hidden while there is no history.
- **UI-AC-006 — Status Language.** Chips use the shared treatments. Success styling marks **Default** and **Runs left**, pending styling marks **Changed** and **Used up today**, and error styling marks **Paused**. The text always carries the meaning without relying on color.
- **UI-AC-007 — Shared Rules.** Themes, languages, 44 CSS px targets, focus visibility, reflow and reduced motion follow the [Global UI Design](../../../blueprint/ui-design/README.md#accessibility-and-verification). Page changes set the document title and focus the heading.

## Demonstration and Replay

From the repository root, run:

```sh
python -m http.server 4191 --bind 127.0.0.1 --directory docs
```

Open `http://127.0.0.1:4191/features/FEAT-008/ui-prototype/`. Choose a scenario under **Prototype controls** at the bottom of the page. That area is a replay tool, not part of the design. Choosing a scenario, or **Reset scenario**, restores its starting state. Language and theme are in the header. The simulated clock is 15:30 on 2026-12-20 in Ho Chi Minh City, except in S10. [Fixtures](data/fixtures.js) hold synthetic state shaped like the canonical OpenAPI examples.

| Scenario                      | Entry State                                                              | Actions and Expected Result                                                                                                                                                                                      | Acceptance                     |
| ----------------------------- | ------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------ |
| S1 Admin: defaults            | Administrator. Both limits at their defaults and no history.             | Cards show 5 and 10 with **Default**. The history shows its empty state.                                                                                                                                         | AC-001                         |
| S2 Admin: change and history  | Administrator. Six earlier changes, revision 4 on both scopes.           | Invalid values are rejected in place. Saving 8 shows “5 → 8” and revision 5, and adds the change to the history. Saving 8 again records nothing. **Show more** and the scope filter page and filter the history. | AC-002, AC-004, AC-006, AC-007 |
| S3 Admin: revision conflict   | Another administrator changes the individual limit before the next save. | Saving 9 shows an alert reporting 7 at the new revision. The card refreshes and 9 stays in the field.                                                                                                            | AC-005                         |
| S4 Admin: pause group runs    | Same as S2.                                                              | Saving 0 on the group card opens the confirmation. Escape cancels. Confirming shows **Paused** and adds “10 → 0”.                                                                                                | AC-021, AC-023                 |
| S5 Member opens admin page    | Lan, a member.                                                           | **Administrator access required**, with no administrator link.                                                                                                                                                   | AC-003                         |
| S6 Individual: runs left      | Lan's individual session with 3 of 5 runs used.                          | 2 of 5 runs left. Start queues a run and the count shows 1 of 5.                                                                                                                                                 | AC-009, AC-014                 |
| S7 Individual: used up        | Lan has used 5 of 5.                                                     | **Used up today**. Start is disabled, with the reason, the reset time and the Manual Mode link.                                                                                                                  | AC-024                         |
| S8 Group: stale runs left     | Bình's group session last read 1 of 10. An's start has since used it.    | Start returns the used-up alert with the reset time. The count refreshes to 0 and Start is disabled.                                                                                                             | AC-010, AC-016                 |
| S9 Group: paused              | An's group session with the group limit at 0.                            | **Paused**. The sentence has no reset time and says the reset does not restore runs. Start is disabled.                                                                                                          | AC-023                         |
| S10 Individual: past midnight | Lan has used 5 of 5 at 23:59:30.                                         | **Move the clock past midnight**, then refresh: 5 of 5 left and Start is enabled.                                                                                                                                | AC-012, AC-027                 |

### Browser Verification

On 2026-12-14 a Playwright script ran the candidate in Chromium 1255 against a local static server. All 68 checks passed:

- **Scenario replay:** every scenario above, with its actions and expected text, field state, focus target and disabled state. There were no console or page errors.
- **Languages and themes:** Vietnamese in Light and English in Dark, including the document language and the localized rejection text.
- **Automated accessibility:** axe-core with the WCAG 2.0, 2.1 and 2.2 A and AA rules found no violations. It ran on S1, S2, the S4 dialog, S6, S7 and S8 after the rejection in Vietnamese Light, and on S1, S2, S8 and S9 in English Dark.
- **Layout:** S2 and S8 at 320, 390, 767, 768, 1024 and 1440 CSS px. No page-level horizontal scroll appeared. The history stacks below 768 px and becomes a table at 768 px. Every visible control on S2 was at least 44 by 44 CSS px.
- **History header:** the heading, the filter label and the Select trigger share one vertical center at 1280 px in Dark and 390 px in Light. The filter is hidden when the history is empty.
- **Keyboard:** Enter submits the limit form, the scope Select changes by keyboard, Escape closes the pause dialog and restores focus, and the history region is named and focusable.
- **Visual review:** screenshots of S2, S4 and S8 in both themes at 320, 390 and 1280 px.

Limitations:

- No screen reader was used. Automated checks do not establish full WCAG conformance.
- Zoom to 200%, touch input and short viewports were not checked separately.
- Production behavior depends on the real API and on the existing `AppShell` and `AgentPanel` integration.

The stakeholder approved this prototype on 2026-12-14 at revision `f4ba827af310d7c1287a275e6411195f726649ec`.
