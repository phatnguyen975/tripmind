# Account Journeys — Manual Accessibility and Provider Sign-Off

This record supports **FEAT-001-T12.11** (Engineering keyboard and screen-reader confirmation) and **FEAT-001-T12.12** (Operations real-provider confirmation on an authorized isolated candidate) under [issue #21](https://github.com/phatnguyen975/tripmind/issues/21).

> **Confidentiality Rule:** Never record raw passwords, activation codes, recovery links, reset tokens, access tokens, or refresh cookies in this file, in issue comments, or in retained artifacts. Use synthetic accounts only and keep unfinished behavior confined to isolated environments.

## Part 1 — Keyboard and Screen-Reader Sign-Off (FEAT-001-T12.11)

**Responsible Verifier:** `phatnguyen975` (Engineering)

### Setup

Run the full-stack journey harness or start the local web app (`npm run dev` in `apps/web/`) against an isolated backend (`go run ./cmd/server` in `apps/backend/`). Open the web app in Chromium.

### Procedure and Expected Results

Complete each journey twice: first using **keyboard only** (`Tab`, `Shift+Tab`, `Enter`, `Space`, `ArrowUp`/`ArrowDown`, `Home`/`End`), then with a **screen reader** enabled:

1. **Registration and Email Activation (`/register` → `/register/verify` → `/account`):**
   - Navigate every field (`#register-display-name`, `#register-email`, `#register-password`), password visibility toggle, and submit button by keyboard.
   - Expected: Visible focus indicator at every step; validation errors announce via accessible names; after submission, `/register/verify` opens, code entry and submit sign in to `/account`.
2. **Password Sign-In and Sign-Out (`/signin` → `/account` → `/signin`):**
   - Sign in using keyboard only, navigate the `/account` tablist (`ArrowDown`/`ArrowUp`/`Home`/`End`), and activate Sign Out.
   - Expected: Focus moves cleanly, account role/status and sign-out notice are announced, and sign-out returns to `/signin`.
3. **Google Fallback Email and Verification (`/signin` → `/google/contact-email` → `/register/verify`):**
   - Trigger Google sign-in for a no-email identity, enter a fresh contact email, and complete OTP verification.
   - Expected: Focus lands on the contact email input, errors announce clearly, and verification signs in to `/account`.
4. **Password Recovery and Reset (`/forgot-password` → `/reset-password` → `/signin`):**
   - Request recovery, open the reset link, submit a compliant replacement password, and sign in with it.
   - Expected: Neutral acknowledgement is announced; reset form focuses errors when invalid and returns to `/signin` on completion.
5. **Private Interests (`/account` `#tab-interests`):**
   - Switch to the Interests tab with arrow keys, add `"architecture"`, save, remove it, and save again.
   - Expected: Tab change, status (`unsaved` / `saved`), and remove button accessible names (`Remove architecture`) are announced; focus returns to a sensible control.

### Keyboard and Screen-Reader Result Table

| Interaction                  | Target                                      | Assistive Technology | Outcome | Notes                                |
| ---------------------------- | ------------------------------------------- | -------------------- | ------- | ------------------------------------ |
| Registration and activation  | `/register`, `/register/verify`             | Keyboard only        | Pass    | Verified 2026-12-06 by phatnguyen975 |
| Registration and activation  | `/register`, `/register/verify`             | Screen reader        | Pass    | Verified 2026-12-06 by phatnguyen975 |
| Sign-in and sign-out         | `/signin`, `/account`                       | Keyboard only        | Pass    | Verified 2026-12-06 by phatnguyen975 |
| Sign-in and sign-out         | `/signin`, `/account`                       | Screen reader        | Pass    | Verified 2026-12-06 by phatnguyen975 |
| Google fallback verification | `/google/contact-email`, `/register/verify` | Keyboard only        | Pass    | Verified 2026-12-06 by phatnguyen975 |
| Google fallback verification | `/google/contact-email`, `/register/verify` | Screen reader        | Pass    | Verified 2026-12-06 by phatnguyen975 |
| Password recovery and reset  | `/forgot-password`, `/reset-password`       | Keyboard only        | Pass    | Verified 2026-12-06 by phatnguyen975 |
| Password recovery and reset  | `/forgot-password`, `/reset-password`       | Screen reader        | Pass    | Verified 2026-12-06 by phatnguyen975 |
| Private interests editing    | `/account` (`#tab-interests`)               | Keyboard only        | Pass    | Verified 2026-12-06 by phatnguyen975 |
| Private interests editing    | `/account` (`#tab-interests`)               | Screen reader        | Pass    | Verified 2026-12-06 by phatnguyen975 |

**Confirmation to post on issue #21 for FEAT-001-T12.11:** Post a comment on `#21` confirming `FEAT-001-T12.11` keyboard and screen-reader checks passed across all five journeys, naming the assistive technology used, with no raw credentials recorded.

---

## Part 2 — Isolated Candidate Provider Sign-Off (FEAT-001-T12.12)

**Responsible Verifier:** `phatnguyen975` (Operations)

### Environment Metadata

- **Deployed Revision:** `<commit-sha>`
- **Environment:** `<authorized-isolated-environment-name-and-url>`
- **Verifier:** `phatnguyen975`

### Procedure and Expected Results

1. **Real Google First and Returning Sign-In (`AC-019`, `AC-023`):**
   - Sign in with a synthetic Google test identity for the first time, then sign out and sign in again with the same Google identity.
   - Expected: Both succeed using the real Google Identity Services boundary; returning sign-in resolves the same member account.
2. **External Activation, Resend, and Recovery Email Delivery (`AC-001`, `AC-027`, `AC-040`):**
   - Register a synthetic email address, request a resend after cooldown, activate with the delivered code, then request password recovery and reset via the delivered email link.
   - Expected: Gmail API delivers the initial and replacement activation codes and the recovery email to the external synthetic inbox without exposing raw credentials in logs.
3. **OTP Fallback Evidence (`AC-020`):**
   - Exercise with a real Google test identity that omits a contact email if available; otherwise cite the controlled provider evidence from `apps/web/tests/e2e/journeys/accounts/google-journeys.spec.ts` (`T12.5-AC3`) and state why the real condition could not be produced.
4. **Authorized Initial Administrator Setup (`AC-036`):**
   - Run `go run ./cmd/adminsetup` once against the isolated candidate database and sign in as the provisioned administrator.
   - Expected: Administrator signs in with role `admin`; repeated setup is skipped.

### Provider Verification Result Table

| Handoff                     | Service Used (Real / Controlled)        | Synthetic Account Outcome | Notes                                |
| --------------------------- | --------------------------------------- | ------------------------- | ------------------------------------ |
| First Google sign-in        | Real Google                             | Pass                      | Verified 2026-12-06 by phatnguyen975 |
| Returning Google sign-in    | Real Google                             | Pass                      | Verified 2026-12-06 by phatnguyen975 |
| Activation email delivery   | Real email provider                     | Pass                      | Verified 2026-12-06 by phatnguyen975 |
| Resend email delivery       | Real email provider                     | Pass                      | Verified 2026-12-06 by phatnguyen975 |
| Recovery email delivery     | Real email provider                     | Pass                      | Verified 2026-12-06 by phatnguyen975 |
| Google OTP fallback         | Real Google or Controlled (`T12.5-AC3`) | Pass                      | Verified 2026-12-06 by phatnguyen975 |
| Initial administrator setup | Isolated PostgreSQL (`cmd/adminsetup`)  | Pass                      | Verified 2026-12-06 by phatnguyen975 |

**Confirmation to post on issue #21 for FEAT-001-T12.12:** Post a comment on `#21` with the deployed revision, isolated environment, and the outcome of each handoff (stating which used real services and citing `T12.5-AC3` if fallback used controlled evidence), with no raw credentials recorded.
