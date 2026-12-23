# Deployment, Rollback, and Recovery Procedures

Target topology per [ADR 0011](../../docs/blueprint/decisions/0011-managed-service-placement.md):

- **Web:** Cloudflare Pages (static Vite bundle, `apps/web`) — `https://tripmind-5bn.pages.dev`.
- **Backend API & Executor:** Render (single Go web service, `apps/backend`, **auto-deploy enabled on `main`**) — `https://tripmind-backend-ioks.onrender.com`.
- **Database:** Neon PostgreSQL 18.
- **Media:** Cloudflare R2.
- **Observability:** Grafana Cloud — `https://loyalswamp1545.grafana.net`.

## 1. Deployment Record (`AC-003`)

Current recorded values from the repository and confirmed deployment topology:

| Field                      | Value / Source                                                                      |
| -------------------------- | ----------------------------------------------------------------------------------- |
| Release Revision (Git SHA) | `a43de89ad7df8a49c589ed2b53d9998412cbb67b` (`a43de89a`)                             |
| Checked-data release       | `hcm-r9` (`data/checked-data/hcm-r9`)                                               |
| Holiday calendar release   | `holidays-VN-2026-r1.json`, `holidays-VN-2027-r1.json` (`data/vn-public-holidays/`) |
| Model / profile version    | `levuphong2909` (`levuphong2909/gemini-3.8-flash-high`)                             |
| Latest migration           | `00020_companion_matching.sql` (`apps/backend/db/migrations/`)                      |
| Cloudflare Pages URL       | `https://tripmind-5bn.pages.dev`                                                    |
| Render API URL             | `https://tripmind-backend-ioks.onrender.com`                                        |
| Verified at (UTC)          | `2026-12-23`                                                                        |

## 2. Standard Deployment & Migration Precondition (`AC-003`, `AC-004`)

1. Verify CI checks passed for the target commit SHA (`Application CI Gate`).
2. Confirm database migration state before deployment:
   ```powershell
   cd apps/backend
   goose -env none -dir db/migrations validate
   goose -env none -dir db/migrations status
   ```
   (`GOOSE_DRIVER` and `GOOSE_DBSTRING` must point to the target Neon database.)
3. Apply pending migrations **before** promoting the new backend revision:
   ```powershell
   goose -env none -dir db/migrations up
   ```
4. **Migration precondition failure (`AC-004`):** If validation or `goose up` fails, **do not** promote/restart the Render service or deploy the new Cloudflare Pages build. Record the error (without secrets), verify `GET /version` still returns the previous running revision, and investigate.
5. Deploy the backend commit on Render and the matching frontend commit on Cloudflare Pages.
6. Verify revision alignment:
   - `GET <api-origin>/version` returns `Cache-Control: no-store` and the target Git SHA.
   - Footer release revision popover on the web app matches the backend SHA.

## 3. Compatible Rollback (`AC-028`)

Use only when the previous verified revision is **compatible** with the current Neon PostgreSQL schema.

1. Confirm no destructive/incompatible migration was applied since the previous verified revision.
2. In **Render Dashboard**, select the previous verified deploy and trigger **Rollback**.
3. If the web bundle also needs rollback, in **Cloudflare Pages Dashboard**, roll back to the matching deployment.
4. Verify:
   - `GET <api-origin>/version` reports the rolled-back revision SHA.
   - Role journeys (member / business / admin sign-in and core reads) succeed.
5. Update the deployment record noting the rollback target and reason.

## 4. Incompatible Rollback Refusal & Forward Recovery (`AC-029`)

Use when the current revision applied a migration that the previous revision cannot run on.

1. **Refuse rollback:** Do **not** trigger a Render rollback to the incompatible revision. Keep the current revision serving so schema and binary remain aligned.
2. **Assess Neon restore / forward recovery:**
   - Preferred for code defects: ship a forward-fix commit matching the current schema.
   - Required for data corruption or bad migration: use **Neon Point-in-Time Restore (PITR) / Branch Restore** to create a recovery branch from the timestamp immediately before the failing migration, verify integrity and migration state with `goose status`, then point `DATABASE_URL` to the verified database (or apply the forward-recovery migration) and redeploy.
3. Verify `GET <api-origin>/version`, migration state, and role journeys after recovery.

## 5. Restart Recovery (`AC-005`)

Verify that a backend restart mid-run does not lose pending Agent Mode work or create a duplicate run:

1. Start an Agent Mode planning run from the web app and note the `runId`.
2. While the run is active, trigger a manual restart of the **Render** backend service.
3. Confirm after restart:
   - The browser reconnects/reads saved status for the same `runId` without creating a second run.
   - Pending run state in PostgreSQL resumes or settles cleanly without duplicate side effects.

## 6. Rehearsal Record (`FEAT-013-T04`)

| Check                                                                        | AC     | Status               | Notes                                                                  |
| ---------------------------------------------------------------------------- | ------ | -------------------- | ---------------------------------------------------------------------- |
| Local vs CI command audit (`environment.agenix.json` ↔ `.github/workflows/`) | AC-015 | Completed            | Summarized in `tests/operations/README.md`                             |
| Missing evaluation secret fails CI printing name only                        | AC-016 | Verified in workflow | Implemented in `ci-eval.yml` (`Require the model settings`)            |
| Deployment with version record                                               | AC-003 | Completed            | Recorded in Section 1 (`a43de89a`, `hcm-r9`, `00020`, `levuphong2909`) |
| `AGENT_EVAL_ENABLED=true` & protected `main` required check                  | AC-015 | Completed            | Enabled by maintainer in GitHub settings                               |
