# Spec: Moderated Promotional Posts

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-13

## 1. Context

FEAT-016 enables activated business accounts to create, edit, and withdraw their own promotional posts, and enables administrators to review, approve, reject, and remove promotional posts while retaining moderation history. The [FEAT-016 Feature Record](feature.agenix.json) pins PRD `FR-18`, `FR-20`, `CON-03`, user journey `UJ-07`, and the feature's `NFR-04` allocation. The [Community Publishing Domain](../../blueprint/domain-model.md#9-community-publishing) owns post ownership, moderation, and visibility, and [Database Design](../../blueprint/database-design.md#posts-and-moderation) owns the stored post, revision, and moderation history model.

This feature builds on completed [FEAT-001](../FEAT-001/spec.md) (sessions, roles, and account eligibility), [FEAT-009](../FEAT-009/spec.md) (provisioned and activated `business` accounts and controlled media storage conventions), [FEAT-010](../FEAT-010/spec.md) (account suspension and reactivation), and [FEAT-012](../FEAT-012/spec.md) (the shared public feed, single-post view, rich-text schema, likes, and comments). FEAT-012 defines likes, comments, and public feed reads for any visible post; FEAT-016 defines the promotional post lifecycle, image attachments, moderation workflow, and when a promotion becomes visible.

Terms used in this specification:

- A **promotion** (or **promotional post**) is a post of kind `promotion`, owned by a `business` account, consisting of rich text and optional attached images.
- A promotion is **visible** while its state is `published` and its owning `business` account is `active`.
- A **revision** is an immutable numbered snapshot of a promotion's rich-text content and attached image set (`1`, `2`, ...).
- A **moderation decision** is an administrator's recorded action (`approve`, `reject`, or `remove`) bound to a specific revision of a promotion.

The following behavioral decisions were confirmed by the stakeholder on 2026-12-13:

- Promotional posts use the same supported rich-text schema and 1–5,000 character text length as moments in FEAT-012 (`BR-006`), plus an optional gallery of 0 to 4 attached images (JPEG, PNG, or WebP, at most 2 MiB each) uploaded to controlled media storage outside the database transaction.
- When editing a promotion, the business owner may keep selected images from the current revision, remove any of them, or upload new images up to 4 total; each revision stores its own immutable image set so moderation history reflects the exact reviewed version.
- Business accounts may edit promotions in `pending_review`, `published`, or `rejected` (each edit creates a new revision and sets state to `pending_review`, hiding a `published` promotion immediately) and may withdraw promotions in `pending_review`, `published`, or `rejected`. Both `withdrawn` and `removed` are terminal states.
- `reject` and `remove` require a nonblank reason (1–500 characters); `approve` accepts an optional reason (up to 500 characters). Business owners can view the moderation history and reasons for their own promotions without exposing the reviewing administrator's identity or email.
- Reapproving an edited promotion sets `visible_since` to the new approval time; likes and comments accrued before the edit are preserved while hidden and reappear upon reapproval.
- Moderation decisions do not send notification emails; business owners track status and reasons in the application. Administrators cannot approve a promotion while its owning business account is `suspended`, but may still inspect, reject, or remove it.

`MUST`, `MUST NOT`, `SHOULD`, and `MAY` follow the PRD glossary (adapted from RFC 2119 and RFC 8174). `BR`, `FR`, `NFR`, and `AC` identifiers below are local to FEAT-016; PRD and other feature identifiers are qualified explicitly.

## 2. Scope

### In Scope

- Business-account creation of promotional posts (rich text plus 0–4 optional images) entering `pending_review`, with retry-safe creation.
- Business-account paginated listing (with state filtering) and detail inspection of their own promotions and moderation history.
- Business-account revision-checked editing (with image retention, removal, or addition) and withdrawal of their own promotions.
- Administrator paginated moderation queue (defaulting to `pending_review`, oldest first) and state-filtered listing across all promotions.
- Administrator inspection of any promotion, its revisions (text and images), and its full moderation history.
- Administrator revision-checked `approve`, `reject`, and `remove` decisions with retained moderation history.
- Display of approved promotions in the shared public feed and single-post view with `promotion` labeling, image gallery, likes, and comments under FEAT-012.
- Strict exclusion of promotional posts from Itinerary Planning inputs and recommendations (PRD `CON-03`).
- Bilingual user interface in Vietnamese (default) and English.

### Out of Scope

- Image uploads on member moments or comments (governed by [FEAT-012](../FEAT-012/spec.md)).
- Paid advertising, boosting, ad targeting, billing, or personalized feeds (excluded by PRD Section 3).
- Email or push notifications for moderation outcomes (stakeholder decision on 2026-12-13).
- Administrator editing of a business account's promotional text or images, or restoring `withdrawn` or `removed` promotions.
- Video, audio, or document attachments, or promotional post search.
- Administrator removal of member moments or comments (excluded by FEAT-012).

## 3. Actors and Flow

### Actors

- **Business Account:** An active account with role `business` activated through FEAT-009 and authenticated through FEAT-001. Creates, lists, inspects, edits, and withdraws its own promotions, and views their moderation history without reviewer identity.
- **Administrator:** An active account with role `admin` authenticated through FEAT-001. Lists the moderation queue and all promotions, inspects revisions and full moderation history, and approves, rejects, or removes promotions.
- **Public Reader and Interacting Account:** Any signed-out traveler or active account (`member`, `business`, or `admin`) viewing visible promotions in the shared feed and liking or commenting under FEAT-012 rules.
- **Ineligible Caller:** A signed-out visitor, `member`, non-owning `business` account, or pending or suspended account attempting restricted business or administrator operations. Denied authority.
- **Media Storage:** Controlled object storage hosting validated promotional post images outside database transactions.

### Preconditions

- The submitting business account is `active` (activated via FEAT-009) and holds a valid FEAT-001 session.
- The moderating administrator is `active` and holds a valid FEAT-001 session.
- Controlled media storage is configured when a promotion attaches images.

### Main Flow

1. Saigon Bites, an active business account, writes a promotional post in the rich-text editor, attaches two photos, and submits it.
2. TripMind validates the text and images, uploads the images to controlled media storage outside the database transaction, creates revision 1 in `pending_review`, and keeps the promotion hidden from the public feed.
3. An, an active administrator, opens the moderation queue, sees Saigon Bites's pending promotion, and inspects its text and images.
4. An approves revision 1. TripMind marks the promotion `published`, sets `visible_since` to the approval time, and records the `approve` event in moderation history.
5. The promotion appears in the shared public feed with a `promotion` label and its image gallery; travelers read it, and active accounts like and comment on it under FEAT-012.
6. Saigon Bites edits the promotion's text and replaces one photo, naming revision 1. TripMind creates revision 2, returns the promotion to `pending_review`, and hides it and its interactions from public reads.
7. An reviews revision 2 and approves it. TripMind publishes revision 2 with the new approval time as `visible_since`, and the promotion reappears in the public feed with its preserved likes and comments.
8. Later, if needed, An removes revision 2 with a reason (moving it to `removed` while preserving the post and history), or Saigon Bites withdraws it (moving it to `withdrawn`).

Section 9 covers rejection and resubmission, stale revisions, concurrent moderation and edits, invalid text or images, upload failures, suspended business accounts, retry safety, access denial, and planning exclusion.

## 4. Business Rules

- **BR-001 (Business Ownership and Submission Authority):** Only an account that FEAT-001 treats as an active `business` account MAY create a promotion. Only the owning active `business` account MAY list, inspect, edit, or withdraw its own promotions through business endpoints. Members, administrators, other business accounts, and pending or suspended accounts MUST be denied without reading or modifying data. Caller-supplied author or role identifiers MUST NOT grant authority.
  _(Source: PRD `FR-18`, `FR-20`; FEAT-001 `BR-006`; Domain Model Section 9.)_
- **BR-002 (Administrator Moderation Authority):** Only an account that FEAT-001 treats as an active `admin` account MAY list the moderation queue or all promotions, inspect any promotion's revisions and full moderation history, or approve, reject, or remove a promotion. Signed-out callers, `member` accounts, `business` accounts, and pending or suspended accounts (including a suspended administrator) MUST be denied without reading or modifying data.
  _(Source: PRD `FR-18`, `FR-20`; FEAT-001 `BR-006`; Domain Model Section 9.)_
- **BR-003 (Approved-Version Visibility and Shared Feed Integration):** A promotion MUST be publicly visible only while its state is `published` and its owning `business` account is `active`. While visible, it MUST appear in the shared FEAT-012 public feed and single-post reads with kind `promotion` and accept likes and comments under FEAT-012 `BR-002`–`BR-005`. A promotion in `pending_review`, `rejected`, `withdrawn`, or `removed`, or owned by a suspended business account, MUST NOT appear in public reads and MUST be treated as not found by public reads and all like or comment requests.
  _(Source: PRD `FR-18`; Domain Model Section 9; Database Design `posts` Public Visibility; FEAT-012 `BR-004`, `BR-005`.)_
- **BR-004 (Promotional Content and Optional Image Attachments):** Every promotion revision MUST contain rich text conforming to FEAT-012 `BR-006` (supported Tiptap schema, 1 to 5,000 Unicode code points after trimming, `http` or `https` links only) and MAY attach 0 to 4 images as a separate gallery. Each uploaded image MUST be a validated JPEG, PNG, or WebP file of at most 2 MiB uploaded to controlled media storage outside the database transaction. Invalid text, unsupported markup, more than 4 images, unsupported file format or size, or media upload failure MUST be rejected and leave stored posts unchanged.
  _(Source: FEAT-012 `BR-006`; FEAT-009 `BR-005`; Security Convention; stakeholder decisions on 2026-12-13.)_
- **BR-005 (Immutable Revisions, Reapproval, and Visibility Lifecycle):** A newly created promotion MUST start at revision 1 in `pending_review` with no `visible_since`. Editing a promotion in `pending_review`, `published`, or `rejected` MUST name the current revision, persist a new immutable revision containing the submitted text and final image set (0 to 4 images retained from the current revision or newly uploaded), set state to `pending_review`, and clear `visible_since`. Approving a `pending_review` revision MUST set state to `published` and set `visible_since` to the approval timestamp. Likes and comments on a previously approved promotion MUST be retained while it is `pending_review` and MUST reappear if the promotion is reapproved.
  _(Source: PRD `FR-18`; Database Design `posts` and `post_revisions`; stakeholder decisions on 2026-12-13.)_
- **BR-006 (Exact-Revision Moderation and Retained History):** Every `approve`, `reject`, or `remove` decision MUST name the promotion's current revision; a request naming any other revision MUST be rejected as a conflict without changing state. `reject` and `remove` MUST include a nonblank trimmed reason of 1 to 500 Unicode code points; `approve` MAY include an optional trimmed reason of 1 to 500 Unicode code points (or omit it). Each accepted decision MUST commit atomically with the state change and append an immutable moderation history record capturing the reviewed revision, decision, timestamp, reason when present, and reviewing administrator. Withdrawal and removal MUST preserve the post, all revisions, likes, comments, and moderation history.
  _(Source: PRD `FR-18`; Domain Model Section 9; Database Design `post_moderation_events`; stakeholder decisions on 2026-12-13.)_
- **BR-007 (Moderation History Access and Reviewer Privacy):** Administrators MAY inspect the full moderation history and all revisions of any promotion, including the reviewing administrator's identity. The owning active `business` account MAY inspect the moderation history of its own promotions (reviewed revision, decision, timestamp, and reason), and responses to business accounts MUST omit the reviewing administrator's personal name, account identifier, and email. Public callers and other accounts MUST NOT access moderation history or non-public revisions.
  _(Source: PRD `FR-20`, `NFR-08`; stakeholder decision on 2026-12-13.)_
- **BR-008 (Suspended Business Account Restrictions):** While a `business` account is `suspended` under FEAT-010, its `published` promotions and their interactions are hidden from public reads under FEAT-012 `BR-005`, and the business account cannot access business promotion endpoints. Administrators MAY still list, inspect, `reject`, or `remove` promotions belonging to a suspended business account, but MUST NOT `approve` a promotion while its owning business account is not `active`.
  _(Source: PRD `FR-22`; FEAT-010; FEAT-012 `BR-005`; stakeholder decision on 2026-12-13.)_
- **BR-009 (Retry-Safe Creation):** Creating a promotion MUST carry a client-generated request key. A retry from the same business account with the same request key and matching content and image payload MUST return the original promotion without creating a duplicate, including under concurrent requests. Reusing a request key with different content or images MUST be rejected and create nothing.
  _(Source: HTTP Interface Conventions; Database Design `posts` creation key; FEAT-012 `BR-010`.)_
- **BR-010 (Exclusion from Itinerary Planning):** Promotional posts, their revisions, attached images, and moderation history MUST NOT be supplied to Itinerary Planning, candidate proposals, tool results, or AI model context, and MUST NOT influence recommendations.
  _(Source: PRD `CON-03`; Domain Model Section 7; Security Convention.)_

## 5. Functional Requirements

- **FR-001 (Create Promotional Post):** The backend MUST allow an active `business` account to submit a promotional post with rich text, 0 to 4 optional images, and a request key under `BR-001`, `BR-004`, `BR-005`, and `BR-009`. The backend MUST upload validated images outside the database transaction, persist revision 1 in `pending_review` without public visibility, and return the promotion identifier, revision 1, state `pending_review`, content, attached images, and creation time.
  _(Source: PRD `FR-18`; `BR-001`, `BR-004`, `BR-005`, `BR-009`.)_
- **FR-002 (List Business Owner's Promotions):** The backend MUST allow an active `business` account to retrieve a paginated list of its own promotions across all states, ordered newest creation time first then by post identifier, with optional filtering by state. Each item MUST include the post identifier, current revision, state, content, attached images, creation time, last submission time, `visible_since` when published, and latest moderation decision and reason when present (without reviewer identity). An empty result MUST return an empty list, not an error.
  _(Source: PRD `FR-18`, `FR-20`; `BR-001`, `BR-007`; Database Design Initial Access Paths.)_
- **FR-003 (Inspect Business Owner's Promotion and History):** The backend MUST allow an active `business` account to inspect one of its own promotions in any state, returning its current revision content and images, state, timestamps, and its moderation history ordered newest decision first under `BR-007` (omitting reviewer identity and email). Requests targeting another account's promotion or a nonexistent post MUST be denied without disclosing its contents.
  _(Source: PRD `FR-18`, `FR-20`; `BR-001`, `BR-007`.)_
- **FR-004 (Edit Promotional Post):** The backend MUST allow an active `business` account to edit its own promotion in `pending_review`, `published`, or `rejected` under `BR-001`, `BR-004`, and `BR-005`. The request MUST specify the expected current revision, valid rich text, and the desired image set (retaining chosen images from the current revision and/or uploading new images, 0 to 4 total). The backend MUST atomically record the next immutable revision, set state to `pending_review`, clear `visible_since`, and return the updated promotion. Editing a `withdrawn` or `removed` promotion or naming a stale revision MUST be rejected without changing state.
  _(Source: PRD `FR-18`; `BR-001`, `BR-004`, `BR-005`; Promotion Lifecycle table.)_
- **FR-005 (Withdraw Promotional Post):** The backend MUST allow an active `business` account to withdraw its own promotion in `pending_review`, `published`, or `rejected` under `BR-001` and `BR-006`. Withdrawal MUST set state to `withdrawn`, clear `visible_since`, hide the promotion and its interactions from public reads, and retain the post, revisions, interactions, and moderation history. Repeating withdrawal on an already `withdrawn` promotion by its owner MUST succeed without further change. Withdrawing a `removed` promotion MUST be rejected as a conflict.
  _(Source: PRD `FR-18`; `BR-001`, `BR-006`; Promotion Lifecycle table.)_
- **FR-006 (List Moderation Queue and Promotions for Administrators):** The backend MUST allow an active `admin` account to retrieve a paginated list of promotions across all business accounts, defaulting to `pending_review` ordered oldest creation time first then by post identifier (the moderation queue), and supporting state filtering (`pending_review`, `published`, `rejected`, `withdrawn`, `removed`, or all). Each item MUST include the post identifier, owning business display name and account status, current revision, state, creation and last submission times, content, attached images, and latest moderation decision when present. An empty queue MUST return an empty list.
  _(Source: PRD `FR-18`, `FR-20`; `BR-002`; Database Design Initial Access Paths.)_
- **FR-007 (Inspect Promotion and Full Moderation History for Administrators):** The backend MUST allow an active `admin` account to inspect any promotion in any state, returning its current state, owning business display name and account status, all revisions (with each revision's content, attached images, and submission time), and its full moderation history ordered newest decision first under `BR-007`.
  _(Source: PRD `FR-18`, `FR-20`; `BR-002`, `BR-007`.)_
- **FR-008 (Approve Promotional Post):** The backend MUST allow an active `admin` account to approve a `pending_review` promotion naming its current revision (with an optional trimmed reason of 1 to 500 characters) when the owning business account is `active`, under `BR-002`, `BR-005`, `BR-006`, and `BR-008`. Approval MUST atomically set state to `published`, set `visible_since` to the approval time, record an `approve` moderation event, and return the updated promotion and decision. Requests naming a stale revision, a non-pending promotion, or a promotion owned by a suspended business account MUST be rejected without changing state.
  _(Source: PRD `FR-18`; `BR-002`, `BR-005`, `BR-006`, `BR-008`; Promotion Lifecycle table.)_
- **FR-009 (Reject Promotional Post):** The backend MUST allow an active `admin` account to reject a `pending_review` promotion naming its current revision with a required nonblank trimmed reason of 1 to 500 characters under `BR-002` and `BR-006`. Rejection MUST atomically set state to `rejected`, keep the promotion hidden from public reads, record a `reject` moderation event, and return the updated promotion and decision. Requests with a missing or invalid reason, a stale revision, or a non-pending promotion MUST be rejected without changing state.
  _(Source: PRD `FR-18`; `BR-002`, `BR-006`; Promotion Lifecycle table.)_
- **FR-010 (Remove Approved Promotional Post):** The backend MUST allow an active `admin` account to remove a `published` promotion naming its current revision with a required nonblank trimmed reason of 1 to 500 characters under `BR-002` and `BR-006`. Removal MUST atomically set state to `removed`, clear `visible_since`, hide the promotion and its interactions from public reads, record a `remove` moderation event while retaining the post, revisions, interactions, and history, and return the updated promotion and decision. Requests with a missing or invalid reason, a stale revision, or a non-published promotion MUST be rejected without changing state.
  _(Source: PRD `FR-18`; `BR-002`, `BR-006`; Promotion Lifecycle table.)_
- **FR-011 (Display Approved Promotions in Shared Public Feed and Interactions):** Approved promotions of active business accounts MUST appear in the shared FEAT-012 public feed ordered by `visible_since` descending (then post identifier) and in single-post reads with kind `promotion`, rich-text content, attached image gallery, business display name and avatar, `visible_since`, like count, comment count, and viewer state when signed in. Active accounts MUST be able to like, unlike, and comment on visible promotions under FEAT-012 rules.
  _(Source: PRD `FR-18`; `BR-003`, `BR-005`; FEAT-012 `FR-002`, `FR-003`, `FR-007`–`FR-010`.)_
- **FR-012 (Reject Invalid Input and Media Failures):** The backend MUST reject invalid rich text, unsupported or oversized images, more than 4 images, unrecognized retained image references, media storage upload failures, missing or overlong required reasons, missing request keys, reused request keys with differing payloads, and invalid filter or pagination parameters with an RFC 9457 problem identifying the failing field or rule, leaving stored posts and moderation history unchanged. The web application MUST preserve the user's entered text and form state after a rejection so they can correct and retry.
  _(Source: PRD `FR-15`, `FR-20`; `BR-004`, `BR-006`, `BR-009`; HTTP Interface Conventions.)_
- **FR-013 (Enforce Access Control and Cache Isolation):** The backend MUST enforce `BR-001`, `BR-002`, `BR-003`, `BR-007`, and `BR-008` on every direct request. Unauthenticated requests to protected endpoints MUST return an unauthenticated problem; pending or suspended accounts MUST be denied under FEAT-001 `BR-006`; active accounts acting outside their role or ownership MUST return a forbidden problem; public reads or interactions targeting a non-visible or unknown promotion MUST return a not-found problem. Rejections MUST use RFC 9457 and leave stored data unchanged.
  _(Source: PRD `FR-15`, `FR-20`; `BR-001`–`BR-003`, `BR-007`, `BR-008`.)_
- **FR-014 (Localize Promotional and Moderation Interfaces):** The web application MUST present business promotion management, the rich-text and image composer, the administrator moderation queue and review views, status labels, decision dialogs, and validation feedback in Vietnamese (default) and English. User-authored promotional content and moderation reasons MUST be displayed as written, and timestamps MUST be displayed in Ho Chi Minh City time.
  _(Source: Global UI Design under Theme and Localization.)_

## 6. State Transitions

### Promotion Lifecycle

A promotional post moves through states `Pending Review` (`pending_review`), `Published` (`published`), `Rejected` (`rejected`), `Withdrawn` (`withdrawn`), and `Removed` (`removed`). Access checks under `FR-013` run before these guards and leave all state unchanged on denial.

| From State                             | Event            | Guard                                                                                  | Outcome                  | Observable Effect                                                                                                            |
| -------------------------------------- | ---------------- | -------------------------------------------------------------------------------------- | ------------------------ | ---------------------------------------------------------------------------------------------------------------------------- |
| None                                   | Create           | Active `business`, valid content and 0–4 valid images, new request key                 | Accepted: Pending Review | Creates revision 1 in `pending_review`; hidden from public feed (`FR-001`).                                                  |
| None                                   | Create           | Same business, request key, content, and image payload as an existing promotion        | Accepted: Unchanged      | Returns the original promotion; no duplicate created (`BR-009`).                                                             |
| None                                   | Create           | Invalid content/images, upload failure, or request key reused with different payload   | Rejected: None           | Returns RFC 9457 problem; nothing created (`FR-012`).                                                                        |
| Pending Review                         | Approve          | Active `admin`, current revision matches, valid optional reason, owner is `active`     | Accepted: Published      | Sets `published` and `visible_since = now`; records `approve` event; visible in feed with preserved interactions (`FR-008`). |
| Pending Review                         | Approve          | Owner business account is `suspended`                                                  | Rejected: Pending Review | Returns conflict problem; state unchanged and no moderation event recorded (`BR-008`).                                       |
| Pending Review                         | Reject           | Active `admin`, current revision matches, valid reason (1–500 chars)                   | Accepted: Rejected       | Sets `rejected`; stays hidden from public feed; records `reject` event (`FR-009`).                                           |
| Pending Review                         | Approve / Reject | Revision does not match current revision                                               | Rejected: Pending Review | Returns conflict problem; state unchanged and no moderation event recorded (`BR-006`).                                       |
| Pending Review, Published, or Rejected | Edit             | Owning active `business`, current revision matches, valid content and 0–4 valid images | Accepted: Pending Review | Creates next revision, sets `pending_review`, clears `visible_since`; hides published post until reapproved (`FR-004`).      |
| Pending Review, Published, or Rejected | Edit             | Revision does not match current revision                                               | Rejected: Unchanged      | Returns conflict problem; current revision and visibility unchanged (`BR-005`).                                              |
| Pending Review, Published, or Rejected | Withdraw         | Owning active `business`                                                               | Accepted: Withdrawn      | Sets `withdrawn`, clears `visible_since`; hides post and interactions while retaining data and history (`FR-005`).           |
| Published                              | Remove           | Active `admin`, current revision matches, valid reason (1–500 chars)                   | Accepted: Removed        | Sets `removed`, clears `visible_since`; hides post and interactions; records `remove` event (`FR-010`).                      |
| Published                              | Remove           | Revision does not match current revision                                               | Rejected: Published      | Returns conflict problem; post stays published and no moderation event recorded (`BR-006`).                                  |
| Withdrawn                              | Withdraw         | Owning active `business`                                                               | Accepted: Withdrawn      | Succeeds idempotently with no further change (`FR-005`).                                                                     |
| Withdrawn or Removed                   | Edit             | Terminal state                                                                         | Rejected: Unchanged      | Returns conflict problem; state and revisions unchanged (`FR-004`).                                                          |
| Removed                                | Withdraw         | Terminal state                                                                         | Rejected: Removed        | Returns conflict problem; state and moderation history unchanged (`FR-005`).                                                 |
| Non-Pending State                      | Approve / Reject | Promotion is not `pending_review`                                                      | Rejected: Unchanged      | Returns conflict problem; state unchanged and no moderation event recorded (`FR-008`, `FR-009`).                             |
| Non-Published State                    | Remove           | Promotion is not `published`                                                           | Rejected: Unchanged      | Returns conflict problem; state unchanged and no moderation event recorded (`FR-010`).                                       |

Unlisted state/event combinations MUST be rejected without changing state. Guard evaluation order for revision-checked writes (`Edit`, `Approve`, `Reject`, `Remove`) is: authorization, target existence, valid input shape (content/images/reason), permitted state, owner eligibility (for `Approve`), and current revision match; the first failed guard determines the rejection.

Competing writes on the same promotion serialize on the promotion row lock:

- If a business `Edit` and an admin `Approve` or `Reject` race on revision _N_, exactly one commits first and the other is rejected as a conflict (an `Approve` after `Edit` sees revision _N_+1; an `Edit` after `Approve` moves revision _N_+1 back to `pending_review` only if it named the current revision, whereas a stale revision fails).
- If two administrators concurrently moderate the same revision, exactly one succeeds and the other is rejected as a conflict.
- A like or comment acquires a shared lock on the promotion row under FEAT-012 rules: one evaluated before a concurrent `Edit`, `Withdraw`, or `Remove` commits is retained and hidden with the promotion; one evaluated after is rejected as not found.

## 7. Non-Functional Requirements

### NFR-001: Automated Moderation, Concurrency, and Planning-Exclusion Verification

Automated unit, HTTP contract, and isolated PostgreSQL 18 integration suites MUST run without external network calls and cover the FEAT-016 `NFR-04` quality allocation:

- promotional creation (with and without 1–4 images), retry-safe creation (matching, concurrent, and conflicting keys), and image validation boundaries (count, MIME/magic-bytes format, 2 MiB size limit, upload failure);
- revision-checked editing from `pending_review`, `published`, and `rejected` (including image retention, removal, and addition), immediate hiding on editing an approved promotion, and stale-revision conflicts;
- administrator approval (exact revision, optional reason, `visible_since` update, preserved interactions reappearing on reapproval), rejection (required reason), and removal (required reason, preserved post/revisions/interactions/history);
- business withdrawal (idempotent repeat, terminal state enforcement, rejection of withdrawing a removed post);
- concurrent races between business edit and admin moderation, concurrent admin decisions, and concurrent likes/comments against withdrawal, edit, or removal;
- suspended business account hiding on public reads, denial of suspended business writes, blocking admin `approve` while allowing `reject`/`remove`, and restoration on reactivation through FEAT-010;
- role and ownership denials across signed-out callers, members, non-owning businesses, and non-admins, plus omission of reviewer identity from business-facing history;
- verification that promotional posts and moderation data never enter Itinerary Planning inputs, tool outputs, or model prompts (`CON-03`).

- **Source/Need:** PRD `NFR-04`, `CON-03`, FEAT-016 quality allocation, and Test Strategy `TS-02`, `TS-03`, `TS-07`, `TS-09`, `TS-13`, `TS-14`, and `TS-15`.
- **Assessment Basis:** Run Go unit and in-process HTTP contract tests with a fake media storage adapter; run disposable PostgreSQL 18 integration and concurrency tests; run TS-14 moderation and suspension suites; validate the OpenAPI contract; run React component tests with MSW for form recovery, image gallery, empty queue, and error states; inspect planning-tool queries and unit tests for absence of `posts` / `promotion` reads.

### NFR-002: Accessible and Localized Promotion and Moderation Flows

Business promotion management, the rich-text and image attachment composer, the shared feed promotion card and gallery, and the administrator moderation queue and review dialogs MUST meet applicable WCAG 2.2 AA criteria and [Global UI Design](../../blueprint/ui-design/README.md#accessibility-and-verification) checks in Vietnamese and English and in both themes. Image previews and gallery images MUST provide accessible alternatives, keyboard operation MUST cover image selection/removal and moderation dialogs with focus return, and validation errors MUST be announced without moving focus.

- **Source/Need:** Test Strategy `TS-08` and Global UI Design.
- **Assessment Basis:** Run automated Chromium and axe checks across the Test Strategy widths, themes, languages, reduced motion, and 200% text enlargement, paired with manual keyboard and screen-reader verification of submission, editing, withdrawal, approval, rejection, and removal.

### NFR-003: Safe Content, Media Integrity, Cache Isolation, and Log Privacy

Promotional rich-text content and moderation reasons MUST NOT execute script or load unapproved embedded resources when rendered. Uploaded images MUST be validated by actual image content (not filename or client MIME header alone) and served from the controlled media origin. All promotional, feed, and moderation responses MUST be excluded from shared caches (`Cache-Control: no-store`) so editing, withdrawal, removal, and account suspension take effect immediately. Structured logs and traces MUST exclude personal emails, raw credentials, media storage secrets, and unauthorized private content under PRD `NFR-08`.

- **Source/Need:** PRD `NFR-08`, `CON-03`, Security and Operations Conventions, and HTTP Interface Conventions.
- **Assessment Basis:** Run contract and component tests with hostile rich-text payloads, spoofed image files, and oversized uploads; verify `Cache-Control: no-store` on all promotion and moderation responses; inspect logs and traces from `TS-03` runs for sensitive fields.

### NFR-004: Real-Boundary Acceptance and Exposure Isolation

Before public exposure, the release candidate MUST demonstrate the promotional post part of `UJ-07` end to end through Chromium, the running Go API, PostgreSQL 18, real FEAT-001 sessions, an activated FEAT-009 business account, and controlled R2 media storage in an authorized isolated environment:

1. A business account creates a promotion with rich text and images; it stays absent from the public feed until approved.
2. An administrator reviews and rejects revision 1 with a reason; the business views the reason (without reviewer identity), edits text and images to create revision 2, and resubmits.
3. The administrator approves revision 2; the promotion appears in the shared public feed with its `promotion` label and image gallery, and a member likes and comments on it.
4. The business edits revision 2 to revision 3; the promotion disappears immediately from the public feed; the administrator reapproves revision 3 and it reappears with its preserved likes and comments.
5. The administrator removes the approved promotion with a reason; it disappears from the public feed while the post, revisions, and full moderation history remain inspectable by the administrator (and reason visible to the business).
6. A second business promotion is withdrawn by its owner and disappears from public reads while retaining history.

Component tests using MSW do not substitute for this real-boundary evidence. Until separate release authorization is granted, unfinished FEAT-016 routes, navigation entries, image upload handlers, and API operations MUST remain confined to isolated development, CI, or authorized release verification environments.

- **Source/Need:** PRD `SC-05`, Test Strategy `TS-06`, `TS-10`, and `TS-15`.
- **Assessment Basis:** Record the deployed revision, environment, browser/API/PostgreSQL/R2 handoffs, journey outcomes, and live Postman CLI conformance results (`TS-15`).

## 8. Technical Constraints

- **Capability Ownership:** Implement promotional post and moderation operations within the backend `publishing` capability and the web `publishing` feature module, reading account role, status, and display fields only through narrow Accounts and Access operations.
  _(Source: [Codebase Design](../../blueprint/codebase-design.md) under Capability Ownership; [System Design](../../blueprint/system-design.md).)_
- **Data Impact Assessment:** Current migration `00012_moment_publishing.sql` creates `posts`, `post_revisions`, `post_likes`, and `post_comments` but does not yet create `post_moderation_events`, promotion image storage per revision, the moderation queue index `posts(created_at, id)`, or the business owner list index `posts(author_id, created_at DESC, id)`. The `agx-spec FEAT-016 data` step MUST assess these additive schema changes, constraints (including promotion creation keys and revision-scoped image references), and locking rules in `data-impact.md`.
  _(Source: [Database Design](../../blueprint/database-design.md#posts-and-moderation); `00012_moment_publishing.sql`.)_
- **Shared Interaction Target:** Public feed, single-post reads, likes, and comments MUST continue using the shared `posts` model established by FEAT-012 without duplicating interaction endpoints for promotions.
  _(Source: [FEAT-012 Spec](../FEAT-012/spec.md#8-technical-constraints); Database Design `posts`.)_
- **Rich Text and Controlled Media Storage:** Edit promotional text with lazily loaded Tiptap React and StarterKit validated against the FEAT-012 schema on the backend and rendered safely in the browser. Upload validated JPEG, PNG, and WebP images (≤ 2 MiB each, up to 4 per revision) to controlled Cloudflare R2 storage outside database transactions, cleaning up orphaned uploads on failed writes where feasible.
  _(Source: [Technology Stack](../../blueprint/tech-stack.md); [FEAT-009 Spec](../FEAT-009/spec.md#8-technical-constraints); Security Convention.)_
- **Planning Separation:** Keep the `publishing` capability isolated from `planning`; Itinerary Planning services, tools, and evaluation runners MUST NOT import or query promotional posts.
  _(Source: PRD `CON-03`; Codebase Design.)_
- **Consumer Contract:** Before implementation begins, document all promotional post and moderation operations (including multipart/image upload handling, revision concurrency fields, pagination, state filters, `Cache-Control: no-store`, and RFC 9457 errors) in `docs/contracts/openapi.yaml` during `agx-spec FEAT-016 api`.
  _(Source: PRD `FR-20`; [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md#rules).)_

## 9. Acceptance Criteria

Times are local Ho Chi Minh City times (`Asia/Ho_Chi_Minh`). "Saigon Bites" and "Pho Corner" are active `business` accounts. "An" and "Binh" are active `admin` accounts. "Lan" and "Minh" are active `member` accounts.

```gherkin
Feature: Moderated Promotional Posts
  Business accounts manage their own promotional posts with optional images,
  and administrators control public visibility while retaining moderation history.

  @AC-001
  Scenario: Create a promotional post with images and keep it hidden until approved
    When Saigon Bites creates a promotion reading "Weekend 20% off in District 1" with 2 valid JPEG images and request key "promo-key-00000001"
    Then the promotion is created at revision 1 in state "pending_review" with both attached images
    And the promotion does not appear in the public feed
    And a public reader requesting the promotion by ID receives a not-found problem

  @AC-002
  Scenario: List and filter a business account's own promotions
    Given Saigon Bites has 1 "pending_review" promotion, 1 "published" promotion, and 1 "rejected" promotion
    And Pho Corner has 1 "pending_review" promotion
    When Saigon Bites lists its promotions filtered by state "rejected"
    Then the list returns only Saigon Bites's rejected promotion with its latest decision and reason
    And Pho Corner's promotion is not included

  @AC-003
  Scenario: List the administrator moderation queue oldest first and handle empty queue
    Given Saigon Bites created promotion P1 at 2026-12-13 08:00 in "pending_review"
    And Pho Corner created promotion P2 at 2026-12-13 09:00 in "pending_review"
    When An opens the moderation queue with default parameters
    Then the queue lists P1 before P2 with each business's display name and account status
    When An filters promotions by state "removed" when none exist
    Then an empty list is returned without error

  @AC-004
  Scenario: Reject invalid promotional content, images, reasons, or filters
    When Saigon Bites submits a promotion with 5 valid JPEG images
    Then the request is rejected with an RFC 9457 invalid-input problem identifying the image count limit
    And no promotion is created
    When Saigon Bites submits a promotion with a 3 MiB PNG image or a spoofed non-image file
    Then the request is rejected with an RFC 9457 invalid-input problem
    And no promotion is created
    When An rejects a "pending_review" promotion with a blank reason
    Then the request is rejected with an RFC 9457 invalid-input problem identifying "reason"
    And the promotion remains in "pending_review"

  @AC-005
  Scenario: Localize promotional and moderation views in Vietnamese and English
    Given Saigon Bites has a promotion approved at 2026-12-13 14:30
    When a user views the shared feed and moderation status in Vietnamese and then switches to English
    Then labels, promotion badges, status indicators, and validation messages switch language
    And the promotional text and moderation reason stay as written
    And the publication time is displayed as 2026-12-13 14:30 in Ho Chi Minh City time

  Rule: BR-001 Business Ownership and Submission Authority

    @AC-006
    Scenario: Deny non-business accounts and non-owning businesses on business endpoints
      Given Saigon Bites owns promotion P1 in "pending_review"
      When Lan attempts to create a promotional post
      Then the request is rejected with a forbidden problem
      When Pho Corner attempts to inspect, edit, or withdraw P1
      Then each request is rejected with a forbidden or not-found problem without disclosing P1's content
      And P1 remains unchanged

  Rule: BR-002 Administrator Moderation Authority

    @AC-007
    Scenario: Deny non-administrators and unauthenticated callers on moderation endpoints
      Given Saigon Bites owns promotion P1 in "pending_review"
      When a signed-out traveler attempts to list the moderation queue
      Then the request is rejected with an unauthenticated problem
      When Saigon Bites or Lan attempts to approve, reject, or remove P1
      Then each request is rejected with a forbidden problem
      And P1 remains in "pending_review" with no moderation events

  Rule: BR-003 Approved-Version Visibility and Shared Feed Integration

    @AC-008
    Scenario: Approve a promotion and allow public reading, likes, and comments
      Given Saigon Bites created promotion P1 at revision 1 with 1 valid WebP image in "pending_review"
      And Lan published moment M1 at 2026-12-13 09:00
      When An approves P1 at revision 1 at 2026-12-13 10:00
      Then P1 moves to "published" with visible_since 2026-12-13 10:00
      And the public feed shows P1 before M1 with kind "promotion" and its attached image
      When Minh likes P1 and posts a comment "Looks delicious!"
      Then P1 shows 1 like and 1 comment to signed-out readers

  Rule: BR-004 Promotional Content and Optional Image Attachments

    @AC-009
    Scenario: Preserve state when media storage fails during submission
      Given controlled media storage is unavailable
      When Saigon Bites submits a promotion with valid text and 1 valid JPEG image
      Then the request is rejected with an RFC 9457 error
      And no promotion is persisted

  Rule: BR-005 Immutable Revisions, Reapproval, and Visibility Lifecycle

    @AC-010
    Scenario: Hide an approved promotion on edit and restore interactions on reapproval
      Given Saigon Bites's promotion P1 at revision 1 with images I1 and I2 is "published" with 2 likes and 1 comment
      When Saigon Bites edits P1 naming revision 1 with updated text, retaining I1 and adding new image I3
      Then P1 moves to revision 2 in "pending_review" with images I1 and I3
      And P1 is immediately absent from the public feed and public like or comment requests return not found
      When An approves P1 at revision 2 at 2026-12-13 15:00
      Then P1 moves to "published" with visible_since 2026-12-13 15:00
      And the public feed displays revision 2 with images I1 and I3 and the preserved 2 likes and 1 comment

    @AC-011
    Scenario: Reject a promotion, edit it, and resubmit for review
      Given Saigon Bites's promotion P1 at revision 1 is "pending_review"
      When An rejects P1 at revision 1 with reason "Missing opening hours detail"
      Then P1 moves to "rejected" and stays hidden from the public feed
      When Saigon Bites edits P1 naming revision 1 with updated text
      Then P1 moves to revision 2 in "pending_review"
      And An's moderation queue lists P1 at revision 2

  Rule: BR-006 Exact-Revision Moderation and Retained History

    @AC-012
    Scenario: Reject stale moderation or edit requests under concurrent changes
      Given Saigon Bites's promotion P1 is at revision 1 in "pending_review"
      And Saigon Bites edits P1 naming revision 1, advancing it to revision 2
      When An attempts to approve P1 naming revision 1
      Then the request is rejected with a conflict problem
      And P1 remains at revision 2 in "pending_review" with no approval event

    @AC-013
    Scenario: Remove an approved promotion while retaining post and moderation history
      Given Saigon Bites's promotion P1 at revision 2 is "published" with 1 like and 1 comment
      When An removes P1 naming revision 2 with reason "Offer expired early"
      Then P1 moves to "removed" and disappears from the public feed and public single-post reads
      And public likes and comments on P1 are hidden and new interactions return not found
      And An can still inspect P1, revisions 1 and 2, and the full moderation history including the removal reason
      When Saigon Bites attempts to edit or withdraw P1
      Then each request is rejected with a conflict problem

    @AC-014
    Scenario: Withdraw a promotion idempotently and enforce terminal state
      Given Saigon Bites's promotion P1 is "published"
      When Saigon Bites withdraws P1
      Then P1 moves to "withdrawn" and disappears from the public feed
      When Saigon Bites withdraws P1 a second time
      Then the request succeeds and P1 remains "withdrawn"
      When Saigon Bites attempts to edit P1 or An attempts to approve P1
      Then each request is rejected with a conflict problem

  Rule: BR-007 Moderation History Access and Reviewer Privacy

    @AC-015
    Scenario: Show moderation history to business owner without exposing reviewer identity
      Given An rejected Saigon Bites's promotion P1 at revision 1 with reason "Unclear discount terms"
      And Binh approved P1 at revision 2
      When Saigon Bites inspects P1
      Then Saigon Bites sees both moderation events with revision numbers, decisions, timestamps, and the rejection reason
      And the response omits An's and Binh's names, account IDs, and email addresses
      When An inspects P1
      Then An sees all revisions and the full moderation history including An's and Binh's reviewer identities

  Rule: BR-008 Suspended Business Account Restrictions

    @AC-016
    Scenario: Block approving a suspended business's promotion while allowing rejection or removal
      Given Saigon Bites has promotion P1 in "pending_review" and promotion P2 in "published"
      And Saigon Bites is suspended through FEAT-010
      Then P2 is hidden from the public feed
      When An attempts to approve P1 at revision 1
      Then the request is rejected with a conflict problem and P1 stays "pending_review"
      When An rejects P1 with reason "Account suspended" and removes P2 with reason "Policy violation"
      Then P1 moves to "rejected" and P2 moves to "removed" with both events recorded

  Rule: BR-009 Retry-Safe Creation

    @AC-017
    Scenario: Return the original promotion on retry and reject key reuse with different content
      Given Saigon Bites created promotion P1 with request key "promo-key-00000099"
      When Saigon Bites retries creation with request key "promo-key-00000099" and the same text and images
      Then the response returns P1 and no duplicate promotion is created
      When Saigon Bites submits different text with request key "promo-key-00000099"
      Then the request is rejected with an RFC 9457 conflict or invalid-input problem
      And no new promotion is created

  Rule: BR-010 Exclusion from Itinerary Planning

    @AC-018
    Scenario: Exclude approved promotions from Agent Mode and Manual Mode planning
      Given Saigon Bites's promotion P1 is "published" and visible in the public feed
      When Lan starts an Agent Mode planning run or searches checked places for Manual Mode
      Then P1's text, images, and metadata do not appear in planning tool results, candidate proposals, or model context
```

### Coverage

| Acceptance ID | Covers                                                                 | Observable Outcome                                                                                          |
| ------------- | ---------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| AC-001        | FR-001, BR-003, BR-004, Promotion None → Pending Review                | New promotion with images enters `pending_review` and stays hidden from public reads.                       |
| AC-002        | FR-002, BR-001                                                         | Business lists and filters only its own promotions with latest moderation decision.                         |
| AC-003        | FR-006, BR-002                                                         | Admin queue orders `pending_review` oldest first and returns an empty list when no matches exist.           |
| AC-004        | FR-012, BR-004, BR-006, invalid creation and reason rows               | Invalid image count/size/format and blank moderation reasons are rejected with no state change.             |
| AC-005        | FR-014                                                                 | Promotional and moderation UI localizes in Vietnamese and English with Ho Chi Minh City timestamps.         |
| AC-006        | FR-013, BR-001                                                         | Members and non-owning businesses are denied access to business promotion endpoints.                        |
| AC-007        | FR-013, BR-002                                                         | Signed-out callers, members, and businesses are denied moderation endpoints.                                |
| AC-008        | FR-008, FR-011, BR-003, Pending Review → Published                     | Approved promotion enters the shared public feed with kind `promotion`, images, likes, and comments.        |
| AC-009        | FR-012, BR-004, upload failure row                                     | Media upload failure rejects creation without persisting partial promotion state.                           |
| AC-010        | FR-004, FR-008, FR-011, BR-005, Published → Pending Review → Published | Editing an approved promotion hides it; reapproval updates `visible_since` and restores prior interactions. |
| AC-011        | FR-004, FR-009, BR-005, Pending Review → Rejected → Pending Review     | Rejected promotion can be edited to a new revision and re-enters the moderation queue.                      |
| AC-012        | FR-004, FR-008, BR-006, stale-revision conflict rows                   | Moderation targeting a superseded revision is rejected as a conflict with no state change.                  |
| AC-013        | FR-010, FR-007, BR-006, Published → Removed and terminal rows          | Removal hides the promotion, retains post/revisions/history, and blocks further business edits/withdrawals. |
| AC-014        | FR-005, BR-006, Withdraw, repeated Withdraw, and terminal rows         | Withdrawal hides the promotion, is idempotent on repeat, and blocks later edits or approval.                |
| AC-015        | FR-003, FR-007, BR-007                                                 | Business sees its own moderation history without reviewer identity; admin sees full history and revisions.  |
| AC-016        | FR-008, FR-009, FR-010, BR-008, suspended-owner approval rejection row | Suspended business promotions stay hidden and cannot be approved, but can still be rejected or removed.     |
| AC-017        | FR-001, FR-012, BR-009, retry and key-conflict rows                    | Matching retries return the original promotion; reusing a key with different content is rejected.           |
| AC-018        | BR-010                                                                 | Approved promotions never appear in planning tool results, candidate proposals, or model context.           |

## 10. References

| Artifact / Section                                                                                                                                                                  | Role                                                                                                  |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| [FEAT-016 Feature Record](feature.agenix.json) and [PRD Social and Administrative Controls](../../PRD.md#social-and-administrative-controls)                                        | Scope, pinned revisions, PRD `FR-18`, `FR-20`, and `FR-22`.                                           |
| [PRD User Journeys](../../PRD.md#4-user-journeys), [Scope](../../PRD.md#3-scope), and [Agent and Data Constraints](../../PRD.md#6-agent-and-data-constraints)                       | `UJ-07`, excluded paid-ad/personalized-feed scope, and `CON-03` planning separation.                  |
| [PRD Verification and Operations](../../PRD.md#7-verification-and-operations) and [Success Criteria](../../PRD.md#8-success-criteria)                                               | `NFR-04` quality allocation, `NFR-08` log privacy, and `SC-05` journey acceptance.                    |
| [Domain Model Community Publishing](../../blueprint/domain-model.md#9-community-publishing) and [Context Map](../../blueprint/domain-model.md#3-context-map)                        | Promotional post ownership, moderation, and Community Publishing boundaries.                          |
| [System Design](../../blueprint/system-design.md) and [Codebase Design](../../blueprint/codebase-design.md)                                                                         | Community Publishing responsibilities and `publishing` module ownership.                              |
| [Database Design Posts and Moderation](../../blueprint/database-design.md#posts-and-moderation) and [Initial Access Paths](../../blueprint/database-design.md#initial-access-paths) | `posts`, `post_revisions`, `post_moderation_events`, visibility constraints, and queue indexes.       |
| [Migration 00012 Moment Publishing](../../../apps/backend/db/migrations/00012_moment_publishing.sql)                                                                                | Current implemented `posts`, `post_revisions`, `post_likes`, and `post_comments` schema baseline.     |
| [FEAT-012 Spec](../FEAT-012/spec.md)                                                                                                                                                | Shared feed, rich-text schema (`BR-006`), likes, comments, and suspended-account hiding (`BR-005`).   |
| [FEAT-009 Spec](../FEAT-009/spec.md)                                                                                                                                                | Activated `business` accounts and controlled R2 media upload conventions (`BR-005`).                  |
| [FEAT-001 Spec](../FEAT-001/spec.md) and [FEAT-010 Spec](../FEAT-010/spec.md)                                                                                                       | Authentication, role/eligibility checks (`BR-006`), and account suspension/reactivation.              |
| [Technology Stack](../../blueprint/tech-stack.md)                                                                                                                                   | Tiptap React/StarterKit rich-text editor and Cloudflare R2 media storage.                             |
| [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md#rules) and [Security Convention](../../blueprint/conventions/security.convention.md)              | Pagination, idempotency, revision-checked writes, `no-store` caching, RFC 9457, and rich-text safety. |
| [Global UI Design](../../blueprint/ui-design/README.md#accessibility-and-verification) and [Test Strategy](../../blueprint/test-strategy.md)                                        | Bilingual UI, WCAG 2.2 AA accessibility checks, and `TS-02`–`TS-15` verification boundaries.          |
