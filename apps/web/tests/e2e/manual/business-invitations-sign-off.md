# Business Account Invitations — Manual Accessibility and Release-Candidate Sign-Off

This record supports **FEAT-009-T06.5** under [issue #343](https://github.com/phatnguyen975/tripmind/issues/343) and [FEAT-009 NFR-003](../../../../docs/features/FEAT-009/spec.md#nfr-003-real-boundary-acceptance-and-exposure-isolation).

> **Confidentiality Rule:** Never record raw invitation tokens, raw passwords, access tokens, refresh cookies, or provider secrets in this file, in issue comments, or in retained artifacts. Use synthetic accounts only and keep unfinished behavior confined to isolated environments until separate release authorization is granted.

## Part 1 — Keyboard and Screen-Reader Verification Procedure

**Responsible Verifier:** Engineering (`phatnguyen975`)

Complete each flow using **keyboard only** (`Tab`, `Shift+Tab`, `Enter`, `Space`, `Escape`, `ArrowUp`/`ArrowDown`) and with a **screen reader** (NVDA or VoiceOver):

1. **Administrator Workspace (`/admin/business-invitations`):**
   - Navigate to `Business invitations` from the header, tab through filter controls (`Select` status/delivery filters, search input), open `Invite business` modal, submit an invitation, and open the `Revoke` confirmation dialog.
   - Expected: Visible focus indicator at every control, modal/dialog focus trapping and `Escape` dismissal, and clear accessible names for status badges and row actions.
2. **Recipient Activation (`/business-invitations/activate` → `/account`):**
   - Open the activation link, verify URL token stripping, navigate the password input, password visibility toggle, live password checklist, optional avatar file input/removal, and submit button.
   - Expected: Validation errors and password requirements announce clearly; submission signs in and lands on `/account` with `business` role.

## Part 2 — Release-Candidate Provider Verification Obligations

**Responsible Verifier:** Operations (`phatnguyen975`)

Before public exposure of FEAT-009, verify the following in an **authorized isolated release-candidate environment** using synthetic accounts:

1. **External Email Delivery via Gmail API:**
   - Provision a synthetic business account and verify that an external synthetic inbox receives the invitation from the configured Gmail address with the `/business-invitations/activate?token=...` link.
   - Confirm delivery-failure recovery via reissuance and explicit revocation.
   - After activating the business account, request a password reset for the same address. Use the link received in Gmail to set a new password. Verify that the previous session and password are rejected and that signing in with the replacement password retains the `business` role.
2. **Controlled R2 Media Storage:**
   - Complete recipient activation with an optional avatar (`<= 2 MiB`, `image/png`/`image/jpeg`/`image/webp`) and verify the avatar object is stored in the controlled R2 bucket and served from the configured `R2_PUBLIC_BASE_URL`.
3. **Confidentiality and Cache Isolation (`NFR-002`):**
   - Confirm `Cache-Control: no-store` on all Business Invitations responses.
   - Confirm raw invitation tokens, passwords, and provider secrets never appear in HTTP responses, PostgreSQL rows, or structured logs/traces.
4. **Exposure Boundary:**
   - Confirm `/admin/business-invitations`, the header link, `/business-invitations/activate`, and all six Business Invitations API operations remain confined to isolated/authorized environments until separate release authorization.
