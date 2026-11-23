# TripMind — Database Design

## Design Summary

| Property                           | Value                                                                                                                                                                                                                                      |
| ---------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| System / Feature                   | TripMind                                                                                                                                                                                                                                   |
| Scope                              | Accounts, checked HCMC data, place activity, groups, planning, feedback, community, matching and durable execution. External model, weather, holiday, email, object bytes, telemetry and evaluation artifacts retain their own boundaries. |
| DBMS / Version                     | PostgreSQL on Neon.                                                                                                                                                                                                                        |
| Required Extensions / Capabilities | Core PostgreSQL composite keys, row locks, partial and GIN indexes, stored generated tsvector, UTF-8 and transactional writes. No extension required.                                                                                      |

### Design Intent

Keep versioned checked facts separate from member observations and current product state. Use stable place and option identities for bookmarks and history, immutable release facts for replay, and immutable saved editions for UI history and precise stop provenance. Keep confirmation waits outside worker leases. Minimal run evidence is retained for report investigation; the retention period is not specified.

## Access Patterns

| ID    | Operation                                          | Mode | Tables                                                                                                | Predicate / Order                                                                          | Result / Consistency / Atomicity                                                                                                          |
| ----- | -------------------------------------------------- | ---- | ----------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------- |
| AP-01 | Sign in, manage invitations and find accounts      | R/W  | accounts, external_identities, refresh_families, refresh_tokens, business_invitations                 | Canonical email or provider subject; admin filter role/status and page by creation/id      | Unique email on registration, explicit provider linking, single-use activation and current account eligibility on every protected request |
| AP-02 | Search, filter and inspect checked places          | R    | dataset_current_pointers, place_facts, release_locations, weekly_periods, place_photos, option_facts  | Release, type, district, price band, weekday/minute; rank or name plus ID                  | One release per result and cursor; details include coordinates, attribution, opening breaks and options                                   |
| AP-03 | List bookmarks, visits and ratings                 | R/W  | want_to_go_entries, check_ins, place_reviews                                                          | Owner or place and descending time/id                                                      | Private map joins stable places to current or historical facts; review aggregate uses eligible review rows                                |
| AP-04 | Manage groups and determine budgets                | R/W  | travel_groups, group_memberships, group_invitations                                                   | Organizer/member, active membership, budget revision                                       | Self-only cap edits; shared plan returns live budget status from saved amounts                                                            |
| AP-05 | Start and resume private planning                  | R/W  | plans, plan_revisions, plan_days, plan_participants, agent_runs, daily_quotas, idempotency_outcomes   | Creator, plan, run and scoped request key                                                  | Default participant set, persisted inputs and atomic quota admission                                                                      |
| AP-06 | Propose, confirm, generate, repair and recover     | R/W  | candidates, candidate_scores, candidate_frames, agent_runs, run_checkpoints, run_steps, checked facts | Run/proposal revision, stage and lease; lookup directed matrix and each exact release fact | Persist confirmation, consumed limits and resumable results; warnings are visible only to draft owner                                     |
| AP-07 | Save, list and edit accepted itineraries           | R/W  | plans, plan_revisions, plan_days, plan_stops, stop_selections, plan_participants, acceptance_evidence | Current published revision, owner/group, day/position, stable cursor                       | Atomic publication or conflict; expose estimated spend, editable stops, evidence and disclosures                                          |
| AP-08 | Report a stop and investigate                      | R/W  | stop_reports, plan_stops, agent_runs, run_steps                                                       | Authorized plan and exact stop; report time/id                                             | Historical stop and optional trusted run, separate from checked facts                                                                     |
| AP-09 | Browse, interact with and moderate posts           | R/W  | posts, post_revisions, post_moderation_events, post_likes, post_comments                              | Visible revision, feed order; owner/admin queue; comments by creation/id                   | Counts and viewer-like flag from source rows; approval binds exact content                                                                |
| AP-10 | Show companion results and enforce safety controls | R/W  | matching_consents, member_interests, member_blocks, companion_reports, accounts                       | Eligible pair, current consent and blocks in both directions                               | Score on request and recheck before return; only authorized public display fields                                                         |
| AP-11 | Measure planning and investigate production        | R/W  | planning_events, agent_runs, run_steps                                                                | Plan/run and stable event order                                                            | Compare starts and valid Saves, edits and violations; operational aggregates emitted to Grafana                                           |

## Business Rules

| ID    | Rule                                                                                                                                                                                                                      | Enforcement                                                                                                                                                                                                                                                                           | Source                                   |
| ----- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------- |
| BR-01 | An account has one product role. Group organizer, traveler and participant are contextual responsibilities.                                                                                                               | Account role check and service authorization. Suspension revokes refresh families and blocks subsequent protected actions.                                                                                                                                                            | Proposal §§5, 9; FR-01, FR-20–22         |
| BR-02 | Only admins provision business accounts. Activation requires an unexpired, unconsumed invitation and a user-selected password.                                                                                            | Lock account and invitation, compare digest and expiry, consume and set credential in one transaction.                                                                                                                                                                                | FR-21, CON-06                            |
| BR-03 | Checked releases are immutable after publication. Search and execution resolve facts within one release.                                                                                                                  | Composite FKs and controlled publication transaction. Published facts are read-only to runtime.                                                                                                                                                                                       | Proposal §7; ADR-0004                    |
| BR-04 | A rating requires a check-in by the same member at the same place.                                                                                                                                                        | Composite visit FK and stars check. A unique (member_id, place_id) constraint permits one editable review per member and place.                                                                                                                                                       | Proposal §5; FR-03                       |
| BR-05 | Only the member changes their own cap. Group planning requires a total and a nonempty subset of active members.                                                                                                           | Authorized transaction against current group state. Bump budget revision on applicable membership or limit changes.                                                                                                                                                                   | FR-04, FR-05, FR-12                      |
| BR-06 | Deterministic spend uses checked prices, quantities and admission once per traveler per stop. An admission-covering ticket replaces default admission. Lowest selected non-null cap applies to all selected participants. | Shared backend calculator and acceptance check. Stop selection FKs enforce same place/release and participant.                                                                                                                                                                        | Proposal §2; FR-05, FR-12                |
| BR-07 | Candidate confirmation applies to the current proposal. Generation includes pins and excludes removals. Manual draft edits may override those choices.                                                                    | Conditional run transition and generation validation. Original input changes require a fresh run and confirmation.                                                                                                                                                                    | FR-06–10                                 |
| BR-08 | Limits are 12 counted tool calls, 90 seconds active processing and two repairs.                                                                                                                                           | Reserve before dispatch in durable state, bounded deadline, fenced transitions and safe accounting on unknown outcomes. Waiting for confirmation adds no active time.                                                                                                                 | FR-09; ADR-0001, ADR-0002, ADR-0006      |
| BR-09 | Only the creator reads an unsaved draft. Valid explicit Save publishes one revision. Shared edits require group authorization and the current published revision.                                                         | Service checks and transactional compare-and-publish with idempotency.                                                                                                                                                                                                                | FR-14–16, FR-20; ADR-0003                |
| BR-10 | Accept only places/items in current release, continuous opening periods, adequate travel and applicable weather and holiday evidence.                                                                                     | Shared validator with verified release, budget, evidence freshness and edit base at commit. Unknown holiday hours use weekly hours with disclosure; unknown calendar coverage or unusable required forecast blocks acceptance. Outdoor rain above 60% blocks within forecast horizon. | FR-11, FR-13; ADR-0004                   |
| BR-11 | A stop report is an observation tied to the exact stop and inherited run provenance.                                                                                                                                      | FK and trusted access check on write/read.                                                                                                                                                                                                                                            | FR-17                                    |
| BR-12 | New or edited promotions stay hidden pending approval. Removal retains history.                                                                                                                                           | Lock post, compare reviewed revision, record transition and change visibility atomically. Feed and interactions require current visibility.                                                                                                                                           | FR-18; CON-03                            |
| BR-13 | Matching requires active consent and no blocks in either direction at scoring and display.                                                                                                                                | Backend checks before dispatch and again before response. Never export private profiles directly to other members.                                                                                                                                                                    | FR-19, FR-20                             |
| BR-14 | Run and Save replay reuse the same outcome for identical input.                                                                                                                                                           | Scoped unique key and stored request digest. Different input with same key fails.                                                                                                                                                                                                     | FR-15                                    |
| BR-15 | Candidate search requires checked opening hours, admission price and applicable priced options. A candidate proposal contains 8–12 places with a fit score and checked-data rationale for each participant.               | Backend checks completeness and validates proposal structure and coverage before presenting it. It does not apply an additional item-count filter.                                                                                                                                    | Proposal §§2, 7; FR-06                   |
| BR-16 | Agent tools use only authenticated actor context. Model output passes schema validation before domain validation. Promotional content is excluded from planning.                                                          | Tool gateway derives identity and authorizes each call. The backend validates schemas, filters planning inputs and applies domain rules.                                                                                                                                              | Proposal §§2, 4; FR-06, FR-08; CON-01–03 |
| BR-17 | Agent admission consumes one daily quota slot atomically, with idempotent retries and resumes using the same run.                                                                                                         | Lock quota scope and persist admission with the run and replay key. Use the configured limits and Ho Chi Minh City calendar day from ADR-0006.                                                                                                                                        | FR-15; ADR-0006                          |
| BR-18 | Users can view, like or comment only on a post visible to them. A moment can be published without moderation; a business promotion requires approval of its current revision.                                             | Service checks current visibility and author role on each action. Post and moderation updates are transactional.                                                                                                                                                                      | FR-18, FR-20                             |
| BR-19 | Canonical email identifies at most one account. Registration rejects an existing email. An existing account owner must authenticate before linking Google.                                                                | Enforce canonical email and provider subject uniqueness. Verify the provider identity and email; do not automatically merge accounts. Return responses consistent with the account-enumeration policy.                                                                                | FR-01, FR-20                             |

Evaluation consumes its supplied dataset and weather in isolated state, and exports actual tool calls in the required format. Operational metrics and traces remain in Grafana; AP-11 captures the durable facts required for execution recovery and product comparison.

## Entity Model

The diagram summarizes the main relationships. The relationships and tables below define optionality, release-scoped keys and enforcement. Table names use plural `snake_case`; column names use singular `snake_case`. Constraint names are scoped to their owning table.

```mermaid
erDiagram
    accounts ||--o{ external_identities : links
    accounts ||--o{ refresh_families : owns
    refresh_families ||--o{ refresh_tokens : rotates
    accounts ||--o{ group_memberships : joins
    travel_groups ||--o{ group_memberships : includes
    dataset_releases ||--o{ place_facts : contains
    places ||--o{ place_facts : versions
    place_facts ||--o{ option_facts : offers
    place_facts ||--o{ weekly_periods : opens
    accounts ||--o{ check_ins : records
    check_ins ||--o{ place_reviews : supports
    travel_groups o|--o{ plans : owns
    accounts ||--o{ plans : creates
    plans ||--o{ plan_revisions : versions
    plan_revisions ||--o{ plan_stops : contains
    plan_revisions ||--o{ plan_participants : includes
    plans ||--o{ agent_runs : runs
    agent_runs ||--o{ candidates : proposes
    plan_stops ||--o{ stop_selections : selects
    plan_stops ||--o{ stop_reports : receives
    accounts ||--o{ posts : authors
    posts ||--o{ post_revisions : versions
    post_revisions ||--o{ post_moderation_events : reviews
    posts ||--o{ post_comments : receives
```

## Relationships

| Relationship                                                                  | Cardinality / Optionality                                            | Ownership                     | Relational Mapping / Delete Rule                                                                                      |
| ----------------------------------------------------------------------------- | -------------------------------------------------------------------- | ----------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| external_identities → accounts via account_id                                 | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (account_id) → accounts(id). NO ACTION.                                                                               |
| refresh_families → accounts via account_id                                    | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (account_id) → accounts(id). NO ACTION.                                                                               |
| refresh_tokens → refresh_families via family_id                               | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (family_id) → refresh_families(id). NO ACTION.                                                                        |
| business_invitations → accounts via account_id                                | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (account_id) → accounts(id). NO ACTION.                                                                               |
| business_invitations → accounts via admin_id                                  | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (admin_id) → accounts(id). NO ACTION.                                                                                 |
| member_interests → accounts via member_id                                     | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (member_id) → accounts(id). NO ACTION.                                                                                |
| member_interests → interests via interest_id                                  | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (interest_id) → interests(id). NO ACTION.                                                                             |
| dataset_current_pointers → dataset_releases via release_id                    | 1 release per pointer; at most 1 pointer overall.                    | Singleton pointer             | (release_id) → dataset_releases(id). NO ACTION.                                                                       |
| release_locations → dataset_releases via release_id                           | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id) → dataset_releases(id). NO ACTION.                                                                       |
| place_facts → release_locations via release_id,place_id                       | 1 parent per child. 0..1 children per parent.                        | Dependent                     | (release_id,place_id) → release_locations(release_id,location_id). NO ACTION.                                         |
| place_facts → places via place_id                                             | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (place_id) → places(id). NO ACTION.                                                                                   |
| place_photos → place_facts via release_id,place_id                            | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id,place_id) → place_facts(release_id,place_id). NO ACTION.                                                  |
| weekly_periods → place_facts via release_id,place_id                          | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id,place_id) → place_facts(release_id,place_id). NO ACTION.                                                  |
| holiday_hours → place_facts via release_id,place_id                           | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id,place_id) → place_facts(release_id,place_id). NO ACTION.                                                  |
| holiday_periods → holiday_hours via release_id,place_id,local_date            | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id,place_id,local_date) → holiday_hours(release_id,place_id,local_date). NO ACTION.                          |
| option_facts → place_facts via release_id,place_id                            | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id,place_id) → place_facts(release_id,place_id). NO ACTION.                                                  |
| travel_durations → release_locations via release_id,origin_id                 | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id,origin_id) → release_locations(release_id,location_id). NO ACTION.                                        |
| travel_durations → release_locations via release_id,destination_id            | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id,destination_id) → release_locations(release_id,location_id). NO ACTION.                                   |
| want_to_go_entries → accounts via member_id                                   | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (member_id) → accounts(id). NO ACTION.                                                                                |
| want_to_go_entries → places via place_id                                      | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (place_id) → places(id). NO ACTION.                                                                                   |
| check_ins → accounts via member_id                                            | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (member_id) → accounts(id). NO ACTION.                                                                                |
| check_ins → places via place_id                                               | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (place_id) → places(id). NO ACTION.                                                                                   |
| place_reviews → check_ins via check_in_id,member_id,place_id                  | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (check_in_id,member_id,place_id) → check_ins(id,member_id,place_id). NO ACTION.                                       |
| travel_groups → accounts via organizer_id                                     | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (organizer_id) → accounts(id). NO ACTION.                                                                             |
| group_memberships → travel_groups via group_id                                | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (group_id) → travel_groups(id). NO ACTION.                                                                            |
| group_memberships → accounts via member_id                                    | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (member_id) → accounts(id). NO ACTION.                                                                                |
| group_invitations → travel_groups via group_id                                | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (group_id) → travel_groups(id). NO ACTION.                                                                            |
| group_invitations → accounts via issued_by                                    | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (issued_by) → accounts(id). NO ACTION.                                                                                |
| plans → plan_revisions via id,published_revision                              | 0..1 published revision per plan; 0..1 plan points to each revision. | Current publication pointer   | (id,published_revision) → plan_revisions(plan_id,revision). NO ACTION.                                                |
| plans → accounts via creator_id                                               | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (creator_id) → accounts(id). NO ACTION.                                                                               |
| plans → travel_groups via group_id                                            | 0..1 parent per child. 0..many children per parent.                  | Referenced by child           | (group_id) → travel_groups(id). NO ACTION.                                                                            |
| plans → plan_revisions via id,draft_revision                                  | 0..1 draft per plan. 0..1 owning plan per draft.                     | Current private draft pointer | (id,draft_revision) → plan_revisions(plan_id,revision). Deferred NO ACTION.                                           |
| plan_revisions → release_locations via release_id,origin_id                   | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id,origin_id) → release_locations(release_id,location_id). NO ACTION.                                        |
| plan_revisions → plans via plan_id                                            | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (plan_id) → plans(id). NO ACTION.                                                                                     |
| plan_revisions → dataset_releases via release_id                              | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id) → dataset_releases(id). NO ACTION.                                                                       |
| plan_revisions → accounts via created_by                                      | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (created_by) → accounts(id). NO ACTION.                                                                               |
| plan_days → plan_revisions via plan_id,revision                               | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (plan_id,revision) → plan_revisions(plan_id,revision). NO ACTION.                                                     |
| plan_participants → plan_revisions via plan_id,revision                       | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (plan_id,revision) → plan_revisions(plan_id,revision). NO ACTION.                                                     |
| plan_participants → accounts via member_id                                    | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (member_id) → accounts(id). NO ACTION.                                                                                |
| plan_stops → plan_days via plan_id,revision,local_date                        | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (plan_id,revision,local_date) → plan_days(plan_id,revision,local_date). NO ACTION.                                    |
| plan_stops → plan_revisions via plan_id,revision,release_id                   | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (plan_id,revision,release_id) → plan_revisions(plan_id,revision,release_id). NO ACTION.                               |
| plan_stops → place_facts via release_id,place_id                              | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id,place_id) → place_facts(release_id,place_id). NO ACTION.                                                  |
| plan_stops → agent_runs via origin_run_id,plan_id                             | 0..1 run per stop. 0..many stops per run.                            | Provenance in the same plan   | (origin_run_id,plan_id) → agent_runs(id,plan_id). NO ACTION.                                                          |
| stop_selections → plan_stops via plan_id,revision,stop_id,release_id,place_id | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (plan_id,revision,stop_id,release_id,place_id) → plan_stops(plan_id,revision,stop_id,release_id,place_id). NO ACTION. |
| stop_selections → plan_participants via plan_id,revision,member_id            | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (plan_id,revision,member_id) → plan_participants(plan_id,revision,member_id). NO ACTION.                              |
| stop_selections → option_facts via release_id,place_id,option_id              | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id,place_id,option_id) → option_facts(release_id,place_id,option_id). NO ACTION.                             |
| acceptance_evidence → plan_revisions via plan_id,revision                     | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (plan_id,revision) → plan_revisions(plan_id,revision). NO ACTION.                                                     |
| agent_runs → plan_revisions via plan_id,input_revision,release_id             | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (plan_id,input_revision,release_id) → plan_revisions(plan_id,revision,release_id). NO ACTION.                         |
| agent_runs → plans via plan_id                                                | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (plan_id) → plans(id). NO ACTION.                                                                                     |
| agent_runs → dataset_releases via release_id                                  | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id) → dataset_releases(id). NO ACTION.                                                                       |
| candidates → agent_runs via run_id,release_id                                 | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (run_id,release_id) → agent_runs(id,release_id). NO ACTION.                                                           |
| candidates → place_facts via release_id,place_id                              | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (release_id,place_id) → place_facts(release_id,place_id). NO ACTION.                                                  |
| candidate_scores → candidates via run_id,proposal_revision,place_id           | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (run_id,proposal_revision,place_id) → candidates(run_id,proposal_revision,place_id). NO ACTION.                       |
| candidate_scores → accounts via member_id                                     | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (member_id) → accounts(id). NO ACTION.                                                                                |
| candidate_frames → agent_runs via run_id                                      | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (run_id) → agent_runs(id). NO ACTION.                                                                                 |
| run_checkpoints → agent_runs via run_id                                       | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (run_id) → agent_runs(id). NO ACTION.                                                                                 |
| planning_events → plans via plan_id                                           | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (plan_id) → plans(id). NO ACTION.                                                                                     |
| planning_events → agent_runs via run_id                                       | 0..1 parent per child. 0..many children per parent.                  | Referenced by child           | (run_id) → agent_runs(id). NO ACTION.                                                                                 |
| run_steps → agent_runs via run_id                                             | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (run_id) → agent_runs(id). NO ACTION.                                                                                 |
| idempotency_outcomes → plan_revisions via plan_id,revision                    | 0..1 parent per child. 0..many children per parent.                  | Referenced by child           | (plan_id,revision) → plan_revisions(plan_id,revision). NO ACTION.                                                     |
| idempotency_outcomes → accounts via actor_id                                  | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (actor_id) → accounts(id). NO ACTION.                                                                                 |
| idempotency_outcomes → agent_runs via run_id                                  | 0..1 parent per child. 0..many children per parent.                  | Referenced by child           | (run_id) → agent_runs(id). NO ACTION.                                                                                 |
| idempotency_outcomes → plans via plan_id                                      | 0..1 parent per child. 0..many children per parent.                  | Referenced by child           | (plan_id) → plans(id). NO ACTION.                                                                                     |
| quota_policies → accounts via changed_by                                      | 0..1 parent per child. 0..many children per parent.                  | Referenced by child           | (changed_by) → accounts(id). NO ACTION.                                                                               |
| stop_reports → plan_stops via plan_id,revision,stop_id                        | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (plan_id,revision,stop_id) → plan_stops(plan_id,revision,stop_id). NO ACTION.                                         |
| stop_reports → accounts via reporter_id                                       | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (reporter_id) → accounts(id). NO ACTION.                                                                              |
| posts → post_revisions via id,current_revision                                | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (id,current_revision) → post_revisions(post_id,revision). NO ACTION.                                                  |
| posts → accounts via author_id                                                | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (author_id) → accounts(id). NO ACTION.                                                                                |
| post_revisions → posts via post_id                                            | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (post_id) → posts(id). NO ACTION.                                                                                     |
| post_moderation_events → post_revisions via post_id,revision                  | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (post_id,revision) → post_revisions(post_id,revision). NO ACTION.                                                     |
| post_moderation_events → accounts via actor_id                                | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (actor_id) → accounts(id). NO ACTION.                                                                                 |
| post_likes → posts via post_id                                                | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (post_id) → posts(id). NO ACTION.                                                                                     |
| post_likes → accounts via actor_id                                            | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (actor_id) → accounts(id). NO ACTION.                                                                                 |
| post_comments → posts via post_id                                             | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (post_id) → posts(id). NO ACTION.                                                                                     |
| post_comments → accounts via author_id                                        | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (author_id) → accounts(id). NO ACTION.                                                                                |
| matching_consents → accounts via member_id                                    | 1 parent per child. 0..1 children per parent.                        | Dependent                     | (member_id) → accounts(id). NO ACTION.                                                                                |
| member_blocks → accounts via blocker_id                                       | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (blocker_id) → accounts(id). NO ACTION.                                                                               |
| member_blocks → accounts via blocked_id                                       | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (blocked_id) → accounts(id). NO ACTION.                                                                               |
| companion_reports → accounts via reporter_id                                  | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (reporter_id) → accounts(id). NO ACTION.                                                                              |
| companion_reports → accounts via subject_id                                   | 1 parent per child. 0..many children per parent.                     | Referenced by child           | (subject_id) → accounts(id). NO ACTION.                                                                               |

## Tables

### trip.accounts

Account identity and access.

| Column            | Type        | Null     | Default / Generation | Constraint / Rule        | Meaning                                                                      |
| ----------------- | ----------- | -------- | -------------------- | ------------------------ | ---------------------------------------------------------------------------- |
| id                | uuid        | NOT NULL | —                    | PK                       | Stable identifier of this record                                             |
| role              | text        | NOT NULL | —                    | member/business/admin    | Product access role assigned to the account                                  |
| email             | text        | NOT NULL | —                    | Unique canonical         | Canonical email used for account identity                                    |
| display_name      | text        | NOT NULL | —                    | —                        | Name shown for the account                                                   |
| avatar_object_key | text        | NULL     | —                    | —                        | Object-storage key for the account avatar                                    |
| password_hash     | text        | NULL     | —                    | BR-02                    | Adaptive hash for local sign-in. Null for pending or provider-only accounts. |
| status            | text        | NOT NULL | —                    | pending/active/suspended | Current account eligibility state                                            |
| created_at        | timestamptz | NOT NULL | —                    | —                        | Time the record was created                                                  |

### trip.external_identities

Provider identity linked to a single account.

| Column     | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                             |
| ---------- | ----------- | -------- | -------------------- | ----------------- | --------------------------------------------------- |
| issuer     | text        | NOT NULL | —                    | Composite PK      | Verified external identity provider issuer          |
| subject    | text        | NOT NULL | —                    | Composite PK      | Stable subject identifier issued by the provider    |
| account_id | uuid        | NOT NULL | —                    | —                 | Account that owns or is associated with this record |
| linked_at  | timestamptz | NOT NULL | —                    | —                 | Time the provider identity was linked               |

#### Table-Level Constraints

| Constraint    | Definition               | References   | Rule |
| ------------- | ------------------------ | ------------ | ---- |
| fk_account_id | Foreign key (account_id) | accounts(id) | —    |

### trip.refresh_families

Revocation and rotation scope.

| Column     | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                                   |
| ---------- | ----------- | -------- | -------------------- | ----------------- | --------------------------------------------------------- |
| id         | uuid        | NOT NULL | —                    | PK                | Stable identifier of this record                          |
| account_id | uuid        | NOT NULL | —                    | —                 | Account that owns or is associated with this record       |
| created_at | timestamptz | NOT NULL | —                    | —                 | Time the record was created                               |
| expires_at | timestamptz | NOT NULL | —                    | —                 | Time after which this credential or invitation is invalid |
| revoked_at | timestamptz | NULL     | —                    | —                 | Time revocation took effect, if revoked                   |

#### Table-Level Constraints

| Constraint    | Definition               | References   | Rule |
| ------------- | ------------------------ | ------------ | ---- |
| fk_account_id | Foreign key (account_id) | accounts(id) | —    |

### trip.refresh_tokens

Rotated refresh JWT fingerprint.

| Column       | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                                   |
| ------------ | ----------- | -------- | -------------------- | ----------------- | --------------------------------------------------------- |
| jti          | uuid        | NOT NULL | —                    | PK                | Unique identifier of the refresh JWT                      |
| family_id    | uuid        | NOT NULL | —                    | —                 | Refresh-token family used for revocation                  |
| token_digest | bytea       | NOT NULL | —                    | Unique            | Digest used to verify the presented secret token          |
| issued_at    | timestamptz | NOT NULL | —                    | —                 | Time this credential or invitation was issued             |
| expires_at   | timestamptz | NOT NULL | —                    | —                 | Time after which this credential or invitation is invalid |
| consumed_at  | timestamptz | NULL     | —                    | —                 | Time this single-use credential was consumed              |

#### Table-Level Constraints

| Constraint   | Definition              | References           | Rule |
| ------------ | ----------------------- | -------------------- | ---- |
| fk_family_id | Foreign key (family_id) | refresh_families(id) | —    |

### trip.admin_bootstraps

Once-only admin initialization.

| Column       | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                            |
| ------------ | ----------- | -------- | -------------------- | ----------------- | -------------------------------------------------- |
| singleton    | boolean     | NOT NULL | —                    | PK true           | Fixed true value enforcing at most one row         |
| completed_at | timestamptz | NOT NULL | —                    | —                 | Time the initial administrator bootstrap completed |

### trip.business_invitations

Activation history.

| Column       | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                                   |
| ------------ | ----------- | -------- | -------------------- | ----------------- | --------------------------------------------------------- |
| id           | uuid        | NOT NULL | —                    | PK                | Stable identifier of this record                          |
| account_id   | uuid        | NOT NULL | —                    | —                 | Account that owns or is associated with this record       |
| admin_id     | uuid        | NOT NULL | —                    | —                 | Administrator who created the invitation                  |
| email        | text        | NOT NULL | —                    | —                 | Canonical email used for account identity                 |
| token_digest | bytea       | NOT NULL | —                    | Unique            | Digest used to verify the presented secret token          |
| expires_at   | timestamptz | NOT NULL | —                    | —                 | Time after which this credential or invitation is invalid |
| consumed_at  | timestamptz | NULL     | —                    | —                 | Time this single-use credential was consumed              |
| revoked_at   | timestamptz | NULL     | —                    | —                 | Time revocation took effect, if revoked                   |

#### Table-Level Constraints

| Constraint    | Definition               | References   | Rule |
| ------------- | ------------------------ | ------------ | ---- |
| fk_account_id | Foreign key (account_id) | accounts(id) | —    |
| fk_admin_id   | Foreign key (admin_id)   | accounts(id) | —    |

### trip.interests

Interest vocabulary.

| Column | Type | Null     | Default / Generation | Constraint / Rule | Meaning                          |
| ------ | ---- | -------- | -------------------- | ----------------- | -------------------------------- |
| id     | uuid | NOT NULL | —                    | PK                | Stable identifier of this record |
| label  | text | NOT NULL | —                    | Unique            | Human-readable interest label    |

### trip.member_interests

Private profile selections.

| Column      | Type | Null     | Default / Generation | Constraint / Rule | Meaning                            |
| ----------- | ---- | -------- | -------------------- | ----------------- | ---------------------------------- |
| member_id   | uuid | NOT NULL | —                    | Composite PK      | Member associated with this record |
| interest_id | uuid | NOT NULL | —                    | Composite PK      | Selected interest identity         |

#### Table-Level Constraints

| Constraint     | Definition                | References    | Rule |
| -------------- | ------------------------- | ------------- | ---- |
| fk_member_id   | Foreign key (member_id)   | accounts(id)  | —    |
| fk_interest_id | Foreign key (interest_id) | interests(id) | —    |

### trip.dataset_releases

Immutable checked publication.

| Column         | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                          |
| -------------- | ----------- | -------- | -------------------- | ----------------- | ------------------------------------------------ |
| id             | uuid        | NOT NULL | —                    | PK                | Stable identifier of this record                 |
| version        | text        | NOT NULL | —                    | Unique            | Stable identifier of the checked dataset release |
| content_digest | bytea       | NOT NULL | —                    | —                 | Digest of the imported checked data              |
| published_at   | timestamptz | NULL     | —                    | —                 | Time the checked release was published           |

### trip.dataset_current_pointers

Current checked release pointer.

| Column     | Type    | Null     | Default / Generation | Constraint / Rule | Meaning                                               |
| ---------- | ------- | -------- | -------------------- | ----------------- | ----------------------------------------------------- |
| singleton  | boolean | NOT NULL | —                    | PK true           | Fixed true value enforcing at most one row            |
| release_id | uuid    | NOT NULL | —                    | —                 | Immutable checked dataset release used by this record |

#### Table-Level Constraints

| Constraint    | Definition               | References           | Rule |
| ------------- | ------------------------ | -------------------- | ---- |
| fk_release_id | Foreign key (release_id) | dataset_releases(id) | —    |

### trip.places

Stable checked-place identity, referenced by member activity across dataset releases.

| Column | Type | Null     | Default / Generation | Constraint / Rule | Meaning                          |
| ------ | ---- | -------- | -------------------- | ----------------- | -------------------------------- |
| id     | text | NOT NULL | —                    | PK                | Stable identifier of this record |

### trip.release_locations

Release-scoped matrix endpoint, including checked places and supported starting points.

| Column      | Type    | Null     | Default / Generation | Constraint / Rule | Meaning                                                |
| ----------- | ------- | -------- | -------------------- | ----------------- | ------------------------------------------------------ |
| release_id  | uuid    | NOT NULL | —                    | Composite PK      | Immutable checked dataset release used by this record  |
| location_id | text    | NOT NULL | —                    | Composite PK      | Stable matrix endpoint identity                        |
| name        | text    | NOT NULL | —                    | —                 | Name shown to users                                    |
| latitude    | numeric | NOT NULL | —                    | —                 | Latitude of the location in decimal degrees            |
| longitude   | numeric | NOT NULL | —                    | —                 | Longitude of the location in decimal degrees           |
| can_start   | boolean | NOT NULL | —                    | —                 | Whether this location can be selected as a trip origin |

#### Table-Level Constraints

| Constraint    | Definition               | References           | Rule |
| ------------- | ------------------------ | -------------------- | ---- |
| fk_release_id | Foreign key (release_id) | dataset_releases(id) | —    |

### trip.place_facts

Checked place metadata and search.

| Column          | Type     | Null     | Default / Generation | Constraint / Rule | Meaning                                               |
| --------------- | -------- | -------- | -------------------- | ----------------- | ----------------------------------------------------- |
| release_id      | uuid     | NOT NULL | —                    | Composite PK      | Immutable checked dataset release used by this record |
| place_id        | text     | NOT NULL | —                    | Composite PK      | Stable identity of the referenced place               |
| name            | text     | NOT NULL | —                    | —                 | Name shown to users                                   |
| place_type      | text     | NOT NULL | —                    | —                 | Checked category used for discovery filters           |
| district        | text     | NOT NULL | —                    | —                 | District used for discovery filters                   |
| description     | text     | NOT NULL | —                    | —                 | Checked description shown on the place detail         |
| setting         | text     | NOT NULL | —                    | indoor/outdoor    | Whether the place is indoor or outdoor                |
| price_level     | text     | NOT NULL | —                    | —                 | Checked price band used for discovery filtering       |
| admission_vnd   | bigint   | NULL     | —                    | ≥ 0               | Checked base admission price in VND, if known         |
| source          | text     | NOT NULL | —                    | —                 | Source of the checked fact                            |
| checked_on      | date     | NOT NULL | —                    | —                 | Local date when the fact was checked                  |
| search_document | tsvector | NOT NULL | Stored generated     | —                 | Generated full-text search representation             |

#### Table-Level Constraints

| Constraint             | Definition                        | References                                | Rule |
| ---------------------- | --------------------------------- | ----------------------------------------- | ---- |
| fk_release_id_place_id | Foreign key (release_id,place_id) | release_locations(release_id,location_id) | —    |
| fk_place_id            | Foreign key (place_id)            | places(id)                                | —    |

### trip.place_photos

Ordered checked photo and attribution.

| Column      | Type    | Null     | Default / Generation | Constraint / Rule | Meaning                                               |
| ----------- | ------- | -------- | -------------------- | ----------------- | ----------------------------------------------------- |
| release_id  | uuid    | NOT NULL | —                    | Composite PK      | Immutable checked dataset release used by this record |
| place_id    | text    | NOT NULL | —                    | Composite PK      | Stable identity of the referenced place               |
| position    | integer | NOT NULL | —                    | Composite PK      | Display and traversal order within the parent         |
| asset_ref   | text    | NOT NULL | —                    | —                 | Stable reference to the checked image asset           |
| alt_text    | text    | NOT NULL | —                    | —                 | Alternative text describing the image                 |
| attribution | text    | NOT NULL | —                    | —                 | Required source and license credit                    |
| source_url  | text    | NOT NULL | —                    | —                 | Source page for the checked image                     |

#### Table-Level Constraints

| Constraint             | Definition                        | References                       | Rule |
| ---------------------- | --------------------------------- | -------------------------------- | ---- |
| fk_release_id_place_id | Foreign key (release_id,place_id) | place_facts(release_id,place_id) | —    |

### trip.weekly_periods

Continuous local opening window.

| Column       | Type    | Null     | Default / Generation | Constraint / Rule | Meaning                                                     |
| ------------ | ------- | -------- | -------------------- | ----------------- | ----------------------------------------------------------- |
| release_id   | uuid    | NOT NULL | —                    | Composite PK      | Immutable checked dataset release used by this record       |
| place_id     | text    | NOT NULL | —                    | Composite PK      | Stable identity of the referenced place                     |
| weekday      | integer | NOT NULL | —                    | Composite PK 1–7  | ISO weekday of this recurring opening interval              |
| start_minute | integer | NOT NULL | —                    | Composite PK      | Inclusive local minute at which the opening interval starts |
| end_minute   | integer | NOT NULL | —                    | —                 | Exclusive local minute at which the opening interval ends   |

#### Table-Level Constraints

| Constraint                 | Definition                                 | References                       | Rule  |
| -------------------------- | ------------------------------------------ | -------------------------------- | ----- |
| fk_release_id_place_id     | Foreign key (release_id,place_id)          | place_facts(release_id,place_id) | —     |
| ck_weekly_periods_interval | Check 0 ≤ start_minute < end_minute ≤ 1440 | —                                | BR-03 |

### trip.holiday_hours

Verified holiday override or closure.

| Column     | Type    | Null     | Default / Generation | Constraint / Rule | Meaning                                               |
| ---------- | ------- | -------- | -------------------- | ----------------- | ----------------------------------------------------- |
| release_id | uuid    | NOT NULL | —                    | Composite PK      | Immutable checked dataset release used by this record |
| place_id   | text    | NOT NULL | —                    | Composite PK      | Stable identity of the referenced place               |
| local_date | date    | NOT NULL | —                    | Composite PK      | Calendar date in the trip local time zone             |
| closed     | boolean | NOT NULL | —                    | —                 | Whether the holiday override closes the place         |
| source     | text    | NOT NULL | —                    | —                 | Source of the checked fact                            |
| checked_on | date    | NOT NULL | —                    | —                 | Local date when the fact was checked                  |

#### Table-Level Constraints

| Constraint             | Definition                        | References                       | Rule |
| ---------------------- | --------------------------------- | -------------------------------- | ---- |
| fk_release_id_place_id | Foreign key (release_id,place_id) | place_facts(release_id,place_id) | —    |

### trip.holiday_periods

Continuous verified holiday window.

| Column       | Type    | Null     | Default / Generation | Constraint / Rule | Meaning                                                     |
| ------------ | ------- | -------- | -------------------- | ----------------- | ----------------------------------------------------------- |
| release_id   | uuid    | NOT NULL | —                    | Composite PK      | Immutable checked dataset release used by this record       |
| place_id     | text    | NOT NULL | —                    | Composite PK      | Stable identity of the referenced place                     |
| local_date   | date    | NOT NULL | —                    | Composite PK      | Calendar date in the trip local time zone                   |
| start_minute | integer | NOT NULL | —                    | Composite PK      | Inclusive local minute at which the opening interval starts |
| end_minute   | integer | NOT NULL | —                    | —                 | Exclusive local minute at which the opening interval ends   |

#### Table-Level Constraints

| Constraint                        | Definition                                   | References                                    | Rule  |
| --------------------------------- | -------------------------------------------- | --------------------------------------------- | ----- |
| fk_release_id_place_id_local_date | Foreign key (release_id,place_id,local_date) | holiday_hours(release_id,place_id,local_date) | —     |
| ck_holiday_periods_interval       | Check 0 ≤ start_minute < end_minute ≤ 1440   | —                                             | BR-03 |

### trip.option_facts

Checked offering for one release. The (place_id, option_id) pair remains stable across releases.

| Column           | Type    | Null     | Default / Generation | Constraint / Rule | Meaning                                               |
| ---------------- | ------- | -------- | -------------------- | ----------------- | ----------------------------------------------------- |
| release_id       | uuid    | NOT NULL | —                    | Composite PK      | Immutable checked dataset release used by this record |
| place_id         | text    | NOT NULL | —                    | Composite PK      | Stable identity of the referenced place               |
| option_id        | text    | NOT NULL | —                    | Composite PK      | Stable identity of a priced option at the place       |
| name             | text    | NOT NULL | —                    | —                 | Name shown to users                                   |
| kind             | text    | NOT NULL | —                    | menu/ticket       | Type of record or event                               |
| price_vnd        | bigint  | NOT NULL | —                    | ≥ 0               | Checked price in VND                                  |
| covers_admission | boolean | NOT NULL | —                    | —                 | Whether the option replaces the base admission charge |

#### Table-Level Constraints

| Constraint             | Definition                        | References                       | Rule |
| ---------------------- | --------------------------------- | -------------------------------- | ---- |
| fk_release_id_place_id | Foreign key (release_id,place_id) | place_facts(release_id,place_id) | —    |

### trip.travel_durations

Directed motorbike matrix edge.

| Column         | Type    | Null     | Default / Generation | Constraint / Rule | Meaning                                               |
| -------------- | ------- | -------- | -------------------- | ----------------- | ----------------------------------------------------- |
| release_id     | uuid    | NOT NULL | —                    | Composite PK      | Immutable checked dataset release used by this record |
| origin_id      | text    | NOT NULL | —                    | Composite PK      | Origin matrix endpoint for this directed journey      |
| destination_id | text    | NOT NULL | —                    | Composite PK      | Destination matrix endpoint                           |
| seconds        | integer | NOT NULL | —                    | —                 | Directed motorbike travel time in seconds             |

#### Table-Level Constraints

| Constraint                   | Definition                              | References                                | Rule  |
| ---------------------------- | --------------------------------------- | ----------------------------------------- | ----- |
| fk_release_id_origin_id      | Foreign key (release_id,origin_id)      | release_locations(release_id,location_id) | —     |
| fk_release_id_destination_id | Foreign key (release_id,destination_id) | release_locations(release_id,location_id) | —     |
| ck_travel_durations_seconds  | Check seconds ≥ 0                       | —                                         | BR-03 |

### trip.want_to_go_entries

Private place bookmark.

| Column     | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                 |
| ---------- | ----------- | -------- | -------------------- | ----------------- | --------------------------------------- |
| member_id  | uuid        | NOT NULL | —                    | Composite PK      | Member associated with this record      |
| place_id   | text        | NOT NULL | —                    | Composite PK      | Stable identity of the referenced place |
| created_at | timestamptz | NOT NULL | —                    | —                 | Time the record was created             |

#### Table-Level Constraints

| Constraint   | Definition              | References   | Rule |
| ------------ | ----------------------- | ------------ | ---- |
| fk_member_id | Foreign key (member_id) | accounts(id) | —    |
| fk_place_id  | Foreign key (place_id)  | places(id)   | —    |

### trip.check_ins

Member visit history.

| Column     | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                 |
| ---------- | ----------- | -------- | -------------------- | ----------------- | --------------------------------------- |
| id         | uuid        | NOT NULL | —                    | PK                | Stable identifier of this record        |
| member_id  | uuid        | NOT NULL | —                    | —                 | Member associated with this record      |
| place_id   | text        | NOT NULL | —                    | —                 | Stable identity of the referenced place |
| visited_at | timestamptz | NOT NULL | —                    | —                 | Time the member recorded the visit      |

#### Table-Level Constraints

| Constraint                   | Definition                                                        | References   | Rule  |
| ---------------------------- | ----------------------------------------------------------------- | ------------ | ----- |
| fk_member_id                 | Foreign key (member_id)                                           | accounts(id) | —     |
| fk_place_id                  | Foreign key (place_id)                                            | places(id)   | —     |
| uq_check_ins_id_member_place | Unique (id, member_id, place_id) as the target for visit evidence | —            | BR-04 |

### trip.place_reviews

Star review with visit evidence.

| Column      | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                           |
| ----------- | ----------- | -------- | -------------------- | ----------------- | ------------------------------------------------- |
| id          | uuid        | NOT NULL | —                    | PK                | Stable identifier of this record                  |
| member_id   | uuid        | NOT NULL | —                    | —                 | Member associated with this record                |
| place_id    | text        | NOT NULL | —                    | —                 | Stable identity of the referenced place           |
| check_in_id | uuid        | NOT NULL | —                    | —                 | Visit establishing this member review eligibility |
| stars       | integer     | NOT NULL | —                    | 1–5               | Member rating from one to five stars              |
| created_at  | timestamptz | NOT NULL | —                    | —                 | Time the record was created                       |
| updated_at  | timestamptz | NOT NULL | —                    | —                 | Time the record was last updated                  |

#### Table-Level Constraints

| Constraint                        | Definition                                                       | References                       | Rule  |
| --------------------------------- | ---------------------------------------------------------------- | -------------------------------- | ----- |
| fk_check_in_id_member_id_place_id | Foreign key (check_in_id,member_id,place_id)                     | check_ins(id,member_id,place_id) | BR-04 |
| uq_place_reviews_member_place     | Unique (member_id, place_id); update the existing review on edit | —                                | BR-04 |

### trip.travel_groups

Group and shared spending rules.

| Column          | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                            |
| --------------- | ----------- | -------- | -------------------- | ----------------- | -------------------------------------------------- |
| id              | uuid        | NOT NULL | —                    | PK                | Stable identifier of this record                   |
| organizer_id    | uuid        | NOT NULL | —                    | —                 | Member responsible for managing the group          |
| name            | text        | NOT NULL | —                    | —                 | Name shown to users                                |
| total_vnd       | bigint      | NULL     | —                    | ≥ 0               | Group spending limit in VND, when set              |
| budget_revision | bigint      | NOT NULL | —                    | —                 | Version used to detect changed group budget inputs |
| created_at      | timestamptz | NOT NULL | —                    | —                 | Time the record was created                        |

#### Table-Level Constraints

| Constraint      | Definition                 | References   | Rule |
| --------------- | -------------------------- | ------------ | ---- |
| fk_organizer_id | Foreign key (organizer_id) | accounts(id) | —    |

### trip.group_memberships

Group eligibility and self-managed cap.

| Column    | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                    |
| --------- | ----------- | -------- | -------------------- | ----------------- | ------------------------------------------ |
| group_id  | uuid        | NOT NULL | —                    | Composite PK      | Group to which the record belongs          |
| member_id | uuid        | NOT NULL | —                    | Composite PK      | Member associated with this record         |
| joined_at | timestamptz | NOT NULL | —                    | —                 | Time the member joined the group           |
| left_at   | timestamptz | NULL     | —                    | —                 | Time group membership ended, if applicable |
| cap_vnd   | bigint      | NULL     | —                    | ≥ 0               | Member spending cap in VND, when set       |

#### Table-Level Constraints

| Constraint   | Definition              | References        | Rule |
| ------------ | ----------------------- | ----------------- | ---- |
| fk_group_id  | Foreign key (group_id)  | travel_groups(id) | —    |
| fk_member_id | Foreign key (member_id) | accounts(id)      | —    |

### trip.group_invitations

Group join link.

| Column       | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                                   |
| ------------ | ----------- | -------- | -------------------- | ----------------- | --------------------------------------------------------- |
| token_digest | bytea       | NOT NULL | —                    | PK                | Digest used to verify the presented secret token          |
| group_id     | uuid        | NOT NULL | —                    | —                 | Group to which the record belongs                         |
| issued_by    | uuid        | NOT NULL | —                    | —                 | Member who issued the invitation                          |
| expires_at   | timestamptz | NULL     | —                    | —                 | Time after which this credential or invitation is invalid |
| revoked_at   | timestamptz | NULL     | —                    | —                 | Time revocation took effect, if revoked                   |

#### Table-Level Constraints

| Constraint   | Definition              | References        | Rule |
| ------------ | ----------------------- | ----------------- | ---- |
| fk_group_id  | Foreign key (group_id)  | travel_groups(id) | —    |
| fk_issued_by | Foreign key (issued_by) | accounts(id)      | —    |

### trip.plans

Planning request and publication pointer.

| Column             | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                         |
| ------------------ | ----------- | -------- | -------------------- | ----------------- | ----------------------------------------------- |
| id                 | uuid        | NOT NULL | —                    | PK                | Stable identifier of this record                |
| creator_id         | uuid        | NOT NULL | —                    | —                 | Account that created and owns the private draft |
| group_id           | uuid        | NULL     | —                    | —                 | Group to which the record belongs               |
| mode               | text        | NOT NULL | —                    | manual/agent      | Manual or agent planning mode                   |
| draft_revision     | bigint      | NULL     | —                    | BR-09             | Current creator-only draft revision             |
| published_revision | bigint      | NULL     | —                    | —                 | Current accepted schedule revision              |
| created_at         | timestamptz | NOT NULL | —                    | —                 | Time the record was created                     |

#### Table-Level Constraints

| Constraint               | Definition                                                   | References                       | Rule  |
| ------------------------ | ------------------------------------------------------------ | -------------------------------- | ----- |
| fk_id_published_revision | Foreign key (id,published_revision)                          | plan_revisions(plan_id,revision) | BR-09 |
| fk_creator_id            | Foreign key (creator_id)                                     | accounts(id)                     | BR-09 |
| fk_group_id              | Foreign key (group_id)                                       | travel_groups(id)                | BR-09 |
| fk_draft_revision        | Foreign key (id,draft_revision), deferred for initial insert | plan_revisions(plan_id,revision) | BR-09 |

### trip.plan_revisions

Draft checkpoint or immutable saved edition.

| Column             | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                               |
| ------------------ | ----------- | -------- | -------------------- | ----------------- | ----------------------------------------------------- |
| plan_id            | uuid        | NOT NULL | —                    | Composite PK      | Planning request to which this record belongs         |
| revision           | bigint      | NOT NULL | —                    | Composite PK      | Revision number within the owning plan or post        |
| release_id         | uuid        | NOT NULL | —                    | —                 | Immutable checked dataset release used by this record |
| origin_id          | text        | NOT NULL | —                    | —                 | Checked location used as the trip starting point      |
| created_by         | uuid        | NOT NULL | —                    | —                 | Account that created the revision                     |
| created_at         | timestamptz | NOT NULL | —                    | —                 | Time the record was created                           |
| accepted_at        | timestamptz | NULL     | —                    | —                 | Time this revision passed acceptance and was saved    |
| solo_budget_vnd    | bigint      | NULL     | —                    | ≥ 0               | Individual spending limit used for this revision      |
| group_total_vnd    | bigint      | NULL     | —                    | ≥ 0               | Group total captured for this revision                |
| budget_revision    | bigint      | NULL     | —                    | —                 | Version used to detect changed group budget inputs    |
| validation_version | text        | NULL     | —                    | —                 | Version of validation rules used for acceptance       |

#### Table-Level Constraints

| Constraint                | Definition                                                       | References                                | Rule  |
| ------------------------- | ---------------------------------------------------------------- | ----------------------------------------- | ----- |
| fk_release_id_origin_id   | Foreign key (release_id,origin_id)                               | release_locations(release_id,location_id) | —     |
| fk_plan_id                | Foreign key (plan_id)                                            | plans(id)                                 | —     |
| fk_release_id             | Foreign key (release_id)                                         | dataset_releases(id)                      | —     |
| fk_created_by             | Foreign key (created_by)                                         | accounts(id)                              | —     |
| uq_plan_revisions_release | Unique (plan_id, revision, release_id) as release-safe FK target | —                                         | BR-03 |

### trip.plan_days

Local planning date and daily time envelope.

| Column     | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                         |
| ---------- | ----------- | -------- | -------------------- | ----------------- | ----------------------------------------------- |
| plan_id    | uuid        | NOT NULL | —                    | Composite PK      | Planning request to which this record belongs   |
| revision   | bigint      | NOT NULL | —                    | Composite PK      | Revision number within the owning plan or post  |
| local_date | date        | NOT NULL | —                    | Composite PK      | Calendar date in the trip local time zone       |
| start_at   | timestamptz | NOT NULL | —                    | —                 | Inclusive start instant of the planned interval |
| end_at     | timestamptz | NOT NULL | —                    | —                 | Exclusive end instant of the planned interval   |

#### Table-Level Constraints

| Constraint            | Definition                     | References                       | Rule  |
| --------------------- | ------------------------------ | -------------------------------- | ----- |
| fk_plan_id_revision   | Foreign key (plan_id,revision) | plan_revisions(plan_id,revision) | —     |
| ck_plan_days_interval | Check start_at precedes end_at | —                                | BR-10 |

### trip.plan_participants

Selected traveler and spend captured at acceptance.

| Column        | Type   | Null     | Default / Generation | Constraint / Rule | Meaning                                           |
| ------------- | ------ | -------- | -------------------- | ----------------- | ------------------------------------------------- |
| plan_id       | uuid   | NOT NULL | —                    | Composite PK      | Planning request to which this record belongs     |
| revision      | bigint | NOT NULL | —                    | Composite PK      | Revision number within the owning plan or post    |
| member_id     | uuid   | NOT NULL | —                    | Composite PK      | Member associated with this record                |
| cap_vnd       | bigint | NULL     | —                    | ≥ 0               | Member spending cap in VND, when set              |
| estimated_vnd | bigint | NULL     | —                    | ≥ 0               | Calculated participant spending for this revision |

#### Table-Level Constraints

| Constraint          | Definition                     | References                       | Rule |
| ------------------- | ------------------------------ | -------------------------------- | ---- |
| fk_plan_id_revision | Foreign key (plan_id,revision) | plan_revisions(plan_id,revision) | —    |
| fk_member_id        | Foreign key (member_id)        | accounts(id)                     | —    |

### trip.plan_stops

Ordered revision-scoped stop.

| Column        | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                               |
| ------------- | ----------- | -------- | -------------------- | ----------------- | ----------------------------------------------------- |
| plan_id       | uuid        | NOT NULL | —                    | Composite PK      | Planning request to which this record belongs         |
| revision      | bigint      | NOT NULL | —                    | Composite PK      | Revision number within the owning plan or post        |
| stop_id       | uuid        | NOT NULL | —                    | Composite PK      | Stable stop identity within this plan revision        |
| local_date    | date        | NOT NULL | —                    | —                 | Calendar date in the trip local time zone             |
| release_id    | uuid        | NOT NULL | —                    | —                 | Immutable checked dataset release used by this record |
| place_id      | text        | NOT NULL | —                    | —                 | Stable identity of the referenced place               |
| position      | integer     | NOT NULL | —                    | —                 | Display and traversal order within the parent         |
| start_at      | timestamptz | NOT NULL | —                    | —                 | Inclusive start instant of the planned interval       |
| end_at        | timestamptz | NOT NULL | —                    | —                 | Exclusive end instant of the planned interval         |
| origin_run_id | uuid        | NULL     | —                    | —                 | Agent run responsible for the stop, when applicable   |

#### Table-Level Constraints

| Constraint                     | Definition                                                                       | References                                  | Rule  |
| ------------------------------ | -------------------------------------------------------------------------------- | ------------------------------------------- | ----- |
| fk_plan_id_revision_local_date | Foreign key (plan_id,revision,local_date)                                        | plan_days(plan_id,revision,local_date)      | BR-10 |
| fk_plan_id_revision_release_id | Foreign key (plan_id,revision,release_id)                                        | plan_revisions(plan_id,revision,release_id) | BR-10 |
| fk_release_id_place_id         | Foreign key (release_id,place_id)                                                | place_facts(release_id,place_id)            | BR-10 |
| fk_origin_run_id               | Foreign key (origin_run_id,plan_id)                                              | agent_runs(id,plan_id)                      | BR-11 |
| uq_plan_stops_place_release    | Unique (plan_id, revision, stop_id, release_id, place_id) as selection FK target | —                                           | BR-06 |
| uq_plan_stops_day_position     | Unique (plan_id, revision, local_date, position), deferrable for reorder         | —                                           | BR-09 |
| ck_plan_stops_interval         | Check start_at precedes end_at                                                   | —                                           | BR-10 |

### trip.stop_selections

Participant option and accepted cost component.

| Column     | Type    | Null     | Default / Generation | Constraint / Rule | Meaning                                               |
| ---------- | ------- | -------- | -------------------- | ----------------- | ----------------------------------------------------- |
| plan_id    | uuid    | NOT NULL | —                    | Composite PK      | Planning request to which this record belongs         |
| revision   | bigint  | NOT NULL | —                    | Composite PK      | Revision number within the owning plan or post        |
| stop_id    | uuid    | NOT NULL | —                    | Composite PK      | Stable stop identity within this plan revision        |
| member_id  | uuid    | NOT NULL | —                    | Composite PK      | Member associated with this record                    |
| release_id | uuid    | NOT NULL | —                    | —                 | Immutable checked dataset release used by this record |
| place_id   | text    | NOT NULL | —                    | —                 | Stable identity of the referenced place               |
| option_id  | text    | NOT NULL | —                    | Composite PK      | Stable identity of a priced option at the place       |
| quantity   | integer | NOT NULL | —                    | —                 | Number of selected units for this participant         |

#### Table-Level Constraints

| Constraint                                      | Definition                                                 | References                                               | Rule  |
| ----------------------------------------------- | ---------------------------------------------------------- | -------------------------------------------------------- | ----- |
| fk_plan_id_revision_stop_id_release_id_place_id | Foreign key (plan_id,revision,stop_id,release_id,place_id) | plan_stops(plan_id,revision,stop_id,release_id,place_id) | BR-06 |
| fk_plan_id_revision_member_id                   | Foreign key (plan_id,revision,member_id)                   | plan_participants(plan_id,revision,member_id)            | BR-06 |
| fk_release_id_place_id_option_id                | Foreign key (release_id,place_id,option_id)                | option_facts(release_id,place_id,option_id)              | BR-06 |
| ck_stop_selections_quantity                     | Check quantity > 0                                         | —                                                        | BR-06 |

### trip.acceptance_evidence

Revision-level external evidence and disclosure.

| Column           | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                                     |
| ---------------- | ----------- | -------- | -------------------- | ----------------- | ----------------------------------------------------------- |
| plan_id          | uuid        | NOT NULL | —                    | Composite PK      | Planning request to which this record belongs               |
| revision         | bigint      | NOT NULL | —                    | Composite PK      | Revision number within the owning plan or post              |
| sequence         | integer     | NOT NULL | —                    | Composite PK      | Order of records within the owning run or plan              |
| kind             | text        | NOT NULL | —                    | —                 | Type of record or event                                     |
| provider         | text        | NOT NULL | —                    | —                 | Source provider of the external evidence                    |
| retrieved_at     | timestamptz | NOT NULL | —                    | —                 | Time the external evidence was obtained                     |
| valid_until      | timestamptz | NULL     | —                    | —                 | Time after which this evidence cannot be used, when bounded |
| observed_date    | date        | NOT NULL | —                    | —                 | Local date covered by the external evidence                 |
| hour_at          | timestamptz | NULL     | —                    | —                 | Forecast hour covered by the weather evidence               |
| rain_probability | numeric     | NULL     | —                    | —                 | Forecast rain probability for the applicable hour           |
| is_holiday       | boolean     | NULL     | —                    | —                 | Whether the calendar identifies the date as a holiday       |
| area_key         | text        | NOT NULL | —                    | —                 | Location or region to which the evidence applies            |
| warning_code     | text        | NULL     | —                    | —                 | Disclosure associated with this evidence, if applicable     |

#### Table-Level Constraints

| Constraint          | Definition                     | References                       | Rule |
| ------------------- | ------------------------------ | -------------------------------- | ---- |
| fk_plan_id_revision | Foreign key (plan_id,revision) | plan_revisions(plan_id,revision) | —    |

### trip.agent_runs

Durable run state and limits.

| Column            | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                                 |
| ----------------- | ----------- | -------- | -------------------- | ----------------- | ------------------------------------------------------- |
| id                | uuid        | NOT NULL | —                    | PK                | Stable identifier of this record                        |
| plan_id           | uuid        | NOT NULL | —                    | —                 | Planning request to which this record belongs           |
| release_id        | uuid        | NOT NULL | —                    | —                 | Immutable checked dataset release used by this record   |
| state             | text        | NOT NULL | —                    | —                 | Current durable execution state                         |
| input_revision    | bigint      | NOT NULL | —                    | —                 | Plan revision used as input to this run                 |
| proposal_revision | bigint      | NULL     | —                    | —                 | Version of the candidate proposal                       |
| confirmed_at      | timestamptz | NULL     | —                    | —                 | Time the candidate proposal was confirmed               |
| tool_calls        | integer     | NOT NULL | —                    | 0–12              | Number of tool calls charged to the run                 |
| repair_rounds     | integer     | NOT NULL | —                    | 0–2               | Number of repair rounds used by the run                 |
| active_ms         | integer     | NOT NULL | —                    | 0–90000           | Accumulated active processing time in milliseconds      |
| lease_until       | timestamptz | NULL     | —                    | —                 | Expiration time of the current worker lease             |
| fence             | bigint      | NOT NULL | —                    | —                 | Monotonic worker generation used to reject stale writes |
| terminal_reason   | text        | NULL     | —                    | —                 | Reason execution ended, when terminal                   |
| started_at        | timestamptz | NULL     | —                    | —                 | Time active execution began                             |
| finished_at       | timestamptz | NULL     | —                    | —                 | Time execution reached a terminal state                 |

#### Table-Level Constraints

| Constraint                | Definition                                        | References                                  | Rule  |
| ------------------------- | ------------------------------------------------- | ------------------------------------------- | ----- |
| fk_plan_id_input_revision | Foreign key (plan_id,input_revision,release_id)   | plan_revisions(plan_id,revision,release_id) | BR-08 |
| fk_plan_id                | Foreign key (plan_id)                             | plans(id)                                   | BR-08 |
| fk_release_id             | Foreign key (release_id)                          | dataset_releases(id)                        | BR-08 |
| uq_agent_runs_release     | Unique (id, release_id) as release-safe FK target | —                                           | BR-03 |
| uq_agent_runs_plan        | Unique (id, plan_id) as stop provenance FK target | —                                           | BR-11 |

### trip.candidates

Proposed place and confirmation choice.

| Column            | Type    | Null     | Default / Generation | Constraint / Rule       | Meaning                                               |
| ----------------- | ------- | -------- | -------------------- | ----------------------- | ----------------------------------------------------- |
| run_id            | uuid    | NOT NULL | —                    | Composite PK            | Agent execution that produced or owns this record     |
| proposal_revision | bigint  | NOT NULL | —                    | Composite PK            | Version of the candidate proposal                     |
| release_id        | uuid    | NOT NULL | —                    | —                       | Immutable checked dataset release used by this record |
| place_id          | text    | NOT NULL | —                    | Composite PK            | Stable identity of the referenced place               |
| position          | integer | NOT NULL | —                    | —                       | Display and traversal order within the parent         |
| choice            | text    | NOT NULL | —                    | proposed/pinned/removed | Creator selection for the proposed candidate          |

#### Table-Level Constraints

| Constraint             | Definition                        | References                       | Rule  |
| ---------------------- | --------------------------------- | -------------------------------- | ----- |
| fk_run_id_release_id   | Foreign key (run_id,release_id)   | agent_runs(id,release_id)        | BR-07 |
| fk_release_id_place_id | Foreign key (release_id,place_id) | place_facts(release_id,place_id) | BR-07 |

### trip.candidate_scores

Checked rationale per traveler.

| Column            | Type    | Null     | Default / Generation | Constraint / Rule | Meaning                                            |
| ----------------- | ------- | -------- | -------------------- | ----------------- | -------------------------------------------------- |
| run_id            | uuid    | NOT NULL | —                    | Composite PK      | Agent execution that produced or owns this record  |
| proposal_revision | bigint  | NOT NULL | —                    | Composite PK      | Version of the candidate proposal                  |
| place_id          | text    | NOT NULL | —                    | Composite PK      | Stable identity of the referenced place            |
| member_id         | uuid    | NOT NULL | —                    | Composite PK      | Member associated with this record                 |
| score             | numeric | NOT NULL | —                    | 0–10              | Model-assigned fit score for the participant       |
| rationale         | text    | NOT NULL | —                    | —                 | Explanation of the score grounded in checked facts |

#### Table-Level Constraints

| Constraint                           | Definition                                      | References                                    | Rule  |
| ------------------------------------ | ----------------------------------------------- | --------------------------------------------- | ----- |
| fk_run_id_proposal_revision_place_id | Foreign key (run_id,proposal_revision,place_id) | candidates(run_id,proposal_revision,place_id) | BR-07 |
| fk_member_id                         | Foreign key (member_id)                         | accounts(id)                                  | BR-07 |

### trip.candidate_frames

Proposed day frame.

| Column            | Type    | Null     | Default / Generation | Constraint / Rule | Meaning                                           |
| ----------------- | ------- | -------- | -------------------- | ----------------- | ------------------------------------------------- |
| run_id            | uuid    | NOT NULL | —                    | Composite PK      | Agent execution that produced or owns this record |
| proposal_revision | bigint  | NOT NULL | —                    | Composite PK      | Version of the candidate proposal                 |
| local_date        | date    | NOT NULL | —                    | Composite PK      | Calendar date in the trip local time zone         |
| position          | integer | NOT NULL | —                    | Composite PK      | Display and traversal order within the parent     |
| period_label      | text    | NOT NULL | —                    | —                 | Time-of-day label for the proposed frame          |
| summary           | text    | NOT NULL | —                    | —                 | Model-proposed description of the day frame       |

#### Table-Level Constraints

| Constraint | Definition           | References     | Rule |
| ---------- | -------------------- | -------------- | ---- |
| fk_run_id  | Foreign key (run_id) | agent_runs(id) | —    |

### trip.run_checkpoints

Durable stage continuation.

| Column         | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                            |
| -------------- | ----------- | -------- | -------------------- | ----------------- | -------------------------------------------------- |
| run_id         | uuid        | NOT NULL | —                    | Composite PK      | Agent execution that produced or owns this record  |
| sequence       | integer     | NOT NULL | —                    | Composite PK      | Order of records within the owning run or plan     |
| stage          | text        | NOT NULL | —                    | —                 | Execution stage in which this record was produced  |
| format_version | integer     | NOT NULL | —                    | —                 | Version of the persisted continuation format       |
| state_payload  | jsonb       | NOT NULL | —                    | —                 | Bounded versioned state needed to resume execution |
| created_at     | timestamptz | NOT NULL | —                    | —                 | Time the record was created                        |

#### Table-Level Constraints

| Constraint | Definition           | References     | Rule |
| ---------- | -------------------- | -------------- | ---- |
| fk_run_id  | Foreign key (run_id) | agent_runs(id) | —    |

### trip.planning_events

Comparison and validation evidence.

| Column         | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                                |
| -------------- | ----------- | -------- | -------------------- | ----------------- | ------------------------------------------------------ |
| plan_id        | uuid        | NOT NULL | —                    | Composite PK      | Planning request to which this record belongs          |
| sequence       | bigint      | NOT NULL | —                    | Composite PK      | Order of records within the owning run or plan         |
| run_id         | uuid        | NULL     | —                    | —                 | Agent execution that produced or owns this record      |
| event_kind     | text        | NOT NULL | —                    | —                 | Planning measurement event type                        |
| rule_code      | text        | NULL     | —                    | —                 | Validation rule associated with a violation            |
| occurred_at    | timestamptz | NOT NULL | —                    | —                 | Time the planning event occurred                       |
| comparison_key | text        | NULL     | —                    | —                 | Identifier used to pair comparable evaluation requests |

#### Table-Level Constraints

| Constraint | Definition            | References     | Rule |
| ---------- | --------------------- | -------------- | ---- |
| fk_plan_id | Foreign key (plan_id) | plans(id)      | —    |
| fk_run_id  | Foreign key (run_id)  | agent_runs(id) | —    |

### trip.run_steps

Durable, minimal execution evidence for investigating reported agent-generated stops.

| Column          | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                           |
| --------------- | ----------- | -------- | -------------------- | ----------------- | ------------------------------------------------- |
| run_id          | uuid        | NOT NULL | —                    | Composite PK      | Agent execution that produced or owns this record |
| sequence        | integer     | NOT NULL | —                    | Composite PK      | Order of records within the owning run or plan    |
| kind            | text        | NOT NULL | —                    | —                 | Type of record or event                           |
| stage           | text        | NOT NULL | —                    | —                 | Execution stage in which this record was produced |
| tool_name       | text        | NULL     | —                    | —                 | Name of the requested backend tool                |
| arguments_valid | boolean     | NULL     | —                    | —                 | Whether tool arguments passed validation          |
| repair_number   | integer     | NULL     | —                    | —                 | Repair round number, when this event is a repair  |
| outcome_code    | text        | NOT NULL | —                    | —                 | Result of the recorded execution step             |
| rule_code       | text        | NULL     | —                    | —                 | Validation rule associated with a violation       |
| recorded_at     | timestamptz | NOT NULL | —                    | —                 | Time the evidence was recorded                    |

#### Table-Level Constraints

| Constraint | Definition           | References     | Rule |
| ---------- | -------------------- | -------------- | ---- |
| fk_run_id  | Foreign key (run_id) | agent_runs(id) | —    |

### trip.idempotency_outcomes

Replay identity and result reference.

| Column         | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                                   |
| -------------- | ----------- | -------- | -------------------- | ----------------- | --------------------------------------------------------- |
| actor_id       | uuid        | NOT NULL | —                    | Composite PK      | Account performing the recorded action                    |
| operation      | text        | NOT NULL | —                    | Composite PK      | Operation whose result is replayed                        |
| request_key    | text        | NOT NULL | —                    | Composite PK      | Client-provided idempotency key                           |
| request_digest | bytea       | NOT NULL | —                    | —                 | Digest of the normalized request used to detect key reuse |
| run_id         | uuid        | NULL     | —                    | —                 | Agent execution that produced or owns this record         |
| plan_id        | uuid        | NULL     | —                    | —                 | Planning request to which this record belongs             |
| revision       | bigint      | NULL     | —                    | —                 | Revision number within the owning plan or post            |
| created_at     | timestamptz | NOT NULL | —                    | —                 | Time the record was created                               |

#### Table-Level Constraints

| Constraint          | Definition                     | References                       | Rule  |
| ------------------- | ------------------------------ | -------------------------------- | ----- |
| fk_plan_id_revision | Foreign key (plan_id,revision) | plan_revisions(plan_id,revision) | BR-14 |
| fk_actor_id         | Foreign key (actor_id)         | accounts(id)                     | BR-14 |
| fk_run_id           | Foreign key (run_id)           | agent_runs(id)                   | BR-14 |
| fk_plan_id          | Foreign key (plan_id)          | plans(id)                        | BR-14 |

### trip.daily_quotas

Calendar-day admitted runs.

| Column     | Type    | Null     | Default / Generation | Constraint / Rule | Meaning                                            |
| ---------- | ------- | -------- | -------------------- | ----------------- | -------------------------------------------------- |
| quota_kind | text    | NOT NULL | —                    | Composite PK      | Individual or group admission quota                |
| scope_id   | uuid    | NOT NULL | —                    | Composite PK      | Account or group identity determined by quota kind |
| local_date | date    | NOT NULL | —                    | Composite PK      | Calendar date in the trip local time zone          |
| admitted   | integer | NOT NULL | —                    | —                 | Number of runs admitted for this scope and day     |

### trip.quota_policies

Admin configured limits.

| Column      | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                        |
| ----------- | ----------- | -------- | -------------------- | ----------------- | ---------------------------------------------- |
| quota_kind  | text        | NOT NULL | —                    | PK                | Individual or group admission quota            |
| daily_limit | integer     | NOT NULL | —                    | —                 | Configured maximum admissions per calendar day |
| changed_by  | uuid        | NULL     | —                    | —                 | Administrator who changed the policy           |
| changed_at  | timestamptz | NOT NULL | —                    | —                 | Time the current value was last changed        |

#### Table-Level Constraints

| Constraint    | Definition               | References   | Rule |
| ------------- | ------------------------ | ------------ | ---- |
| fk_changed_by | Foreign key (changed_by) | accounts(id) | —    |

### trip.stop_reports

Reported issue and exact stop version.

| Column      | Type        | Null     | Default / Generation | Constraint / Rule                      | Meaning                                        |
| ----------- | ----------- | -------- | -------------------- | -------------------------------------- | ---------------------------------------------- |
| id          | uuid        | NOT NULL | —                    | PK                                     | Stable identifier of this record               |
| plan_id     | uuid        | NOT NULL | —                    | —                                      | Planning request to which this record belongs  |
| revision    | bigint      | NOT NULL | —                    | —                                      | Revision number within the owning plan or post |
| stop_id     | uuid        | NOT NULL | —                    | —                                      | Stable stop identity within this plan revision |
| reporter_id | uuid        | NOT NULL | —                    | —                                      | Account submitting the report                  |
| reason      | text        | NOT NULL | —                    | closed/wrongly_priced/too_far/poor_fit | Reason or category supplied for the action     |
| created_at  | timestamptz | NOT NULL | —                    | —                                      | Time the record was created                    |

#### Table-Level Constraints

| Constraint                  | Definition                             | References                           | Rule  |
| --------------------------- | -------------------------------------- | ------------------------------------ | ----- |
| fk_plan_id_revision_stop_id | Foreign key (plan_id,revision,stop_id) | plan_stops(plan_id,revision,stop_id) | BR-11 |
| fk_reporter_id              | Foreign key (reporter_id)              | accounts(id)                         | BR-11 |

### trip.posts

Moment or promotional publication identity.

| Column             | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                      |
| ------------------ | ----------- | -------- | -------------------- | ----------------- | -------------------------------------------- |
| id                 | uuid        | NOT NULL | —                    | PK                | Stable identifier of this record             |
| author_id          | uuid        | NOT NULL | —                    | —                 | Account that authored this content           |
| kind               | text        | NOT NULL | —                    | moment/promotion  | Type of record or event                      |
| current_revision   | bigint      | NOT NULL | —                    | —                 | Current post content revision                |
| visibility         | text        | NOT NULL | —                    | —                 | Current publication or moderation visibility |
| first_published_at | timestamptz | NULL     | —                    | —                 | Time the post first became visible           |
| created_at         | timestamptz | NOT NULL | —                    | —                 | Time the record was created                  |

#### Table-Level Constraints

| Constraint             | Definition                                                    | References                       | Rule  |
| ---------------------- | ------------------------------------------------------------- | -------------------------------- | ----- |
| fk_id_current_revision | Foreign key (id,current_revision) deferred for initial insert | post_revisions(post_id,revision) | BR-12 |
| fk_author_id           | Foreign key (author_id)                                       | accounts(id)                     | BR-12 |

### trip.post_revisions

Exact content reviewed or displayed.

| Column          | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                             |
| --------------- | ----------- | -------- | -------------------- | ----------------- | --------------------------------------------------- |
| post_id         | uuid        | NOT NULL | —                    | Composite PK      | Post to which this record belongs                   |
| revision        | bigint      | NOT NULL | —                    | Composite PK      | Revision number within the owning plan or post      |
| body            | jsonb       | NOT NULL | —                    | —                 | Content submitted by the author                     |
| plain_text      | text        | NOT NULL | —                    | —                 | Sanitized plain text derived from rich post content |
| search_document | tsvector    | NOT NULL | Stored generated     | —                 | Generated full-text search representation           |
| created_at      | timestamptz | NOT NULL | —                    | —                 | Time the record was created                         |

#### Table-Level Constraints

| Constraint | Definition            | References | Rule |
| ---------- | --------------------- | ---------- | ---- |
| fk_post_id | Foreign key (post_id) | posts(id)  | —    |

### trip.post_moderation_events

Decision history on a specific promotion revision.

| Column     | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                            |
| ---------- | ----------- | -------- | -------------------- | ----------------- | -------------------------------------------------- |
| id         | uuid        | NOT NULL | —                    | PK                | Stable identifier of this record                   |
| post_id    | uuid        | NOT NULL | —                    | —                 | Post to which this record belongs                  |
| revision   | bigint      | NOT NULL | —                    | —                 | Revision number within the owning plan or post     |
| actor_id   | uuid        | NOT NULL | —                    | —                 | Account performing the recorded action             |
| action     | text        | NOT NULL | —                    | —                 | Moderation action applied to the reviewed revision |
| reason     | text        | NULL     | —                    | —                 | Reason or category supplied for the action         |
| created_at | timestamptz | NOT NULL | —                    | —                 | Time the record was created                        |

#### Table-Level Constraints

| Constraint          | Definition                     | References                       | Rule  |
| ------------------- | ------------------------------ | -------------------------------- | ----- |
| fk_post_id_revision | Foreign key (post_id,revision) | post_revisions(post_id,revision) | BR-12 |
| fk_actor_id         | Foreign key (actor_id)         | accounts(id)                     | BR-12 |

### trip.post_likes

One reaction per actor and post.

| Column     | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                |
| ---------- | ----------- | -------- | -------------------- | ----------------- | -------------------------------------- |
| post_id    | uuid        | NOT NULL | —                    | Composite PK      | Post to which this record belongs      |
| actor_id   | uuid        | NOT NULL | —                    | Composite PK      | Account performing the recorded action |
| created_at | timestamptz | NOT NULL | —                    | —                 | Time the record was created            |

#### Table-Level Constraints

| Constraint  | Definition             | References   | Rule |
| ----------- | ---------------------- | ------------ | ---- |
| fk_post_id  | Foreign key (post_id)  | posts(id)    | —    |
| fk_actor_id | Foreign key (actor_id) | accounts(id) | —    |

### trip.post_comments

Flat thread entry.

| Column     | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                            |
| ---------- | ----------- | -------- | -------------------- | ----------------- | ---------------------------------- |
| id         | uuid        | NOT NULL | —                    | PK                | Stable identifier of this record   |
| post_id    | uuid        | NOT NULL | —                    | —                 | Post to which this record belongs  |
| author_id  | uuid        | NOT NULL | —                    | —                 | Account that authored this content |
| body       | text        | NOT NULL | —                    | —                 | Content submitted by the author    |
| created_at | timestamptz | NOT NULL | —                    | —                 | Time the record was created        |

#### Table-Level Constraints

| Constraint   | Definition              | References   | Rule |
| ------------ | ----------------------- | ------------ | ---- |
| fk_post_id   | Foreign key (post_id)   | posts(id)    | —    |
| fk_author_id | Foreign key (author_id) | accounts(id) | —    |

### trip.matching_consents

Current opt-in and revision.

| Column     | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                           |
| ---------- | ----------- | -------- | -------------------- | ----------------- | ------------------------------------------------- |
| member_id  | uuid        | NOT NULL | —                    | PK                | Member associated with this record                |
| opted_in   | boolean     | NOT NULL | —                    | —                 | Whether the member currently consents to matching |
| revision   | bigint      | NOT NULL | —                    | —                 | Revision number within the owning plan or post    |
| changed_at | timestamptz | NOT NULL | —                    | —                 | Time the current value was last changed           |

#### Table-Level Constraints

| Constraint   | Definition              | References   | Rule |
| ------------ | ----------------------- | ------------ | ---- |
| fk_member_id | Foreign key (member_id) | accounts(id) | —    |

### trip.member_blocks

Directional block with symmetric eligibility effect.

| Column     | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                        |
| ---------- | ----------- | -------- | -------------------- | ----------------- | ------------------------------ |
| blocker_id | uuid        | NOT NULL | —                    | Composite PK      | Member who initiated the block |
| blocked_id | uuid        | NOT NULL | —                    | Composite PK      | Member blocked from matching   |
| created_at | timestamptz | NOT NULL | —                    | —                 | Time the record was created    |

#### Table-Level Constraints

| Constraint                | Definition                               | References   | Rule  |
| ------------------------- | ---------------------------------------- | ------------ | ----- |
| fk_blocker_id             | Foreign key (blocker_id)                 | accounts(id) | —     |
| fk_blocked_id             | Foreign key (blocked_id)                 | accounts(id) | —     |
| ck_member_blocks_distinct | Check blocker_id differs from blocked_id | —            | BR-13 |

### trip.companion_reports

Restricted report of another member.

| Column      | Type        | Null     | Default / Generation | Constraint / Rule | Meaning                                    |
| ----------- | ----------- | -------- | -------------------- | ----------------- | ------------------------------------------ |
| id          | uuid        | NOT NULL | —                    | PK                | Stable identifier of this record           |
| reporter_id | uuid        | NOT NULL | —                    | —                 | Account submitting the report              |
| subject_id  | uuid        | NOT NULL | —                    | —                 | Member who is the subject of the report    |
| reason      | text        | NOT NULL | —                    | —                 | Reason or category supplied for the action |
| created_at  | timestamptz | NOT NULL | —                    | —                 | Time the record was created                |

#### Table-Level Constraints

| Constraint                    | Definition                                | References   | Rule  |
| ----------------------------- | ----------------------------------------- | ------------ | ----- |
| fk_reporter_id                | Foreign key (reporter_id)                 | accounts(id) | —     |
| fk_subject_id                 | Foreign key (subject_id)                  | accounts(id) | —     |
| ck_companion_reports_distinct | Check reporter_id differs from subject_id | —            | BR-13 |

## Indexes

| Index                | Table                   | Keys / Options                                                          | Supports     | Reason                                                          |
| -------------------- | ----------------------- | ----------------------------------------------------------------------- | ------------ | --------------------------------------------------------------- |
| account_admin_browse | trip.accounts           | role, status, created_at DESC, id DESC                                  | AP-01        | Filtered admin list; exact email uses uniqueness                |
| refresh_account      | trip.refresh_families   | account_id where revoked_at is null                                     | AP-01        | Revoke active token families on suspension                      |
| place_fts            | trip.place_facts        | GIN(search_document)                                                    | AP-02        | Weighted keyword match across checked name and description      |
| place_release_browse | trip.place_facts        | release_id, name, place_id                                              | AP-02        | Stable browse; apply optional facets after narrowing to release |
| visit_member_time    | trip.check_ins          | member_id, visited_at DESC, id DESC                                     | AP-03        | History and visited map                                         |
| bookmark_member_time | trip.want_to_go_entries | member_id, created_at DESC, place_id                                    | AP-03        | Bookmark list                                                   |
| review_place_time    | trip.place_reviews      | place_id, created_at DESC, id DESC                                      | AP-03        | Rating detail and aggregation                                   |
| membership_member    | trip.group_memberships  | member_id, group_id where left_at is null                               | AP-04, AP-07 | Current group list and access                                   |
| plan_creator_time    | trip.plans              | creator_id, created_at DESC, id DESC                                    | AP-05, AP-07 | Personal list and private drafts                                |
| plan_group_published | trip.plans              | group_id, created_at DESC, id DESC where published_revision is not null | AP-07        | Shared itinerary list                                           |
| run_dispatch         | trip.agent_runs         | state, lease_until, id                                                  | AP-06        | Queue and expired lease scans                                   |
| report_plan_time     | trip.stop_reports       | plan_id, created_at DESC, id DESC                                       | AP-08        | Scoped report list                                              |
| post_public_time     | trip.posts              | first_published_at DESC, id DESC where visibility = published           | AP-09        | Visible feed                                                    |
| post_queue           | trip.posts              | created_at, id where visibility = pending                               | AP-09        | Admin moderation queue                                          |
| post_author          | trip.posts              | author_id, created_at DESC, id DESC                                     | AP-09        | Own promotion history                                           |
| post_fts             | trip.post_revisions     | GIN(search_document)                                                    | AP-09        | Search approved current content after visibility join           |
| comment_post_time    | trip.post_comments      | post_id, created_at, id                                                 | AP-09        | Stable comment pagination                                       |
| block_reverse        | trip.member_blocks      | blocked_id, blocker_id                                                  | AP-10        | Exclude inbound blocks when finding candidates                  |

- **Text search:** Use PostgreSQL `simple` with NFC normalization for indexed text and queries. Preserve Vietnamese diacritics and lowercase tokens without English stemming. Weight place names above descriptions and search sanitized Tiptap text. Rank results with a stable ID tie-breaker, apply release and visibility filters, and use browse order for empty queries. Accent-insensitive, typo and substring matching are not supported by this design.
- **Opening hours:** Check the requested local minute against the weekly-period key, preserving breaks.
- **Index selection:** Avoid separate facet indexes for the 150-place dataset. Measure representative queries at scaffold before adding facet or ranking indexes. See [PostgreSQL text search storage](https://www.postgresql.org/docs/16/textsearch-tables.html) and [GIN](https://www.postgresql.org/docs/16/textsearch-indexes.html).

## Normalization

Stable place IDs span releases; matrix endpoints are release-scoped. Checked metadata depends on release and place, and option price on release, place and option. Group and member determine a cap; plan and revision determine acceptance facts. Periods, photos, selections, participants and moderation decisions are separate child rows.

Money uses integer VND. Dates and recurring opening periods use Ho Chi Minh City local time with half-open intervals; scheduled instants use `timestamptz`.

## Denormalization

| Redundant Data                                           | Source of Truth                           | Maintenance / Consistency                                          | Supports     |
| -------------------------------------------------------- | ----------------------------------------- | ------------------------------------------------------------------ | ------------ |
| search_document                                          | Same-row name/description or plain_text   | Stored generated value using explicit simple configuration         | AP-02, AP-09 |
| post_revisions.plain_text                                | Validated rich text                       | Extract at revision creation in the same write                     | AP-09        |
| agent_runs counters                                      | Accepted reservations and run transitions | Update under the same fenced state change as the counted operation | AP-06        |
| plan_stops and stop_selections copied release/place keys | Parent revision and stop                  | Composite FKs prevent drift                                        | AP-07        |

## Design Patterns

| Pattern                                            | Tables / Entities                    | Invariant / Trade-Off                                                                                                                                                                                                                   | Supports            |
| -------------------------------------------------- | ------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------- |
| Immutable release and atomic active pointer        | Checked data tables                  | Seed script parses and validates records, writes relational rows, verifies source coverage and hashes, then publishes atomically. Failed imports preserve the current release. Never replace published facts under an existing version. | BR-03, BR-10        |
| Immutable saved edition and reviewed post revision | plan_revisions, post_revisions       | Readers follow current pointers. Keep exact historical rows for reports and moderation.                                                                                                                                                 | BR-09, BR-11, BR-12 |
| Ordered children                                   | plan_stops, place_photos, candidates | Unique position within parent scope. Replace order atomically when reordering.                                                                                                                                                          | AP-02, AP-06, AP-07 |
| Versioned structured payload                       | run_checkpoints, post_revisions      | JSONB holds bounded continuation or rich text structure; validate shape and version outside relational core.                                                                                                                            | AP-06, AP-09        |

A draft referenced by a run is frozen as its input revision. Input edits create a new draft revision. Run checkpoints hold continuation state, and completed stage output becomes the current draft only if the input revision is still current. Published editions never serve as mutable drafts.

## Transactions and Concurrency

| Operation                            | Invariant / Atomic Boundary | Isolation      | Concurrency Control                                                                                                                                     | Retry / Failure                                                                                                            |
| ------------------------------------ | --------------------------- | -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| Register / link identity             | BR-19                       | Read committed | Unique canonical email and provider subject; link only from an authenticated account                                                                    | A concurrent registration or provider collision fails without merging accounts                                             |
| Activate / suspend                   | BR-01–02                    | Read committed | Lock account before invitation/refresh-family changes                                                                                                   | Expired or used tokens cannot activate; revoked token families stay revoked                                                |
| Publish checked release              | BR-03                       | Read committed | Serialize on current pointer; compare expected release                                                                                                  | Existing version with different digest fails                                                                               |
| Start / join / change budget         | BR-05, BR-14                | Read committed | Group and quota locks, membership check, unique idempotency key                                                                                         | Retry matching input without quota duplication                                                                             |
| Run dispatch / confirm               | BR-07–08                    | Read committed | Lock run, reserve budget and advance fence before external work; checkpoint only with current fence                                                     | Stale worker results ignored. Pending uncertain external calls count against limits. No DB transaction spans remote calls. |
| Save / Update                        | BR-06, BR-09–10, BR-14      | Read committed | Validate outside transaction; then lock authority rows and compare plan, group budget and active release revisions and evidence validity before publish | Changed costs or warnings require explicit resubmission. Conflicts preserve current publication.                           |
| Review / report / social interaction | BR-04, BR-11–12             | Read committed | Verify eligibility and visibility in the mutation transaction                                                                                           | Reject stale visibility and unauthorized references                                                                        |
| Moderate or edit                     | BR-12                       | Read committed | Lock post and compare revision; append event atomically                                                                                                 | Re-review after newer edit                                                                                                 |

## Security and Data Protection

### Roles and Privileges

| Role                          | Principal                    | Allowed Scope / Operations                                                                     | Enforcement Boundary                                                                             |
| ----------------------------- | ---------------------------- | ---------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| Member / Business / Admin     | Authenticated account        | Member planning and activity, business-owned promotions, administrator operations as specified | Verified access JWT, current account eligibility, resource authorization and explicit scoped SQL |
| Application and Worker        | Backend principals           | Module-specific reads and writes as practical; workers only receive bounded job inputs         | Runtime grants separate from migration and seed owners                                           |
| Migration / Checked Publisher | Controlled release operation | Schema evolution and unpublished checked facts respectively                                    | Separate credentials; no public DB access                                                        |

### Sensitive Data

| Table.Column                                                                                            | Classification                           | Protection                                                                                                      | Query Impact                                |
| ------------------------------------------------------------------------------------------------------- | ---------------------------------------- | --------------------------------------------------------------------------------------------------------------- | ------------------------------------------- |
| accounts.email, member_interests, group_memberships.cap_vnd and private plans                           | Private account or trip data             | Scoped access, no member names or emails in model inputs or logs; fake participant labels                       | Exact email and approved admin filters only |
| accounts.password_hash, refresh_tokens.token_digest and invitation digests                              | Credentials and bearer-token derivatives | Adaptive password hash; hash high-entropy links/refresh tokens; least privilege                                 | Digest equality                             |
| external_identities.issuer/subject                                                                      | Private identity link                    | Verify provider issuer, subject and token claims server-side; no provider access or refresh token storage       | Issuer/subject key                          |
| post_revisions.body, post_comments.body, stop_reports, companion_reports, run_checkpoints.state_payload | Untrusted content / possibly private     | Bound and sanitize per surface, redaction and restricted access; no raw prompts or tool bodies in observability | Search only permitted post text             |

### JWT lifecycle

Access JWTs are short lived and validated for signature, issuer, audience, type and expiration. Store no access JWT or signing keys in PostgreSQL. Each protected request resolves account and family status so logout, suspension and refresh reuse stop subsequent use immediately. Refresh JWTs use a distinct token type and audience, a unique JTI and family identifier. Keep only the digest and lifecycle metadata for each refresh token. On refresh, lock the account and family, verify the presented token, consume its row and issue one successor atomically. Reuse of a consumed token revokes the family. Serialize refresh calls on the client to avoid false reuse detection. A failed response after commit may require sign-in. Keep consumed token rows until the family can no longer authenticate and protect cookie transport with applicable CSRF controls. Token durations follow the auth feature policy.

### Media references

Store one nullable R2 object key for each account avatar. Resolve the serving URL on read without persisting expiring URLs. Each checked photo uses a separate ordered row with a stable asset reference, source URL, attribution and alt text. This supports individual image provenance, reorder and historical versions without repeating arrays or embedding bytes. Checked media may use a durable approved external URL when the source requires it.

## Data Lifecycle

| Table                                     | History / Audit                                             | Delete / Restore                                                                                            | Retention / Archive                                            |
| ----------------------------------------- | ----------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------- |
| Checked data tables                       | Immutable releases and provenance                           | Keep referenced releases; no cascade from release or stable identity                                        | Operational retention beyond referenced releases not specified |
| Account, refresh families and invitations | Status and token lifecycle                                  | Suspension retains product data while blocking access. Revoke refresh families and revoke or consume links. | Expired token and account erasure policies not specified       |
| Plan, agent and report records            | Accepted revision, validation basis and stop/run provenance | Keep referenced history; prune unreferenced transient checkpoints only after terminal state                 | Draft, evidence and archive durations not specified            |
| Post and moderation                       | Exact reviewed revisions and decisions                      | Withdrawal/removal hides without deleting history                                                           | Not specified                                                  |
| Matching                                  | Current consent, directed blocks and restricted reports     | Opt-out or block takes effect on new responses; no persisted match scores in initial design                 | Report retention not specified                                 |

- **PostgreSQL:** Store accepted inputs and outcomes, resumable checkpoints, execution counters and comparison events. Retain tool names, argument validity, repair numbers and violation codes for report investigation. The retention period is not specified and must cover the investigation lifecycle. Enforce execution limits with durable counters or the provider cap.
- **Grafana:** Store correlated logs and traces, including run ID, call duration, model, token usage and cost. Record aggregate operational metrics and alert evidence as described in system design §8.3. Do not use run IDs as metric labels.
- **Evaluation:** Keep fresh official JSONL and scorer outputs outside the production database.

Redact sensitive information from stored evidence and telemetry.
