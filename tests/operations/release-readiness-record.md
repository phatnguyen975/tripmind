# Release Readiness Record (`FEAT-013-T06`, `FR-020`)

- **Candidate Revision (Git SHA):** `a43de89ad7df8a49c589ed2b53d9998412cbb67b` (`a43de89a`)
- **Recorded Date (UTC):** `2026-12-23`
- **Web Origin (Cloudflare Pages):** `https://tripmind-5bn.pages.dev`
- **Backend Origin (Render, auto-deploy on `main`):** `https://tripmind-backend-ioks.onrender.com`
- **Observability (Grafana Cloud):** `https://loyalswamp1545.grafana.net`
- **Data / Calendar / Migration:** `hcm-r9` / `holidays-VN-2026-r1.json`, `holidays-VN-2027-r1.json` / `00020_companion_matching.sql`
- **Model:** `levuphong2909` (`levuphong2909/gemini-3.8-flash-high`)

## 1. Acceptance Evidence Summary

| Check                                                                  | AC                     | Status                 | Evidence Reference                                                                                                             |
| ---------------------------------------------------------------------- | ---------------------- | ---------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| Public HTTPS origins & CORS restriction                                | AC-001                 | Verified               | `PA3.md`, `PA4.md`, `PA5.md` (`Origin: https://tripmind-5bn.pages.dev` ↔ Render backend)                                       |
| Web / Backend revision parity                                          | AC-019                 | Verified (mechanism)   | `GET /version` with `Cache-Control: no-store` and `ReleaseRevisionIndicator` in `apps/web`                                     |
| Role journeys, cross-role denials & `no-store`                         | AC-006                 | Verified (demo/test)   | `PA3.md`, `PA4.md`, `PA5.md` (member, business, admin demo accounts)                                                           |
| Credential scan in served JS & repo                                    | AC-024                 | Verified               | `PA4.md` (0 key matches in deployed Cloudflare Pages JS bundle) + `gitleaks` pre-commit hook                                   |
| Capacity bounds (`AGENT_PROCESSING_LIMIT=2`, `AGENT_PENDING_LIMIT=20`) | AC-017                 | Verified (normal load) | `docs/observability/README.md` (30 deployed agent runs; `0` limit exits, errors, or timeouts)                                  |
| CI gate & `AGENT_EVAL_ENABLED`                                         | AC-015, AC-016         | Gate active; evaluation off since 2026-12-21 | `tests/operations/README.md`, `tests/operations/deployment-and-recovery.md`                                                    |
| Observability, SLO, spend cap & alert history                          | AC-010..AC-014, AC-026 | Completed              | `docs/observability/README.md`, `docs/observability/grafana/`, 13 screenshots under `docs/observability/evidence/screenshots/` |
| Readiness invalidated on stale/missing evidence or mismatched revision | AC-018, AC-020, AC-021 | Enforced by record     | Bound strictly to `a43de89a` above                                                                                             |
| Public exposure & Agent Mode authorization boundary                    | AC-022, AC-023         | Noted                  | Separate human authorization applies to public production changes                                                              |

## 2. External Provider Qualification (`FR-009`, `BR-009`, `AC-030`)

| Service         | Provider                                  | Status                     | Notes                                                                           |
| --------------- | ----------------------------------------- | -------------------------- | ------------------------------------------------------------------------------- |
| Model provider  | `levuphong2909` (`gemini-3.8-flash-high`) | Qualified                  | 30 live runs, ~0.0003 USD/plan, cap 1 USD/day (`docs/observability/README.md`)  |
| Weather source  | Open-Meteo                                | Qualified (course project) | Free tier; commercial key required before any commercial public launch          |
| Database        | Neon PostgreSQL 18                        | Qualified                  | Active hosted database with migrations through `00020_companion_matching.sql`   |
| Backend host    | Render                                    | Qualified                  | `https://tripmind-backend-ioks.onrender.com` (auto-deploy on `main`)            |
| Static web host | Cloudflare Pages                          | Qualified                  | `https://tripmind-5bn.pages.dev`                                                |
| Media storage   | Cloudflare R2                             | Qualified                  | Public HTTPS origin serving place/promotion/avatar images                       |
| Account email   | Gmail API (OAuth 2.0)                     | Qualified                  | Real email delivery configured on Render                                        |
| Map tiles       | OpenStreetMap                             | Qualified                  | Standard tile URL configured via `VITE_MAP_TILE_URL` with attribution           |
| Monitoring      | Grafana Cloud                             | Qualified                  | `https://loyalswamp1545.grafana.net` with dashboard, alerts, and 13 screenshots |

## 3. Known Limitations & Notes

- Live destructive rehearsals (migration failure, incompatible rollback + Neon restore, mid-run restart) were intentionally deferred for cloud stability, as recorded in `FEAT-013-T04`.
- Open-Meteo free tier is acceptable for this course project deployment; commercial licensing applies only if moved to commercial production.
