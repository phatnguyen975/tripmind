# Spec: Moment Posts and Reactions

> **Status:** Approved  
> **Owner:** TripMind  
> **Revision:** 1  
> **Last Updated:** 2026-12-09

## 1. Context

FEAT-012 lets members publish travel moments without prior approval, and lets users like and comment on posts. The [feature record](feature.agenix.json) pins PRD FR-18 (moment posts, likes and comments), FR-20, user journey UJ-07 and the feature's NFR-04 allocation. The [Community Publishing domain](../../blueprint/domain-model.md#9-community-publishing) owns post ownership and visibility. [Database Design](../../blueprint/database-design.md#posts-and-moderation) owns the stored post, revision, like and comment model.

This feature builds on [FEAT-001](../FEAT-001/spec.md), which supplies identity, sessions, roles and account eligibility. [FEAT-010](../FEAT-010/spec.md) supplies account suspension and reactivation, which change what FEAT-012 shows. [FEAT-016](../FEAT-016/feature.agenix.json) depends on this feature. It adds promotional posts that share the same interaction target and owns when a promotion becomes visible. FEAT-012 therefore defines likes, comments and the feed for any visible post and demonstrates them with moments only.

Terms used in this specification:

- A **moment** is a post of kind `moment`, written by a member in the supported rich-text format.
- A post is **visible** while it is published and its author's account is active. A moment is published from creation until its author withdraws it. FEAT-016 defines when a promotion is published.
- A **like** is one account's endorsement of one post. A **comment** is plain text written by one account on one post.
- An **interacting account** is an active account with the member, business or administrator role.
- **Text length** is the number of Unicode code points in the text, after removing leading and trailing whitespace. For a moment, it counts the text content of the rich-text document, without markup.

The following decisions were confirmed by the stakeholder on 2026-12-09:

- Anyone can read the feed, posts, like counts and comments, including signed-out travelers. Liking and commenting require sign-in.
- Every active account can like and comment, whatever its role. Only members can publish moments.
- Authors can edit and withdraw their own moments. An edit keeps the moment visible without approval. A withdrawal hides the moment and its interactions and keeps the stored data.
- Comment authors can delete their own comments. Comments cannot be edited.
- Moments contain rich text only. Image upload is excluded.
- While an account is suspended, its posts, comments and likes are hidden from everyone and excluded from counts. They reappear when the account is reactivated.
- A moment has at most 5,000 characters of text, and a comment at most 1,000 characters. Empty and whitespace-only content is rejected.

MUST, MUST NOT, SHOULD and MAY follow the PRD glossary. FR, BR, NFR and AC identifiers below are local to FEAT-012. PRD and other feature identifiers are qualified explicitly.

## 2. Scope

### In Scope

- Publishing a rich-text moment as a member, without prior approval.
- Editing and withdrawing one's own moment.
- A public feed of visible posts, newest first, and a public view of a single post.
- Liking and unliking a visible post as an interacting account, with like counts and the viewer's own like state.
- Commenting on a visible post as an interacting account, listing its comments oldest first, and deleting one's own comment.
- Hiding content of suspended accounts and showing it again after reactivation.
- Retry-safe creation of moments and comments.
- Use in Vietnamese and English.

### Out of Scope

- Images, video or other attachments in moments or comments. The current media design serves only checked, approved assets.
- Administrator removal or moderation of moments, comments or likes. PRD FR-18 gives administrator removal only for promotional posts, and adding it to moments needs product-owner approval.
- Promotional posts, their submission, review, visibility and moderation history. [FEAT-016](../FEAT-016/feature.agenix.json) owns these.
- Editing comments, threaded replies, reactions other than a like, mentions, hashtags and place tagging.
- Author profile pages, per-author post lists, following, notifications and search over posts.
- Personalized feeds, private messages and chat. PRD Section 3 excludes them.
- Reporting posts or comments, and blocking accounts. [FEAT-015](../FEAT-015/feature.agenix.json) owns member blocks and reports for companion matching only.
- Restoring a withdrawn moment or a deleted comment.

## 3. Actors and Flow

### Actors

- **Member:** An active account with the member role, signed in through FEAT-001. Publishes, edits and withdraws their own moments. Likes and comments as an interacting account.
- **Business account and administrator:** Active accounts with these roles. They like and comment as interacting accounts but cannot publish moments.
- **Signed-out traveler:** Reads the feed, posts and comments. Is asked to sign in before liking or commenting.
- **Administrator (FEAT-010):** Suspends and reactivates accounts. This changes which content FEAT-012 shows under BR-005.

### Preconditions

- A member who publishes is signed in with a valid session for an active member account.
- An account that likes or comments is signed in with a valid session for an active account.

### Main Flow

1. Lan, a member, writes a moment in the rich-text editor and publishes it.
2. TripMind validates the content, publishes the moment and shows it at the top of the feed with Lan's display name, avatar and publication time.
3. Minh, another member, opens the feed and likes Lan's moment. The like count increases, and the moment shows that Minh likes it.
4. Minh comments on the moment. The comment appears last in the moment's comments, and the comment count increases.
5. A signed-out traveler opens the feed and sees the moment, its like count and its comments.
6. Lan corrects a typo by editing the moment. The moment keeps its feed position, likes and comments and is marked as edited.
7. Later, Lan withdraws the moment. It disappears from the feed, and its likes and comments are no longer shown.

Section 9 covers invalid content, stale edits, unlikes, comment deletion, retries, hidden and unknown posts, suspension, denied access and empty states.

## 4. Business Rules

- **BR-001 (Publishing authority):** Only an active account with the member role MAY publish a moment. Only the moment's author MAY edit or withdraw it, and only while that author's account is active. Business accounts and administrators MUST NOT publish, edit or withdraw moments. An author, account identifier or role supplied by the caller MUST NOT grant authority.
  _(Source: PRD FR-18 and FR-20, FEAT-001 BR-006, and stakeholder decisions on 2026-12-09.)_
- **BR-002 (Public reading):** The feed, a single visible post, its like count and its visible comments MUST be readable without a session. A read MUST include viewer-specific state only for a session of an active account. A read that presents a missing, invalid or expired session, or a session of a suspended account, MUST be served as a signed-out read without viewer-specific state.
  _(Source: stakeholder viewing decision on 2026-12-09, and FEAT-001 BR-006.)_
- **BR-003 (Interaction authority):** Only an interacting account MAY like, unlike or comment. A like or comment MUST be accepted only while the target post is visible. Only a comment's author MAY delete it, and only while that author's account is active. Post authors and administrators MUST NOT delete other accounts' comments. An account identifier supplied by the caller MUST NOT grant authority.
  _(Source: PRD FR-18 "users", FR-20, Database Design under Posts and Moderation, and stakeholder decisions on 2026-12-09.)_
- **BR-004 (Visibility of posts and interactions):** A post is visible while it is published and its author's account is active. A post that is not visible MUST be treated as not found by every read and interaction, including reads by its author. Likes and comments of a post that is not visible MUST NOT be shown. A withdrawn moment, its revisions, likes and comments MUST be kept in storage.
  _(Source: Domain Model under Community Publishing, Database Design Public visibility constraint, and the stakeholder withdrawal decision on 2026-12-09.)_
- **BR-005 (Suspended accounts):** While an account is suspended, its posts, comments and likes MUST be hidden from everyone and excluded from like and comment counts. Suspension MUST NOT delete them. After reactivation, they MUST be shown again under the other rules in this section. A suspension or reactivation MUST take effect on the next read after FEAT-010 completes it.
  _(Source: PRD FR-22, FEAT-010 suspension rules, Test Strategy TS-14, and the stakeholder suspension decision on 2026-12-09.)_
- **BR-006 (Moment content):** A moment MUST use only the supported rich-text schema. Its text length MUST be from 1 to 5,000 characters. A link MUST use an `http` or `https` URL. Content with an unsupported node, mark, attribute or link scheme MUST be rejected, not silently changed. Accepted content MUST be shown as submitted.
  _(Source: Technology Stack under Post editing, Security Convention, and the stakeholder content decisions on 2026-12-09.)_
- **BR-007 (Comment content):** A comment is plain text. Its text length MUST be from 1 to 1,000 characters. TripMind MUST remove leading and trailing whitespace and keep inner line breaks. Comment text MUST be shown as text, without interpreting any markup it contains.
  _(Source: Security Convention and the stakeholder content decisions on 2026-12-09.)_
- **BR-008 (Moment editing):** An edit replaces the moment's content with a new revision and keeps the moment visible without approval. It MUST keep the moment's publication time and feed position, likes and comments. An edit MUST name the revision it replaces. An edit naming a revision that is no longer current MUST be rejected as a conflict and leave the moment unchanged. An edited moment MUST show that it was edited and when it was last edited.
  _(Source: PRD FR-18, Database Design `post_revisions`, HTTP Interface Conventions on revision-checked writes, and the stakeholder edit decision on 2026-12-09.)_
- **BR-009 (One like per account):** An account has at most one like on a post. Liking a post the account already likes MUST succeed and keep the single like. Unliking a post the account does not like MUST succeed and change nothing. Concurrent likes from one account MUST result in one like.
  _(Source: Database Design `post_likes`.)_
- **BR-010 (Retry-safe creation):** A request to publish a moment or add a comment MUST carry a client-generated request key. A retry with the same key and the same content from the same account MUST return the original moment or comment and MUST NOT create another, including when the requests arrive concurrently. Reusing a key with different content MUST be rejected and create nothing.
  _(Source: HTTP Interface Conventions on retryable mutations, and the duplicate-prevention intent of PRD FR-15.)_

## 5. Functional Requirements

- **FR-001 (Publish a moment):** The backend MUST let a member publish a moment under BR-001, BR-006 and BR-010. The moment MUST be visible immediately without approval. The response MUST include the moment's identifier, current revision, content and publication time. _(Source: PRD FR-18, BR-001, BR-006, BR-010.)_
- **FR-002 (Show the feed):** TripMind MUST return visible posts in pages, newest publication time first, then by post identifier. Each post MUST include its identifier, kind, content, author display name and avatar or an indication that the default avatar applies, publication time, edited marker and last edit time when edited, like count and comment count. Paging MUST NOT repeat or skip posts that remain visible between page requests. An empty feed MUST return an empty result, not an error. _(Source: PRD FR-18 and FR-20, BR-002, BR-004, Database Design under Initial Access Paths.)_
- **FR-003 (Show a post):** TripMind MUST return a single visible post with the fields listed in FR-002. A post that is not visible or does not exist MUST return a not-found problem under BR-004. _(Source: BR-002, BR-004.)_
- **FR-004 (Show the viewer's own state):** For an active account's session, each post in the feed and in a single post read MUST state whether the viewer likes it and whether the viewer can edit and withdraw it. Each listed comment MUST state whether the viewer can delete it. Signed-out reads MUST omit this state. _(Source: BR-001, BR-002, BR-003.)_
- **FR-005 (Edit a moment):** The backend MUST let the author edit their moment under BR-001, BR-006 and BR-008. The response MUST include the new current revision, content and last edit time. _(Source: PRD FR-18, BR-008.)_
- **FR-006 (Withdraw a moment):** The backend MUST let the author withdraw their moment under BR-001. Afterwards the moment MUST NOT appear in the feed or single post reads, and its likes and comments MUST NOT be shown, under BR-004. A repeated withdrawal by the author MUST succeed without further change. _(Source: Moment state table, BR-004.)_
- **FR-007 (Like and unlike):** The backend MUST let an interacting account like and unlike a visible post under BR-003 and BR-009. The response MUST include the post's like count and whether the account now likes it. _(Source: PRD FR-18, BR-003, BR-009.)_
- **FR-008 (Add a comment):** The backend MUST let an interacting account add a comment to a visible post under BR-003, BR-007 and BR-010. The response MUST include the comment's identifier, stored text, author display name and creation time. _(Source: PRD FR-18, BR-003, BR-007, BR-010.)_
- **FR-009 (List comments):** TripMind MUST return a visible post's visible comments in pages, oldest creation time first, then by comment identifier. Each comment MUST include its identifier, text, author display name and avatar or default-avatar indication, and creation time. A post without visible comments MUST return an empty result. _(Source: PRD FR-18, BR-004, BR-005, Database Design `post_comments`.)_
- **FR-010 (Delete a comment):** The backend MUST let a comment's author delete it under BR-003. A deleted comment MUST NOT appear in any read or count and cannot be restored. A repeated deletion by the author MUST succeed without further change. _(Source: Comment state table, BR-003.)_
- **FR-011 (Hide suspended accounts' content):** The feed, single post reads, comment lists and counts MUST apply BR-005. _(Source: BR-005.)_
- **FR-012 (Reject invalid input):** The backend MUST reject moment content that breaks BR-006, comment text that breaks BR-007, a missing request key under BR-010 and invalid pagination input. Each rejection MUST be an RFC 9457 problem that identifies the invalid field or rule and MUST leave stored posts, likes and comments unchanged. The browser MUST keep the entered content after a rejection so the author can correct it. _(Source: PRD FR-15 and FR-20, HTTP Interface Conventions.)_
- **FR-013 (Unknown or hidden targets):** A like, unlike, comment, comment list, edit or withdrawal for a post that does not exist or is not visible MUST return a not-found problem. A deletion of a comment that does not exist or whose post is not visible MUST return a not-found problem. Each MUST leave stored data unchanged. _(Source: BR-004.)_
- **FR-014 (Enforce access):** The backend MUST enforce BR-001 and BR-003 for every direct request, including requests that name another account. A write without a valid session MUST be rejected as unauthenticated. A pending or suspended account MUST be denied as FEAT-001 defines. An active account acting outside its authority MUST be rejected as forbidden. Rejections MUST use RFC 9457 and leave stored data unchanged. _(Source: PRD FR-15 and FR-20, FEAT-001 BR-006.)_
- **FR-015 (Prompt signed-out travelers):** When a signed-out traveler chooses to like, comment or publish, the browser MUST offer sign-in, and the feed MUST remain usable. Where the traveler lands after sign-in is left to the UI step. _(Source: BR-002, PRD UJ-07.)_
- **FR-016 (Localize the feed):** TripMind MUST present the feed, posts, comments, editor, controls and feedback in Vietnamese and English. Moment and comment text MUST be shown as written. Times MUST be shown in Ho Chi Minh City time. _(Source: Global UI Design under Theme and Localization.)_

## 6. State Transitions

Visibility under BR-004 and BR-005 is derived from the states below and from the author's account status. Access rejections under FR-014 apply before these guards and leave all state unchanged.

### Moment

| From State | Event    | Guard                                                     | Outcome             | Observable Effect                                                       |
| ---------- | -------- | --------------------------------------------------------- | ------------------- | ----------------------------------------------------------------------- |
| None       | Publish  | Content is valid and the request key is new               | Accepted: Published | Moment is first in the feed (FR-001).                                   |
| None       | Publish  | Same request key and same content as a published moment   | Accepted: unchanged | The original moment is returned and no other is created (BR-010).       |
| None       | Publish  | Content is invalid or the request key is reused otherwise | Rejected: None      | Invalid-input problem, nothing created (FR-012).                        |
| Published  | Edit     | Author is active, content is valid, revision is current   | Accepted: Published | New revision shown with the edited marker, same feed position (BR-008). |
| Published  | Edit     | Revision is not current                                   | Rejected: Published | Conflict problem, content unchanged (BR-008).                           |
| Published  | Edit     | Content is invalid                                        | Rejected: Published | Invalid-input problem, content unchanged (FR-012).                      |
| Published  | Withdraw | Author is active                                          | Accepted: Withdrawn | Moment, likes and comments no longer shown (FR-006).                    |
| Withdrawn  | Withdraw | Requester is the author                                   | Accepted: Withdrawn | Success without further change (FR-006).                                |
| Withdrawn  | Edit     | Unconditional                                             | Rejected: Withdrawn | Not-found problem (FR-013).                                             |

Edit guards are evaluated in this order: post visible, current revision, valid content. The first failed guard determines the rejection. Of two concurrent edits naming the same revision, exactly one is accepted and the other is rejected as a conflict. A like or comment that is accepted before a concurrent withdrawal takes effect is kept but hidden with the moment. One that is evaluated after it is rejected as not found.

### Like

The state applies to one account and one post.

| From State | Event  | Guard            | Outcome             | Observable Effect                     |
| ---------- | ------ | ---------------- | ------------------- | ------------------------------------- |
| Not liked  | Like   | Post is visible  | Accepted: Liked     | Like count increases by one (FR-007). |
| Liked      | Like   | Post is visible  | Accepted: Liked     | Like count unchanged (BR-009).        |
| Liked      | Unlike | Post is visible  | Accepted: Not liked | Like count decreases by one (FR-007). |
| Not liked  | Unlike | Post is visible  | Accepted: Not liked | Like count unchanged (BR-009).        |
| Any        | Any    | Post not visible | Rejected: unchanged | Not-found problem (FR-013).           |

### Comment

| From State | Event  | Guard                                                     | Outcome             | Observable Effect                                 |
| ---------- | ------ | --------------------------------------------------------- | ------------------- | ------------------------------------------------- |
| None       | Add    | Post is visible, text is valid and the request key is new | Accepted: Visible   | Comment is listed last and the count increases.   |
| None       | Add    | Same request key and same text as an existing comment     | Accepted: unchanged | The original comment is returned (BR-010).        |
| None       | Add    | Text is invalid or the request key is reused otherwise    | Rejected: None      | Invalid-input problem, nothing created (FR-012).  |
| Visible    | Delete | Requester is the comment author and the post is visible   | Accepted: Deleted   | Comment no longer listed and the count decreases. |
| Deleted    | Delete | Requester is the comment author and the post is visible   | Accepted: Deleted   | Success without further change (FR-010).          |
| Visible    | Delete | Requester is not the comment author                       | Rejected: Visible   | Forbidden problem, comment unchanged (FR-014).    |

There is no event to restore a withdrawn moment or a deleted comment, or to edit a comment.

## 7. Non-Functional Requirements

### NFR-001: Automated publishing and reaction verification

Automated suites MUST cover the FEAT-012 NFR-04 allocation:

- publishing without approval, editing with current and stale revisions, concurrent edits, and withdrawal with retained data;
- feed and comment order, paging without repeats or gaps, and empty results;
- likes, repeated likes, unlikes, concurrent likes and counts;
- adding, listing and deleting comments, and repeated deletion;
- retry-safe creation with matching, concurrent and conflicting request keys;
- every content rule in BR-006 and BR-007, including the length boundaries and unsupported rich-text content;
- not-found results for unknown, withdrawn and suspended-author posts;
- hiding and restoring content and counts across suspension and reactivation;
- denial for signed-out writes, pending and suspended accounts, business accounts and administrators publishing, non-authors editing, withdrawing or deleting, and requests naming another account;
- signed-out reads without viewer state.

Unit and contract suites MUST run without external network calls.

- **Source/Need:** PRD NFR-04 and the FEAT-012 quality allocation, Test Strategy TS-02, TS-03, TS-07, TS-09, TS-13, TS-14 and TS-15.
- **Assessment Basis:** Run persistence and concurrency tests against disposable PostgreSQL 18. Run in-process HTTP contract tests for documented successes and RFC 9457 rejections. Run TS-14 visibility cases with isolated identities that are suspended and reactivated through FEAT-010 operations. Validate the OpenAPI definition. Run component tests with controlled API responses for empty, error, rejected-content and signed-out states.

### NFR-002: Accessible, localized feed and editor

The feed, post view, rich-text editor, like control and comment form MUST meet the applicable WCAG 2.2 AA criteria and the Global UI Design checks in Vietnamese and English and in both themes. The like control MUST expose its pressed state and the like count to assistive technology. The editor and comment form MUST be operable by keyboard, and validation feedback MUST be announced without moving focus.

- **Source/Need:** Test Strategy TS-08 and [Global UI Design](../../blueprint/ui-design/README.md#accessibility-and-verification).
- **Assessment Basis:** Run automated Chromium and axe checks at the widths, zoom and preferences listed in the Test Strategy. Check keyboard and screen-reader use manually for publishing, editing, liking, commenting and deleting a comment.

### NFR-003: Safe content and cache behavior

Moment and comment content MUST NOT run script, load embedded resources or change page behavior when rendered. Post, feed and comment responses MUST be excluded from shared caches, so that withdrawal, deletion, suspension and reactivation take effect under BR-005. PRD NFR-08 applies unchanged to logs and traces of FEAT-012 operations.

- **Source/Need:** Security Convention on rich text, HTTP Interface Conventions under Errors and Progress, PRD NFR-08 and CON-03, and BR-005.
- **Assessment Basis:** Run contract and component tests that submit script, event-handler, embedded-resource and `javascript:` link payloads and check rejection or inert rendering. Inspect response cache headers in contract tests. Inspect retained logs and traces from the TS-03 suite for personal fields.

### NFR-004: Real-boundary acceptance before exposure

Before public exposure, the release candidate MUST demonstrate the moment part of UJ-07 through the browser and HTTP API in an authorized isolated environment:

1. A member publishes, edits and withdraws a moment.
2. Another member and a business account like and comment, and the commenter deletes a comment.
3. A signed-out traveler reads the feed and is offered sign-in on like.
4. An author's content disappears on suspension and returns on reactivation through FEAT-010.

The demonstration MUST use PostgreSQL and real sessions from FEAT-001. Component tests may use controlled API responses, but they do not count as real-boundary evidence.

Display of promotions through the shared feed and interactions is a planned integration that FEAT-016 acceptance verifies. It has not been demonstrated. Before release authorization, unfinished behavior MUST stay confined to isolated development, CI or authorized release verification environments.

- **Source/Need:** Test Strategy TS-06, TS-10 and TS-15, PRD SC-05.
- **Assessment Basis:** Record the deployed revision, environment and journey outcomes. Note which handoffs used real services: browser, API, PostgreSQL and sessions. Exercise the same operations directly over HTTP with Postman CLI (TS-15).

## 8. Technical Constraints

- **Ownership and persistence:** Implement the operations in the backend `publishing` capability using `posts`, `post_revisions`, `post_likes` and `post_comments`. Read account status and display fields through the narrow operations that Accounts and Access exposes. _(Source: Codebase Design under Capability Ownership, and Database Design under Posts and Moderation.)_
- **Data assessment:** The current Database Design has no comment deletion, no edit time separate from `visible_since`, no request keys for creation and no rule that hides suspended accounts' content. The data step MUST assess how to support BR-003, BR-005, BR-008 and BR-010, including under concurrent writes, and record the result in `data-impact.md`. _(Source: Database Design under Posts and Moderation, and Data Conventions.)_
- **Shared interaction target:** Likes, comments and the feed MUST operate on posts of any kind and decide eligibility from post visibility, not from the moment kind. FEAT-012 MUST NOT define when a promotion is visible. _(Source: Database Design `posts`, and FEAT-016's dependency on FEAT-012.)_
- **Rich text:** Edit moments with Tiptap React and StarterKit in the browser and load the editor only when needed. The backend MUST validate content against the supported schema before storage, and the browser MUST render it through the same schema. _(Source: Technology Stack under Post editing, Frontend and Security Conventions.)_
- **Planning separation:** Moment and comment content MUST NOT be supplied to Itinerary Planning or model inputs. _(Source: PRD CON-03.)_
- **Consumer contract:** Before consumers rely on them, document the feed, post, publish, edit, withdraw, like, unlike, comment list, add-comment and delete-comment operations in OpenAPI. Include public and protected access, request keys, expected revisions, pagination, cache behavior and RFC 9457 errors. _(Source: PRD FR-20 and HTTP Interface Conventions.)_

## 9. Acceptance Criteria

Times are local Ho Chi Minh City times. Lan and Minh are active members. "Saigon Bites" is an active business account. An is an active administrator.

```gherkin
Feature: Moment Posts and Reactions
  Members publish travel moments, and users like and comment on visible posts.

  @AC-001
  Scenario: Publish a moment without approval
    Given Minh published a moment at 2026-12-09 08:00
    When Lan publishes a moment reading "Bánh mì at dawn in District 1" at 2026-12-09 09:00
    Then the moment is visible immediately without approval
    And the feed shows Lan's moment first and Minh's moment second
    And Lan's moment shows Lan's display name, avatar and publication time 2026-12-09 09:00

  @AC-002
  Scenario: Page through the feed without repeats or gaps
    Given 25 visible moments exist
    And a reader has received the first page of 10 moments
    When Minh publishes a new moment
    And the reader requests the next two pages
    Then the reader receives the remaining 15 moments that existed before, newest first
    And no moment appears twice

  @AC-003
  Scenario: Read a single post with its counts
    Given Lan's moment has 3 likes and 2 comments
    When a reader opens Lan's moment
    Then the reader sees its content, author, publication time, 3 likes and 2 comments

  @AC-004
  Scenario: Show the viewer's own state
    Given Minh likes Lan's moment
    And Minh wrote one of its comments
    When Minh opens Lan's moment
    Then the moment shows that Minh likes it and that Minh cannot edit or withdraw it
    And only Minh's comment shows that Minh can delete it

  @AC-005
  Scenario: Like and unlike a post
    Given Lan's moment has 2 likes and Minh does not like it
    When Minh likes the moment
    Then the moment has 3 likes and shows that Minh likes it
    When Minh unlikes the moment
    Then the moment has 2 likes and shows that Minh does not like it

  @AC-006
  Scenario: Comment on a post and list comments oldest first
    Given Lan's moment has a comment from Saigon Bites at 2026-12-09 10:00
    When Minh comments "Which stall was this?" at 2026-12-09 10:30
    Then the moment's comments list Saigon Bites' comment first and Minh's comment second
    And the moment has 2 comments

  @AC-007
  Scenario: Delete one's own comment
    Given Minh commented on Lan's moment, which has 2 comments
    When Minh deletes the comment
    Then the comment is no longer listed
    And the moment has 1 comment
    When Minh deletes the same comment again
    Then the request succeeds and nothing changes

  @AC-008
  Scenario: Return empty results
    Given no visible posts exist
    When a reader opens the feed
    Then the feed shows an empty state and no error is reported
    When Lan publishes a moment and a reader opens its comments
    Then the comments show an empty state and no error is reported

  @AC-009
  Scenario Outline: Reject invalid input
    When Lan sends <input>
    Then the request is rejected with a problem identifying "<field>"
    And no post, like or comment is created or changed
    And the browser keeps the entered content

    Examples:
      | input                                                        | field        |
      | a moment whose text has 0 characters                         | content      |
      | a moment containing only spaces and line breaks              | content      |
      | a moment whose text has 5,001 characters                     | content      |
      | a moment containing an image node                            | content      |
      | a moment with a link to "javascript:alert(1)"                | content      |
      | a comment whose text has 1,001 characters after trimming     | text         |
      | a comment containing only spaces                             | text         |
      | a moment without a request key                               | request key  |
      | a feed request with page size 0                              | page size    |
      | a comment list request with a malformed continuation         | continuation |

  @AC-010
  Scenario Outline: Accept content at the length limits
    When Lan publishes a moment whose text has <moment> characters
    And Minh comments on it with text of <comment> characters surrounded by spaces
    Then both are accepted
    And the comment is stored without the surrounding spaces

    Examples:
      | moment | comment |
      | 1      | 1       |
      | 5000   | 1000    |

  @AC-011
  Scenario: Treat unknown posts as not found
    When Minh likes, comments on or lists comments of a post that does not exist
    Then each request is rejected with a not-found problem
    And no like or comment is created

  @AC-012
  Scenario: Ask a signed-out traveler to sign in before liking
    Given the traveler is not signed in
    And the traveler is reading the feed
    When the traveler chooses to like Lan's moment
    Then the browser offers sign-in
    And the feed remains usable without signing in

  @AC-013
  Scenario: Show the feed in English with Vietnamese content as written
    Given Lan's moment reads "Cà phê sữa đá ở chợ Bến Thành"
    When a reader views the feed in English
    Then the controls and labels are in English
    And the moment reads "Cà phê sữa đá ở chợ Bến Thành"
    And its publication time is shown in Ho Chi Minh City time

  Rule: BR-001 Publishing authority

    @AC-014
    Scenario Outline: Deny publishing to accounts that are not active members
      Given the request comes from <requester>
      When it attempts to publish a moment
      Then the request is <rejection>
      And no moment is created

      Examples:
        | requester                                | rejection                                         |
        | a traveler without a session             | rejected as unauthenticated                       |
        | an expired session                       | rejected as unauthenticated                       |
        | a prior session of a suspended member    | denied as FEAT-001 defines for suspended accounts |
        | a session of Saigon Bites                | rejected as forbidden                             |
        | a session of An                          | rejected as forbidden                             |

    @AC-015
    Scenario: Refuse editing or withdrawing another member's moment
      Given Lan published a moment
      When Minh tries to edit it and to withdraw it, naming Lan as the author
      And An tries to withdraw it
      Then each request is rejected as forbidden
      And Lan's moment is unchanged and visible

  Rule: BR-002 Public reading

    @AC-016
    Scenario: Read the feed without a session
      Given Lan's moment has 2 likes and 1 comment
      When a traveler without a session opens the feed and the moment's comments
      Then the traveler sees the moment, 2 likes and the comment
      And no response states whether the viewer likes the moment or can change it

    @AC-017
    Scenario: Serve a read with a suspended account's session as signed out
      Given Minh likes Lan's moment
      And Minh's account has been suspended
      When a read of the feed presents Minh's prior session
      Then the feed is returned without viewer-specific state

  Rule: BR-003 Interaction authority

    @AC-018
    Scenario Outline: Let every active account like and comment
      Given the request comes from a session of <account>
      When it likes Lan's moment and comments "Looks great"
      Then both are accepted

      Examples:
        | account       |
        | Minh          |
        | Saigon Bites  |
        | An            |
        | Lan           |

    @AC-019
    Scenario: Refuse deleting another account's comment
      Given Minh commented on Lan's moment
      When Lan, as the post author, tries to delete Minh's comment
      And An tries to delete Minh's comment
      Then each request is rejected as forbidden
      And Minh's comment is still listed

    @AC-020
    Scenario: Refuse interactions without a valid active session
      Given the traveler has no session
      When the traveler sends a like and a comment for Lan's moment directly
      Then each request is rejected as unauthenticated
      And the moment's likes and comments are unchanged

  Rule: BR-004 Visibility of posts and interactions

    @AC-021
    Scenario: Withdraw a moment and keep its data hidden
      Given Lan's moment has 3 likes and 2 comments
      When Lan withdraws the moment
      Then the moment no longer appears in the feed
      And opening it, listing its comments, liking it or commenting on it returns a not-found problem
      And Lan's own request to open it returns a not-found problem
      When Lan withdraws the moment again
      Then the request succeeds and nothing changes

    @AC-022
    Scenario: Refuse editing a withdrawn moment
      Given Lan withdrew Lan's moment
      When Lan edits it
      Then the request is rejected with a not-found problem

  Rule: BR-005 Suspended accounts

    @AC-023
    Scenario: Hide a suspended author's moment and restore it after reactivation
      Given Lan's moment has 2 likes and 1 comment
      When An suspends Lan's account through FEAT-010
      Then Lan's moment no longer appears in the feed
      And opening it returns a not-found problem
      When An reactivates Lan's account
      Then Lan's moment appears again with 2 likes and 1 comment

    @AC-024
    Scenario: Hide a suspended account's likes and comments from counts
      Given Lan's moment has likes from Minh and Saigon Bites
      And Minh and Saigon Bites each commented on it
      When An suspends Minh's account
      Then the moment shows 1 like and 1 comment
      And Minh's comment is not listed
      When An reactivates Minh's account
      Then the moment shows 2 likes and 2 comments, including Minh's comment

  Rule: BR-006 Moment content

    @AC-025
    Scenario: Publish supported rich text as submitted
      Given Lan's moment contains a heading, a bold phrase, a bulleted list and a link to "https://example.com/food"
      When Lan publishes it
      Then readers see the heading, bold phrase, list and link as submitted

  Rule: BR-007 Comment content

    @AC-026
    Scenario: Show comment markup as inert text
      Given Minh comments "<script>alert(1)</script>" on Lan's moment
      When a reader lists the moment's comments
      Then the comment reads "<script>alert(1)</script>" as text
      And no script runs

  Rule: BR-008 Moment editing

    @AC-027
    Scenario: Edit a moment and keep its position and interactions
      Given Lan published a moment at 2026-12-09 09:00 that has 3 likes and 2 comments
      And Minh published a moment at 2026-12-09 10:00
      When Lan edits the moment's text at 2026-12-09 11:00, naming its current revision
      Then the moment shows the new text and is marked as edited at 2026-12-09 11:00
      And its publication time is still 2026-12-09 09:00
      And the feed still shows Minh's moment before Lan's
      And Lan's moment still has 3 likes and 2 comments

    @AC-028
    Scenario: Reject an edit based on an earlier revision
      Given Lan opened Lan's moment at revision 1 in two browser tabs
      And Lan saved an edit from the first tab, creating revision 2
      When Lan saves an edit from the second tab naming revision 1
      Then the request is rejected with a conflict problem
      And the moment still shows revision 2

  Rule: BR-009 One like per account

    @AC-029
    Scenario: Keep a single like on repeated and concurrent likes
      Given Lan's moment has 0 likes
      When two like requests from Minh arrive at the same time
      And Minh sends another like later
      Then the moment has 1 like
      When Saigon Bites unlikes the moment without having liked it
      Then the request succeeds and the moment still has 1 like

  Rule: BR-010 Retry-safe creation

    @AC-030
    Scenario: Return the original moment when publishing is retried
      Given Lan published a moment with request key "k-1"
      When Lan's retry with request key "k-1" and the same content arrives
      Then the response returns the original moment
      And the feed contains that moment once

    @AC-031
    Scenario: Create one comment for concurrent retries
      When two requests from Minh to comment "Which stall was this?" with request key "c-7" arrive at the same time
      Then both responses return the same comment
      And Lan's moment lists the comment once

    @AC-032
    Scenario: Reject reusing a request key with different content
      Given Lan published a moment with request key "k-1"
      When Lan publishes different content with request key "k-1"
      Then the request is rejected with a problem identifying "request key"
      And no new moment is created
```

### Coverage

| Acceptance ID  | Covers                                                       | Observable Outcome                                                                                  |
| -------------- | ------------------------------------------------------------ | --------------------------------------------------------------------------------------------------- |
| AC-001         | FR-001, FR-002, Moment None → Published                      | A moment is visible immediately and leads the feed with its author and time.                        |
| AC-002         | FR-002                                                       | Feed paging neither repeats nor skips posts.                                                        |
| AC-003         | FR-003                                                       | A single post shows its content, author, time and counts.                                           |
| AC-004         | FR-004                                                       | Viewers see their own like state and edit or delete permissions.                                    |
| AC-005         | FR-007, Like Not liked ↔ Liked rows                          | Likes and unlikes change the count and the viewer's like state.                                     |
| AC-006         | FR-008, FR-009, Comment None → Visible                       | A comment is added and listed oldest first, and the count increases.                                |
| AC-007         | FR-010, Comment Visible → Deleted and Deleted → Deleted      | A deleted comment leaves the list and count, and repeated deletion succeeds.                        |
| AC-008         | FR-002, FR-009                                               | An empty feed and empty comments return empty results.                                              |
| AC-009         | FR-012, BR-006, BR-007, BR-010, invalid-content rows         | Invalid content, missing request keys and invalid paging are rejected with no change.               |
| AC-010         | BR-006, BR-007, FR-001, FR-008                               | Content at the length boundaries is accepted, and comment whitespace is trimmed.                    |
| AC-011         | FR-013                                                       | Interactions with unknown posts return not found.                                                   |
| AC-012         | FR-015                                                       | Signed-out travelers are offered sign-in, and the feed stays usable.                                |
| AC-013         | FR-016                                                       | The interface is localized while user content is shown as written in local time.                    |
| AC-014, AC-015 | BR-001, FR-014                                               | Only active members publish, and only the author edits or withdraws.                                |
| AC-016, AC-017 | BR-002, FR-004                                               | Reads work without a session and omit viewer state for signed-out and suspended sessions.           |
| AC-018–AC-020  | BR-003, FR-007, FR-008, FR-014, Comment forbidden-delete row | Every active account interacts, only comment authors delete, and sessionless writes are refused.    |
| AC-021, AC-022 | BR-004, FR-006, FR-013, Moment Withdraw and Withdrawn rows   | A withdrawn moment and its interactions are hidden from everyone and cannot be edited.              |
| AC-023, AC-024 | BR-005, FR-011                                               | Suspension hides an account's posts, likes and comments, and reactivation restores them.            |
| AC-025         | BR-006, FR-001                                               | Supported rich text is shown as submitted.                                                          |
| AC-026         | BR-007, FR-009                                               | Comment markup is shown as inert text and no script runs.                                           |
| AC-027, AC-028 | BR-008, FR-005, Moment Edit rows                             | Edits keep position and interactions, and stale edits are rejected as conflicts.                    |
| AC-029         | BR-009, FR-007, Like repeat rows                             | Repeated and concurrent likes keep one like, and an unneeded unlike changes nothing.                |
| AC-030–AC-032  | BR-010, FR-001, FR-008, Moment and Comment retry rows        | Retries return the original moment or comment, and reused keys with different content are rejected. |

## 10. References

| Artifact / Section                                                                                                                                                                  | Role                                                                                        |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------- |
| [FEAT-012 feature record](feature.agenix.json) and [PRD Social and Administrative Controls](../../PRD.md#social-and-administrative-controls)                                        | Scope, pinned source revisions, PRD FR-18, FR-20 and FR-22.                                 |
| [PRD User Journeys](../../PRD.md#4-user-journeys) and [Scope](../../PRD.md#3-scope)                                                                                                 | UJ-07 and the exclusion of personalized feeds, private messages and chat.                   |
| [PRD Agent and Data Constraints](../../PRD.md#6-agent-and-data-constraints) and [Verification and Operations](../../PRD.md#7-verification-and-operations)                           | CON-03 planning separation, the NFR-04 allocation and NFR-08 log privacy.                   |
| [Domain Model Community Publishing](../../blueprint/domain-model.md#9-community-publishing) and [Context Map](../../blueprint/domain-model.md#3-context-map)                        | Moment post terms and Community Publishing decision ownership.                              |
| [System Design](../../blueprint/system-design.md)                                                                                                                                   | Community Publishing responsibilities and safe rich-text handling.                          |
| [Database Design Posts and Moderation](../../blueprint/database-design.md#posts-and-moderation) and [Initial Access Paths](../../blueprint/database-design.md#initial-access-paths) | Post, revision, like and comment storage, visibility constraint and feed ordering.          |
| [Technology Stack](../../blueprint/tech-stack.md)                                                                                                                                   | Tiptap React and StarterKit for post editing and backend schema validation.                 |
| [FEAT-001 spec](../FEAT-001/spec.md)                                                                                                                                                | Sessions, roles and BR-006 account eligibility.                                             |
| [FEAT-010 spec](../FEAT-010/spec.md)                                                                                                                                                | Account suspension and reactivation that drive BR-005.                                      |
| [FEAT-016 feature record](../FEAT-016/feature.agenix.json) and [FEAT-015 feature record](../FEAT-015/feature.agenix.json)                                                           | Promotional posts on the shared interaction target, and member blocks and reports.          |
| [Codebase Design](../../blueprint/codebase-design.md)                                                                                                                               | `publishing` capability ownership.                                                          |
| [HTTP Interface Conventions](../../blueprint/conventions/interfaces.convention.md#rules) and [Security Convention](../../blueprint/conventions/security.convention.md)              | Pagination, retries, revision-checked writes, cache behavior, RFC 9457 and rich-text input. |
| [Global UI Design](../../blueprint/ui-design/README.md) and [Test Strategy](../../blueprint/test-strategy.md)                                                                       | Localization, accessibility checks and verification boundaries.                             |
