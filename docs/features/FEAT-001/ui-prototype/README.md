# FEAT-001 — Feature UI Design

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-01

## Scope and Foundations

The prototype covers member registration, sign-in, email verification, password recovery, Google sign-in and linking, private interests, and sign-out. It applies the [global UI design](../../../blueprint/ui-design/README.md), the [feature behavior](../spec.md), [API contract notes](../api-contract.md), and [data impact](../data-impact.md). The global demonstration illustrates shared rules. The screens here define the candidate feature-specific layout.

The product owner selected the member account page as the destination after successful sign-in. The shared header carries the wordmark, language, theme and account controls. Initial administrator provisioning is an operator workflow. Business invitations and account administration belong to FEAT-009 and FEAT-010.

## Screens and Navigation

| Screen                           | Purpose and Navigation                                                                                                                            | Layout                                                                                                                              |
| -------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| Sign In                          | Entry for established email/password and Google users. Links to registration and recovery. Successful sign-in opens Account.                      | Two-column desktop composition pairs a short product introduction with a form card. Mobile stacks the introduction above the form.  |
| Registration                     | Collect name, email and password. Link to Sign In. Valid submission opens Email Verification.                                                     | One form with password guidance and Google alternative.                                                                             |
| Email Verification               | Show the recipient, code and resend controls. Reload of an email registration asks for the password again. Successful verification opens Account. | Preserve the pending email and recovery actions near the code field.                                                                |
| Password Recovery                | Request an email link. The acknowledgement gives the same message for eligible and ineligible addresses.                                          | Recovery form leads to a separate inbox acknowledgement. A link opens the new-password form, then success or expired-link recovery. |
| Google Contact Email and Linking | Collect a contact address when needed. For an existing account, explain the required sign-in before linking.                                      | Use the same card and primary action as the other authentication flows.                                                             |
| Account                          | Show the member's display name, email and private interest list. Sign-out returns to Sign In.                                                     | Desktop places vertical tabs beside the selected section. Mobile places tabs above the selected section.                            |

The account page is the shared first-feature destination. Members use a vertical tab list to switch between account details and interests. The list sits above the content at narrow widths and leaves room for additional account sections when those features are specified. The account menu trigger pairs the member's name with an account icon and an expandable chevron. It displays the assigned role for administrator and business sign-in and presents private interest editing only to members. Discovery, group planning and business or admin workspaces remain owned by their respective features. Their destinations can be added to the shared navigation when their behavior and screens are specified.

## Flows and States

| Flow                         | States and Outcomes                                                                                                                                                                                   | Behavior and Contract                                                                                                                                                                                                                                                      |
| ---------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Email Registration           | Required fields, password guidance, loading, field errors, service error, pending verification, resend cooldown, invalid or expired code and verified success. The latest code is the valid code.     | AC-001–AC-002, AC-007–AC-018, AC-040–AC-042. [Registration](../../../contracts/paths/accounts/registrations.yaml), [verification](../../../contracts/paths/accounts/registration-verification.yaml), [resend](../../../contracts/paths/accounts/registration-resend.yaml). |
| Password Sign-In and Session | Loading, generic rejection, authenticated Account and signed-out confirmation. Expired sessions return to Sign In.                                                                                    | AC-003–AC-006. [Session](../../../contracts/paths/accounts/session.yaml), [renewal](../../../contracts/paths/accounts/session-renewal.yaml).                                                                                                                               |
| Google Sign-In               | Simulated immediate sign-in, contact-email fallback, existing-account link, unavailable provider and renewed provider proof after reload. The existing-account route requires sign-in before linking. | AC-019–AC-026. [Google Exchange](../../../contracts/paths/accounts/google-session.yaml), [Contact Email](../../../contracts/paths/accounts/google-contact-email.yaml), [Link](../../../contracts/paths/accounts/my-google-identity.yaml).                                  |
| Password Recovery            | Uniform acknowledgement, delivery retry, new-password validation, success and expired or consumed link recovery.                                                                                      | AC-027–AC-032. [Request](../../../contracts/paths/accounts/password-recovery.yaml), [Completion](../../../contracts/paths/accounts/password-recovery-completion.yaml).                                                                                                     |
| Interests                    | Empty, edited, invalid, saved and discarded states. Preserve a user's work during a rejected update.                                                                                                  | AC-033–AC-035. [Interests](../../../contracts/paths/accounts/my-interests.yaml).                                                                                                                                                                                           |

## Feature Interaction Criteria

- **UI-AC-001:** Authentication forms have visible labels, required indicators, suitable autocomplete and input types. Field errors appear beneath each invalid field and focus moves to the first. General failures appear in a separate error block. This feature-specific presentation follows the owner's instruction for field validation.
- **UI-AC-002:** Password visibility is controlled by a labeled button. Password guidance is visible before entry. Fields and selections survive language and theme changes on the current screen.
- **UI-AC-003:** The verification screen displays the destination and expiry guidance, disables resend during the cooldown and announces accepted resend feedback. A code or registration failure offers a route to request a new code or restart registration.
- **UI-AC-004:** The member can add an interest, remove an individual tag, save a complete replacement or discard edits with pointer or keyboard. Empty and saved states have visible text.
- **UI-AC-005:** System, Light and Dark and Vietnamese and English preferences follow the [global rules](../../../blueprint/ui-design/README.md#theme-and-localization). Controls remain reachable at the supported widths and in a short viewport. Route changes place focus on the screen heading.
- **UI-AC-006:** Loading and failure feedback names the affected action and offers recovery. No production screen presents simulated outcomes as real provider results.
- **UI-AC-007:** Account tabs preserve unsaved interest edits when switching sections. The selected tab is identified programmatically. Arrow Up and Arrow Down move between tabs, and Home and End select the first and last tab.

The approved prototype demonstration is recorded at commit `158812502a25202c13f1b0534616df3e0b8e6a33`.

## Demonstration and Replay

From the repository root, run:

```sh
python -m http.server 4181 --bind 127.0.0.1 --directory docs
```

Open `http://127.0.0.1:4181/features/FEAT-001/ui-prototype/`. The **Prototype** control is for review and selects deterministic outcomes. Select **Reset prototype** for a clean scenario. The synthetic email, code, timer and initial state are in [data/scenarios.js](data/scenarios.js). Translations are in [data/messages.js](data/messages.js). API examples remain in the linked OpenAPI fragments.

| Scenario                   | Replay                                                                                                                                                                | Expected Result                                                                                                                         |
| -------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| Registration and OTP       | Choose Create Account, enter a name, email and a compliant password, then submit. Enter `000000` followed by `123456`.                                                | A pending screen displays the address and resend cooldown. The wrong code shows correction feedback. The valid demo code opens Account. |
| Reload During Registration | Start email registration, reload on the verification screen and enter the password and demo code again.                                                               | The reference persists in session storage. The password is requested again. The displayed email after reload is a synthetic fixture.    |
| Google Fallback            | Select **Google needs email**, then Continue with Google. Submit an email, reload verification and select **Verify with Google again** before entering the demo code. | Contact email and renewed Google proof are requested before activation.                                                                 |
| Google Link                | Select **Google email already used**, choose Google, then sign in from the link screen.                                                                               | Account opens with linking confirmation.                                                                                                |
| Recovery                   | Request recovery, then choose **Open password reset link** in the prototype panel. Submit a compliant password. Repeat with **Expired code / link** selected.         | The acknowledgement is uniform. The reset produces success or a recovery action for an expired link.                                    |
| Interests and Sign-Out     | Sign in, choose Interests, add or remove tags, save or discard changes, then use the account menu to sign out.                                                        | Changes are reflected in context and the sign-in screen confirms sign-out.                                                              |
| Failure                    | Select **Service error** and submit an authentication form. Select **Expired code / link** before OTP verification.                                                   | Work remains available and a visible error explains a next action.                                                                      |

For privileged sign-in, select **Administrator sign-in** or **Business account sign-in**, then sign in by email and password. The account surface shows the selected role without member interests.

The prototype uses synthetic session state and simulated Google and email outcomes. Its reset-link entry is a review control. It does not send messages or connect to the backend. The review fixture displays a synthetic address after a pending registration reload. Refresh rotation, durable account and interest persistence, role-specific privileged workspaces, exact server-side rate limits after reload, and real provider behavior require implementation-stage verification.

## Browser Verification

On 2026-12-01, the local prototype was exercised in headless Microsoft Edge (Chromium) with synthetic data. Registration, validation, OTP success and failure, resend cooldown and expiry, reload, Google contact fallback and linking, recovery, interest editing, failure and sign-out were replayed. Programmatic keyboard checks covered the skip link, first-invalid-field focus, tab selection, and preference-menu Escape and focus return. Viewports at 320, 390, 599, 600, 768, 849, 850, 1024 and 1440 CSS pixels were checked for horizontal overflow. A 200% CSS zoom check was performed at 320 CSS pixels. Reduced motion and short 480–600 pixel viewports were exercised. Vietnamese and English, Light and Dark, and System with a dark OS preference were checked. Axe found no violations on the tested sign-in, registration error, verification, profile, recovery, Google and link states. Manual assistive-technology and touch-device checks remain outstanding. Automated checks cover a subset of accessibility requirements.
