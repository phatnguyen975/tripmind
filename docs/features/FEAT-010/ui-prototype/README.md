# FEAT-010 — Feature UI Design

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-09

## Scope and Foundations

The prototype covers administrator account search, filtering, detail inspection, suspension, and reactivation for `member` and `business` accounts. It applies the [Global UI Design](../../../blueprint/ui-design/README.md), [Behavior Specification](../spec.md), [API Contract Notes](../api-contract.md), and [Data Impact](../data-impact.md). Wire shapes remain owned by the [Account Administration OpenAPI paths](../../../contracts/paths/accounts/).

The stakeholder approved these UI and routing decisions on 2026-12-09:

- **Administrator workspace:** Split into two dedicated routes — `/admin/accounts` (Account Administration list, search, and filters) and `/admin/accounts/:accountId` (Managed Account Detail, `statusHistory`, and actions) — reached via **Quản lý tài khoản** / **Account administration** in `AppShell` when `account.role === "admin"`.
- **Cross-feature navigation:** Pending `business` accounts on `/admin/accounts/:accountId` link directly to `/admin/business-invitations` ([FEAT-009](../../FEAT-009/ui-prototype/README.md)) for invitation management.
- **Confirmation & delivery feedback:** Suspending or reactivating opens an accessible confirmation modal (`reason` required 1–500 chars for suspend; optional ≤ 500 chars for reactivate). Post-commit email failures (`deliveryState === "failed"`) display a clear alert banner and status chip with `deliveryErrorCode`.

## Screens and Navigation

| Screen | Purpose and Navigation | Layout |
| --- | --- | --- |
| Account Administration (`/admin/accounts`) | Search (`q`), filter (`role`, `status`), and paginate managed `member` and `business` accounts; links to detail view. | Header row, 4-column filter bar (search + 2 styled `Select`s + **Clear filters**), responsive table (`≥ 768 px`) / stacked cards (`< 768 px`), and **Show more**. |
| Managed Account Detail (`/admin/accounts/:accountId`) | Inspect administrative metadata, `signInMethods`, `activeSessionCount`, and up to 50 recent `statusHistory` entries; trigger **Suspend** or **Reactivate**. | Back link + heading + primary action button, 2-column responsive grid (Metadata `<dl>` card + Status History card). |
| Suspend / Reactivate Modal | Confirms status transition and collects trimmed `reason`. | `role="dialog" aria-modal="true"` with title, close button, textarea with `aria-invalid`/`aria-describedby`, and **Cancel** / **Confirm**. |
| State & Error Views | Handles `401` unauthenticated, `403` non-admin, `404` nonexistent/`admin` target, and empty filtered results. | Centered card with descriptive heading, explanation, and single next action. |

### Cross-Feature Touchpoints

- **`AppShell` (`apps/web/src/app/layouts/AppShell.tsx`):** Adds the role-gated `Account administration` nav link alongside `Business invitations` for `account.role === "admin"`.
- **`App.tsx` Routing:** Registers `/admin/accounts` and `/admin/accounts/:accountId` under `RequireAuth` with `admin` role check.
- **FEAT-009 (`/admin/business-invitations`):** Linked from `pending_activation` `business` detail views.

## Flows and States

| Flow | States and Outcomes | Behavior and Contract |
| --- | --- | --- |
| List, Search & Filters | Keyword `q`, `role` (`member`/`business`), `status` (`active`/`pending_activation`/`suspended`), empty filtered state with **Clear filters**, and **Show more** cursor pagination. | `AC-001`, `AC-002`, `FR-001`. [List](../../../contracts/paths/accounts/admin-accounts.yaml). |
| Inspect Account | Non-private metadata, `signInMethods`, `activeSessionCount`, `statusHistory`; excludes `interest_tags`, personal caps, hashes, and provider subjects; `404` on `admin` or unknown UUID. | `AC-003`, `AC-006`, `AC-015`, `FR-002`. [Inspect](../../../contracts/paths/accounts/admin-account.yaml). |
| Suspend & Email Outcome | Requires `1–500` char `reason`, revokes sessions (`activeSessionCount: 0`), updates `statusHistory[0]`, and surfaces `sent` or `failed` (`deliveryErrorCode`) alert. | `AC-007`, `AC-008`, `AC-011`, `AC-012`, `FR-003`. [Suspension](../../../contracts/paths/accounts/admin-account-suspension.yaml). |
| Reactivate & Conflicts | Optional `reason` (`≤ 500` chars), restores `active` (`activatedAt != null`) or `pending_activation` (`activatedAt == null`), and surfaces `409` stale conflict banner. | `AC-009`, `AC-010`, `AC-013`, `AC-014`, `FR-004`. [Reactivation](../../../contracts/paths/accounts/admin-account-reactivation.yaml). |
| Access & Localization | `401`/`403` state views for signed-out/non-admin callers; Vietnamese (`vi`, default) and English (`en`), `system`/`light`/`dark` themes. | `AC-004`, `AC-005`, `FR-006`. |

## Feature Interaction Criteria

- **UI-AC-001:** Suspend and Reactivate modal dialogs set `role="dialog"` and `aria-modal="true"`, move focus into the textarea on open, close on `Escape` or close/cancel buttons, and restore focus to the triggering control.
- **UI-AC-002:** Form controls have visible `<label>` elements, required indicators, `aria-invalid`, and field error messages linked via `aria-describedby`.
- **UI-AC-003:** From `768 px`, the accounts table sits inside a keyboard-scrollable region (`tabindex="0"`, `role="region"`); below `768 px`, each record renders as a stacked card with equivalent labels and actions.
- **UI-AC-004:** Status transitions and errors render clear `role="alert"` banners (`alert-success` / `alert-error`) and distinct status chips (`chip-success`, `chip-pending`, `chip-error`).
- **UI-AC-005:** Route transitions focus `#page-heading` (`tabindex="-1"`) and update `document.title` for the active locale (`vi` / `en`).
- **UI-AC-006:** Theme (`system`, `light`, `dark`), localization (`vi`, `en`), contrast (WCAG 2.2 AA), and 44×44 CSS px targets follow [Global UI Design](../../../blueprint/ui-design/README.md#accessibility-and-verification).

## Demonstration and Replay

From the repository root, run:

```sh
python -m http.server 4190 --bind 127.0.0.1 --directory docs
```

Open `http://127.0.0.1:4190/features/FEAT-010/ui-prototype/`. Use **Prototype Controls** at the bottom right to switch viewer (`Admin Minh`, `Linh (member)`, `Signed out`), toggle **Simulate email delivery failure** or **Simulate 409 stale conflict**, jump to `404 Target`, or **Reset prototype**.

## Browser Verification

- **Scope:** Verified responsive layout (`320`–`1440` CSS px), `vi`/`en` localization, `system`/`light`/`dark` themes, keyboard modal focus/Escape, and all 4 prototype scenarios using synthetic fixtures.
