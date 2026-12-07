# Travel Groups Journeys — Manual Accessibility and Release Sign-Off

This record supports **FEAT-003-T09.8** (Engineering keyboard, screen-reader, touch and clipboard confirmation) and **FEAT-003-T09.9** (Operations confirmation on an authorized isolated release candidate) under [issue #174](https://github.com/phatnguyen975/tripmind/issues/174).

> **Confidentiality Rule:** Never record passwords, access tokens, refresh cookies, invitation tokens or full invitation links in this file, in issue comments or in retained artifacts. Refer to a link as "the copied link". Record a cap or budget only as the synthetic amount used below. Use synthetic accounts only and keep unfinished behavior confined to isolated environments.

## Synthetic Data

Use four active synthetic member accounts named **Linh**, **Minh**, **An** and **Bao**, plus one **administrator**. Linh organizes the group **Saigon Weekend**. Minh and An join through the copied link. Bao never joins. Use these amounts: group budget 4,000,000 VND changed to 3,000,000 VND, Minh's cap 900,000 VND changed to 800,000 VND, and An's cap 600,000 VND.

## Part 1 — Keyboard, Screen-Reader, Touch and Clipboard Sign-Off (FEAT-003-T09.8)

**Responsible Verifier:** `tiennt220805` (Engineering)

### Setup

Run the full-stack journey harness, or start an isolated backend (`go run ./cmd/server` in `apps/backend/`, with migrations applied to a disposable PostgreSQL 18 database) and the web app (`npm run dev` in `apps/web/`). Seed the synthetic accounts. Open the web app in Chromium on a desktop for the keyboard and screen-reader passes, and on a touch device (or a touch-enabled browser on a phone or tablet) for the touch pass. Use each member in a separate browser profile or device.

Repeat Part 1 in **Vietnamese** and in **English**, using the language selector in the header.

### Procedure and Expected Results

Complete each journey first using the **keyboard only** (`Tab`, `Shift+Tab`, `Enter`, `Space`, `Escape`), then with a **screen reader**, then by **touch**:

1. **Create a group (`/groups` → `/groups/{groupId}`):** As Linh, open **Your Groups** from the header, open **Create group**, enter " Saigon Weekend " and submit.
   - Expected: The dialog opens with focus in the name field, and `Escape` returns focus to **Create group**. After submission the group page opens with its heading focused and announced. The page shows Linh as organizer and only member, with no budget, cap or live link.
2. **Issue and copy the link (`/groups/{groupId}`):** As Linh, open **Create invitation link**, keep the preselected expiry, create the link, select **Copy link**, then **Done**.
   - Expected: The expiry choice is announced as a group with the preselected option. "Your invitation link is ready", the link field and "Link copied." are announced. The **real system clipboard** holds the link: paste it into another application to confirm. After **Done**, focus returns to the link control and the card announces when the link expires.
3. **Join from the copied link (`/join` → `/signin` → `/join` → `/groups/{groupId}`):** On Minh's device, signed out, open the pasted link, sign in, then join. Repeat for An while already signed in.
   - Expected: The signed-out prompt shows no group details. After sign-in the preview heading "Join Saigon Weekend?" is focused and announced with the member count. **Join group** opens the group and "You joined Saigon Weekend." is announced. The address bar never shows the link fragment after the page loads.
4. **Set and change the budget (`/groups/{groupId}`):** As Linh, set the budget to 4,000,000 VND, then change it to 3,000,000 VND.
   - Expected: The amount field is focused when the dialog opens, its label and hint are announced, the formatted preview updates, a saved budget is announced, and focus returns to the budget control.
5. **Set, change and remove one's own cap (`/groups/{groupId}`):** As Minh, set 900,000 VND, change it to 800,000 VND, then remove and set it again. As An, set 600,000 VND.
   - Expected: Each save and removal is announced, and focus returns to the cap control. Linh's page announces the lowest cap of 600,000 VND with the note that the setter is not shown, and no member's name is read with any cap.
6. **Read the trip card (`/groups/{groupId}`):** As Minh, read **Group trip**.
   - Expected: Linh, Minh and An are each announced as selected by default, "Every member is available." is read, and the applied budget and lowest cap are announced.
7. **Revoke the link (`/groups/{groupId}`):** As Linh, open **Revoke link**, cancel once, then revoke.
   - Expected: The dialog opens with focus on **Cancel**, `Escape` and **Cancel** return focus to **Revoke link**, and revocation is announced. Opening the old copied link as Bao shows the unusable-link message.

For the **touch** pass, every control above must be reachable and operable without hover, every dialog must scroll when it is taller than the screen, and the page must not scroll sideways.

### Keyboard, Screen-Reader, Touch and Clipboard Result Table

**Run record (2026-12-07):**

- **Candidate:** branch `feat/FEAT-003-T09-real-boundary-verification` at `7ac5c30`, served by the local journey harness (real Go API, disposable PostgreSQL 18) and Vite.
- **Browser:** headed Chromium 159.0.8154.6 driven by Playwright 1.65.1 on macOS 26.6.2.
- **Keyboard only:** controls were reached with `Tab` and activated with `Enter` or `Escape` only, recording the number of `Tab` presses and a visible focus ring at every step. Reviewed by `tiennt220805`.
- **Screen reader:** VoiceOver on macOS 26.6.2 with the same Chromium, driven by keyboard at about three seconds per step. `tiennt220805` listened to both languages and confirmed every announcement, and read the Spending limits and Group trip cards with the VoiceOver cursor.
- **Touch device:** Chromium emulation of iPhone 13 with `tap()`, not a physical device. Accepted by the verifier as an override on #240.
- **Real clipboard:** after **Copy link**, the macOS system clipboard (`pbpaste`) matched the dialog link in all six runs, and the pasted link opened `/join` for Minh. The link is never recorded.
- **Evidence:** 148 steps with screenshots (invitation link masked), focus, live-region text and overflow checks were reviewed by `tiennt220805`. No step failed and no page scrolled sideways.

| Journey                    | Target              | Mode or Assistive Technology                   | Language   | Outcome | Notes                                 |
| -------------------------- | ------------------- | ---------------------------------------------- | ---------- | ------- | ------------------------------------- |
| Create a group             | `/groups`           | Keyboard only                                  | Vietnamese | Pass    | Verified 2026-12-07 by tiennt220805   |
| Create a group             | `/groups`           | Keyboard only                                  | English    | Pass    | Verified 2026-12-07 by tiennt220805   |
| Create a group             | `/groups`           | VoiceOver, macOS 26.6.2, Chromium 159          | Vietnamese | Pass    | Listened 2026-12-07 by tiennt220805   |
| Create a group             | `/groups`           | VoiceOver, macOS 26.6.2, Chromium 159          | English    | Pass    | Listened 2026-12-07 by tiennt220805   |
| Create a group             | `/groups`           | Emulated iPhone 13 (override)                  | Vietnamese | Pass    | Verified 2026-12-07 by tiennt220805   |
| Issue and copy the link    | `/groups/{groupId}` | Keyboard only                                  | Vietnamese | Pass    | Preselected expiry "7 ngày"           |
| Issue and copy the link    | `/groups/{groupId}` | Keyboard only                                  | English    | Pass    | Verified 2026-12-07 by tiennt220805   |
| Issue and copy the link    | `/groups/{groupId}` | VoiceOver, macOS 26.6.2, Chromium 159          | Vietnamese | Pass    | Listened 2026-12-07 by tiennt220805   |
| Issue and copy the link    | `/groups/{groupId}` | VoiceOver, macOS 26.6.2, Chromium 159          | English    | Pass    | Listened 2026-12-07 by tiennt220805   |
| Issue and copy the link    | `/groups/{groupId}` | Emulated iPhone 13 (override)                  | Vietnamese | Pass    | Verified 2026-12-07 by tiennt220805   |
| Real clipboard paste       | Copied link         | macOS system clipboard (`pbpaste`)             | Vietnamese | Pass    | Matched; opened `/join` for Minh      |
| Real clipboard paste       | Copied link         | macOS system clipboard from emulated iPhone 13 | English    | Pass    | Matched; no physical phone clipboard  |
| Join from the copied link  | `/join`, `/signin`  | Keyboard only                                  | Vietnamese | Pass    | No fragment after load                |
| Join from the copied link  | `/join`, `/signin`  | Keyboard only                                  | English    | Pass    | Verified 2026-12-07 by tiennt220805   |
| Join from the copied link  | `/join`, `/signin`  | VoiceOver, macOS 26.6.2, Chromium 159          | Vietnamese | Pass    | Listened 2026-12-07 by tiennt220805   |
| Join from the copied link  | `/join`, `/signin`  | VoiceOver, macOS 26.6.2, Chromium 159          | English    | Pass    | Listened 2026-12-07 by tiennt220805   |
| Join from the copied link  | `/join`, `/signin`  | Emulated iPhone 13 (override)                  | English    | Pass    | Verified 2026-12-07 by tiennt220805   |
| Set and change the budget  | `/groups/{groupId}` | Keyboard only                                  | Vietnamese | Pass    | Verified 2026-12-07 by tiennt220805   |
| Set and change the budget  | `/groups/{groupId}` | VoiceOver, macOS 26.6.2, Chromium 159          | English    | Pass    | Also passed in Vietnamese             |
| Set and change the budget  | `/groups/{groupId}` | Emulated iPhone 13 (override)                  | Vietnamese | Pass    | Verified 2026-12-07 by tiennt220805   |
| Set, change and remove cap | `/groups/{groupId}` | Keyboard only                                  | English    | Pass    | Also passed in Vietnamese             |
| Set, change and remove cap | `/groups/{groupId}` | VoiceOver, macOS 26.6.2, Chromium 159          | Vietnamese | Pass    | Also passed in English                |
| Set, change and remove cap | `/groups/{groupId}` | Emulated iPhone 13 (override)                  | English    | Pass    | Verified 2026-12-07 by tiennt220805   |
| Read the trip card         | `/groups/{groupId}` | VoiceOver cursor, macOS 26.6.2, Chromium 159   | Vietnamese | Pass    | Read by tiennt220805                  |
| Read the trip card         | `/groups/{groupId}` | VoiceOver cursor, macOS 26.6.2, Chromium 159   | English    | Pass    | Read by tiennt220805                  |
| Revoke the link            | `/groups/{groupId}` | Keyboard only                                  | Vietnamese | Pass    | Opens on Cancel; Escape returns focus |
| Revoke the link            | `/groups/{groupId}` | VoiceOver, macOS 26.6.2, Chromium 159          | English    | Pass    | Also passed in Vietnamese             |
| Revoke the link            | `/groups/{groupId}` | Emulated iPhone 13 (override)                  | Vietnamese | Pass    | Verified 2026-12-07 by tiennt220805   |

**Confirmation to post on issue #174 for FEAT-003-T09.8:** Post a comment on `#174` stating that the keyboard, screen-reader, touch and real-clipboard checks passed for all seven journeys in Vietnamese and English. Name each screen reader, browser and touch device. Link the commit that records the completed table, and record no token, link or credential.

---

## Part 2 — Isolated Release Candidate Sign-Off (FEAT-003-T09.9)

**Responsible Verifier:** `tiennt220805` (Operations)

### Environment Metadata

- **Deployed Revision:** `3f381b2` (branch `feat/FEAT-003-T09-real-boundary-verification`, which contains `main` at `b3f85c5`)
- **Environment:** local isolated environment on the verifier's machine, used under the team decision and override recorded on #241 because no hosted release environment exists yet. Docker network `t099`; the API on `127.0.0.1:18080`; an nginx 1.27 reverse proxy with caching on `127.0.0.1:18081` in front of it; Vite on `127.0.0.1:4173` calling the API through the proxy. Nothing was reachable from outside the machine, and everything was removed afterwards.
- **Database:** PostgreSQL 18.7 in Docker, database `tripmind` owned by the migration role `tripmind_migrator`; the API connected as the application role `tripmind_app` (neither role is a superuser or can create roles or databases).
- **Verifier:** `tiennt220805`
- **Date:** 2026-12-07

### Exposure Boundary

Before starting, confirm that the candidate runs only in the authorized isolated environment and that no public route, header link or DNS entry exposes Travel Groups. Merge and public exposure need separate release authorization. Record the confirmation in the table below.

### Procedure and Expected Results

1. **Migration applied (`00007_travel_groups.sql`):** From `apps/backend/`, with `DATABASE_URL` set to the candidate database, run `GOOSE_DRIVER=postgres GOOSE_DBSTRING="$DATABASE_URL" goose -env none -dir db/migrations status`.
   - Expected: Every migration up to and including `00007_travel_groups.sql` is applied.
2. **Application role privileges:** As a database operator, run the query below and replace `<application-role>` with the role the API connects as.

   ```sql
   SELECT table_name, string_agg(privilege_type, ', ' ORDER BY privilege_type) AS privileges
   FROM information_schema.role_table_grants
   WHERE grantee = '<application-role>'
     AND table_name IN ('travel_groups', 'group_memberships', 'group_invitations', 'group_invitation_attempt_windows')
   GROUP BY table_name
   ORDER BY table_name;
   ```

   - Expected: The application role holds only the privileges the Travel Groups operations need on these four tables (`SELECT`, `INSERT`, `UPDATE` and `DELETE` where the operations use them). It holds no `TRUNCATE`, `REFERENCES`, `TRIGGER` or ownership.

3. **Invitation limit settings:** Read the deployed values of `GROUP_INVITATION_ATTEMPT_WINDOW_MINUTES`, `GROUP_INVITATION_PREVIEW_MAX_ATTEMPTS` and `GROUP_INVITATION_JOIN_MAX_ATTEMPTS` from the environment's configuration, not from a running process dump.
   - Expected: Each value is either unset, which uses the defaults of 15 minutes, 30 previews and 10 joins, or a whole number in the documented range that the team intends for release.
4. **Browser journeys:** With separate member sessions, run the Part 1 journeys 1 to 7 once in the candidate's browser build.
   - Expected: Each journey completes as described in Part 1.
5. **Postman CLI:** Create a Postman environment file outside the repository with `baseUrl`, `webOrigin`, `controlUrl` and `password` for the candidate, so the synthetic password stays out of command arguments and tracked files. From `docs/contracts/`, run `npm exec --no -- postman collection run tests/api/groups/travel-groups.postman_collection.json -e <path-to-environment-file>`. The synthetic accounts must use the collection's emails. The folder "Requesters outside the Group" suspends Minh through `controlUrl`; if the candidate has no isolated control server, those three requests fail. Record them as not run and confirm instead in step 4 that an existing session of a suspended member is denied.
   - Expected: Every assertion passes, including the denials for non-members, non-organizers and another member's cap, and `Cache-Control: no-store` on every Travel Groups response.
6. **Shared caches:** Request a protected group response twice through the deployed edge (CDN, proxy or load balancer) with two different members' tokens.
   - Expected: Each response carries `Cache-Control: no-store`, no `Age` or cache-hit header appears, and the second member never receives the first member's response.
7. **Logs and traces:** After steps 4 to 6, search the environment's log store for the issued tokens, the copied links and the synthetic cap amounts 800000 and 600000.
   - Expected: No usable token or link and no member's cap appears. If the environment collects traces, the same holds for span names and attributes.

### Release Verification Result Table

**Accepted gap:** these results come from the local isolated environment described above, not from Neon, Render and Cloudflare Pages. They show that the code works with a least-privilege application role and behind a caching proxy. Check the privileges, invitation settings, edge caching and log handling again on the hosted release environment once it exists.

| Handoff                             | Service Used (Real / Controlled)                    | Synthetic Account Outcome | Notes                                                                                                                                                                                                                                                                                                                         |
| ----------------------------------- | --------------------------------------------------- | ------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Exposure boundary confirmed         | Local isolated environment (team decision on #241)  | Pass                      | Loopback only; containers, network and processes removed after the run                                                                                                                                                                                                                                                        |
| Migration `00007_travel_groups.sql` | Local PostgreSQL 18.7, `goose` v3.30.1              | Pass                      | `goose up` as `tripmind_migrator` applied 00001–00008; `goose status` lists all as applied                                                                                                                                                                                                                                    |
| Application role privileges         | Local PostgreSQL 18.7                               | Pass                      | `tripmind_app`: `INSERT, SELECT, UPDATE` on `travel_groups`, `group_memberships`, `group_invitations`; `DELETE, INSERT, SELECT, UPDATE` on `group_invitation_attempt_windows`; no `TRUNCATE`, `REFERENCES`, `TRIGGER` or ownership. Derived from `db/queries/groups`; proven sufficient by the browser and Postman rows below |
| Invitation limit settings           | Local API configuration                             | Pass                      | All three `GROUP_INVITATION_*` unset, so the defaults apply: 15-minute window, 30 previews, 10 joins                                                                                                                                                                                                                          |
| Browser journeys 1 to 7             | Local web, API as `tripmind_app`, through the proxy | Pass                      | Keyboard-only run in Vietnamese, 25 of 25 steps; real macOS clipboard matched the copied link                                                                                                                                                                                                                                 |
| Postman CLI collection              | Local API as `tripmind_app`, through the proxy      | Pass                      | Environment file outside the repository; 51 requests, 173 assertions, 0 failed, including the suspension folder through a local control server                                                                                                                                                                                |
| Shared caches                       | nginx 1.27 with `proxy_cache` (controlled edge)     | Pass                      | Positive control: `/health` without `Cache-Control` was served from cache (`HIT`). Every Travel Groups response carried `Cache-Control: no-store` and was a `MISS` with no `Age`; Linh and Minh requesting the same URL each received their own view                                                                          |
| Logs and traces                     | API log, proxy access and error logs                | Pass                      | No 43-character invitation token, JWT, `join#` link, cap amount or password in any log; positive control: the acceptance request lines are present. Invitations are stored only as 32-byte digests. The API configures no tracer                                                                                              |

**Confirmation to post on issue #174 for FEAT-003-T09.9:** Post a comment on `#174` with the deployed revision, the isolated environment, which handoffs used real services and which were controlled, and the outcome of each row. Confirm that unfinished behavior stays in the authorized isolated environment pending separate release authorization. Record no token, link, credential or connection string.
