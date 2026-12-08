# FEAT-009 — Feature UI Design

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-08

## Scope and Foundations

The prototype covers administrator business account provisioning, invitation listing and filtering, invitation reissuance and revocation, and recipient activation with password setup and optional avatar upload. It applies the [Global UI Design](../../../blueprint/ui-design/README.md), [Behavior Specification](../spec.md), [API Contract Notes](../api-contract.md), and [Data Impact](../data-impact.md). Wire shapes remain owned by the [Business Invitations OpenAPI paths](../../../contracts/paths/accounts/).

The stakeholder approved these UI and routing decisions on 2026-12-08:

- **Administrator workspace:** Lives at `/admin/business-invitations` and adds a **Business invitations** navigation link in `AppShell`, visible only when `account.role === "admin"`.
- **Recipient activation:** Lives at `/business-invitations/activate` outside `RedirectIfAuthenticated` (so an existing browser session can open the link and be replaced on activation). Reads `?token=...` into memory, strips it from the visible URL via `history.replaceState`, and inspects the link via `POST /business-invitations/preview`.
- **Admin layout and confirmation:** Uses an **Invite business** modal dialog for provisioning, 3 independent Select filters (`accountStatus`, `invitationStatus`, `deliveryState`) plus **Clear filters**, a keyboard-scrollable table from `768 px` (`48 rem`) and stacked cards below `768 px`, **Show more** cursor pagination, and a confirmation dialog before revoking an open invitation.

## Screens and Navigation

| Screen                                               | Purpose and Navigation                                                                                                               | Layout                                                                                                                                   |
| ---------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------- |
| Business Invitations (`/admin/business-invitations`) | Lists provisioned business accounts, statuses, delivery errors, and **Reissue** / **Revoke** actions; reached from header.           | Header row with **Invite business** primary button, 3-column filter bar + **Clear filters**, responsive table/cards, and **Show more**.  |
| Invite Business Modal                                | Collects required `displayName` and canonical `email`; submits `POST /admin/business-invitations`.                                   | Modal dialog with title, close button, required field indicators, field-level errors, and **Cancel** / **Create & send invitation**.     |
| Revoke Confirmation Modal                            | Confirms irreversible revocation of an `open` invitation before `POST /admin/business-invitations/{accountId}/revocation`.           | Modal dialog naming the business, explaining the account remains `pending_activation`, and offering **Cancel** / **Confirm revocation**. |
| Activate Business (`/business-invitations/activate`) | Displays read-only business name, email, and expiry; collects compliant password and optional avatar; submits `multipart/form-data`. | Centered narrow card with business summary `<dl>`, password input + visibility toggle + 5-item policy checklist, optional avatar box.    |
| Account (`/account`, FEAT-001)                       | Destination after successful activation; displays `Business account` role chip and uploaded or default avatar.                       | Reuses FEAT-001 `AccountPage` without member-only `Interests` tab; shows a success banner immediately after activation.                  |
| State & Error Views                                  | Handles `401` unauthenticated, `403` non-admin, empty first-use/filtered lists, and expired/unusable/missing activation links.       | Centered card with descriptive heading, explanation, and single next action (**Sign in**, **Go to account**, or **Clear filters**).      |

### Cross-Feature Touchpoints

- **`AppShell` (`apps/web/src/app/layouts/AppShell.tsx`):** Gains the role-gated `Business invitations` nav link for `account.role === "admin"`; header avatar already renders `account.avatarUrl` or initial fallback.
- **`AccountPage` (`apps/web/src/features/accounts/pages/AccountPage.tsx`):** Already supports `business` and `admin` roles without member-only interests; receives an optional post-activation welcome notice.
- **`App.tsx` Routing:** Registers `/admin/business-invitations` under `RequireAuth` (with `admin` role check) and `/business-invitations/activate` outside `RedirectIfAuthenticated`.

## Flows and States

| Flow                          | States and Outcomes                                                                                                                                                                                                                    | Behavior and Contract                                                                                                                                                                                                 |
| ----------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Admin List & Filters          | Loading, list with status chips (`pending_activation`/`active`/`suspended`, `open`/`expired`/`revoked`/`consumed`, `sent`/`failed` + `deliveryErrorCode`), empty first-use, empty filtered, **Show more** pagination, and error retry. | `AC-004`, `AC-005`, `FR-003`. [List](../../../contracts/paths/accounts/admin-business-invitations.yaml).                                                                                                              |
| Provision Business            | Modal validation (`displayName` required/≤120, valid `email`), `409 email-already-in-use` banner, `201 sent` success banner, and `201 failed` warning banner preserving account for retry.                                             | `AC-001`, `AC-003`, `AC-009`, `AC-010`, `FR-001`, `FR-002`. [Create](../../../contracts/paths/accounts/admin-business-invitations.yaml).                                                                              |
| Reissue & Rate Limits         | Available for `pending_activation` businesses; revokes prior link immediately; surfaces `429 reissue-rate-limited` with `retryAvailableAt` and displays `reissueAvailableAt` cooldown hint.                                            | `AC-003`, `AC-012`–`AC-015`, `FR-004`. [Reissue](../../../contracts/paths/accounts/admin-business-invitation-reissue.yaml).                                                                                           |
| Explicit Revocation           | Available only when `latestInvitation.status === "open"`; opens confirmation dialog, marks link `revoked`, keeps account `pending_activation`.                                                                                         | `AC-016`, `FR-005`. [Revocation](../../../contracts/paths/accounts/admin-business-invitation-revocation.yaml).                                                                                                        |
| Link Inspection & Activation  | Extracts `?token` and strips URL; `preview` renders business info without consuming link; password field updates live policy checklist; optional avatar previews file and supports removal.                                            | `AC-001`, `AC-002`, `AC-018`, `FR-006`, `FR-007`. [Preview](../../../contracts/paths/accounts/business-invitation-preview.yaml), [Activation](../../../contracts/paths/accounts/business-invitation-activation.yaml). |
| Recoverable Activation Errors | Weak password (`422`), unsupported avatar (`422`), oversized avatar > 2 MiB (`413`), and storage outage (`503`) keep the form and live link usable for retry or avatar removal.                                                        | `AC-022`, `AC-023`, `FR-008`.                                                                                                                                                                                         |
| Terminal Link Errors          | Missing token, expired 72-hour link (`422 business-invitation-expired`), and unknown/revoked/consumed/suspended link (`422 business-invitation-unusable`) render non-leaking state views.                                              | `AC-012`, `AC-019`, `AC-020`, `AC-025`.                                                                                                                                                                               |
| Session Replacement & Locale  | Successful activation replaces any existing browser session with `role: "business"` and opens `/account`. Vietnamese (`vi`) is default; switching to English (`en`) updates all UI copy.                                               | `AC-006`, `AC-007`, `FR-009`, `FR-010`.                                                                                                                                                                               |

## Feature Interaction Criteria

- **UI-AC-001:** **Invite business** and **Revoke** modal dialogs set `role="dialog"` and `aria-modal="true"`, move focus into the dialog on open, close on `Escape` or close/cancel buttons, and restore focus to the triggering control.
- **UI-AC-002:** Form controls have visible `<label>` elements, required indicators, `aria-invalid`, and field error messages linked via `aria-describedby`; submitting invalid input moves focus to the first invalid field.
- **UI-AC-003:** The password input pairs a **Show/Hide password** toggle (`aria-pressed`) with a live 5-item policy checklist visible before entry.
- **UI-AC-004:** Optional avatar selection accepts JPEG/PNG/WebP up to 2 MiB, shows a circular preview and selected file size, and provides **Remove selected image** to revert to the default avatar.
- **UI-AC-005:** From `768 px`, the invitations table sits inside a keyboard-scrollable region (`tabindex="0"`, `role="region"`); below `768 px`, each record renders as a stacked card with equivalent labels and actions.
- **UI-AC-006:** Admin mutations announce outcomes via a polite live region (`aria-live="polite"`) and display dismissible/clear `role="alert"` banners for action results and errors.
- **UI-AC-007:** Route transitions focus `#page-heading` (`tabindex="-1"`) and update `document.title` for the active locale (`vi` / `en`).
- **UI-AC-008:** Theme (`system`, `light`, `dark`), localization (`vi`, `en`), contrast (WCAG 2.2 AA), 44×44 CSS px targets, and reduced motion follow [Global UI Design](../../../blueprint/ui-design/README.md#accessibility-and-verification).

The approved prototype demonstration is recorded at commit `a2e8a6999f87f27f6ecd28645901c40054b399b1`.

## Demonstration and Replay

From the repository root, run:

```sh
python -m http.server 4189 --bind 127.0.0.1 --directory docs
```

Open `http://127.0.0.1:4189/features/FEAT-009/ui-prototype/`. Use the collapsible **Prototype Controls** panel at the bottom right to switch the active viewer (`Admin Minh`, `Linh`, `Signed out`), simulate email delivery or media storage failures, advance the simulated clock (`+1 min`, `+72 hrs`), jump directly to activation link states, or **Reset prototype**.

| Scenario                 | Replay                                                                                                                                                                   | Expected Result                                                                                            | Acceptance                   |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------- | ---------------------------- |
| Provision & Activate     | Click **Invite business**, submit `"Phở 2026"` / `"pho2026@example.test"`, then open **Prototype Controls** → **Recipient: Live link** and set password `"Craft#2026!"`. | Account created with `sent` delivery; activation form shows name/email; activation signs in to `/account`. | `AC-001`, `AC-002`           |
| Delivery Failure & Retry | In Prototype Controls set Email provider to **Simulate delivery failure**, invite a business, then restore provider, advance `+1 min`, and click **Reissue**.            | Initial row shows `failed` (`provider_unavailable`); reissue revokes prior link and marks delivery `sent`. | `AC-003`, `AC-013`, `AC-014` |
| Filters & Pagination     | Filter by `deliveryState: failed`, click **Clear filters**, and click **Show more**.                                                                                     | List filters accurately, resets cleanly, and loads remaining page via cursor.                              | `AC-004`                     |
| Revoke & Unusable Link   | Click **Revoke** on an open row, confirm in the dialog, then open **Prototype Controls** → **Recipient: Revoked link**.                                                  | Prior link reports unusable; account stays `pending_activation` for future reissuance.                     | `AC-016`, `AC-019`           |
| Recoverable Errors       | Open **Recipient: Live link**, submit weak password `"weak"`, or enable **Simulate upload failure** with a valid PNG, then fix/remove avatar and resubmit.               | Error feedback preserves the live link; correcting input or removing avatar completes activation.          | `AC-022`, `AC-023`           |
| Expiry & Access Denial   | Switch viewer to `Linh (member)` or `Signed out`; or open **Recipient: Expired link** (or advance clock `+72 hrs`).                                                      | Admin page shows `403`/`401` state views; expired link shows `Link expired` view without leaking tokens.   | `AC-008`, `AC-012`, `AC-025` |

## Browser Verification

On 2026-12-08, the prototype was verified in headless Chromium via Playwright and `@axe-core/playwright` (`wcag2a`, `wcag2aa`, `wcag22aa`) against `http://127.0.0.1:4189/features/FEAT-009/ui-prototype/`:

- **Responsive & Overflow:** Checked `320`, `390`, `768`, `1024`, and `1440` CSS px viewports with zero horizontal overflow (`scrollWidth <= clientWidth`).
- **Accessibility (Automated):** Zero WCAG 2.2 AA violations on the Admin list (`light` + `vi` and `dark` + `en`), Invite Business modal, Activation page (including URL token stripping via `history.replaceState`), and post-activation Account page.
- **Interactive Flows:** Verified modal validation, business creation, revocation confirmation, URL token extraction/stripping, weak-password recovery, and business activation to `/account` with zero console or page errors.
- **Limitations:** Prototype uses synthetic fixtures and in-memory state; manual screen-reader (NVDA/VoiceOver) and physical touch-device testing remain production implementation verification obligations (`TS-08`).
