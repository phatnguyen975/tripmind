# FEAT-013 — API Contract Notes

The [OpenAPI document](../../contracts/openapi.yaml) owns the HTTP wire contract. FEAT-013 adds one unauthenticated operational read under the `System` tag and preserves the existing `/health` liveness endpoint unchanged. Behavior and acceptance stay in the [behavior specification](spec.md).

| Operation                                          | Contract                                                  | Spec                           |
| -------------------------------------------------- | --------------------------------------------------------- | ------------------------------ |
| `GET /version` — read deployed backend revision    | [version.yaml](../../contracts/paths/system/version.yaml) | FR-002, FR-005, FR-006, BR-001 |
| `GET /health` — check backend liveness (unchanged) | [health.yaml](../../contracts/paths/system/health.yaml)   | FR-017                         |

## Interface Decisions

- **Process-Only Metadata Without Datastore Reads:** `GET /version` returns build-time embedded metadata (`apiVersion`, `revision`, `shortRevision`, `builtAt`) without touching PostgreSQL or external providers. `apiVersion` (`major.minor.patch`) tracks HTTP contract compatibility across independently deployed web and backend builds, while `revision`/`shortRevision` trace each deployed commit. Deployed data release versions (`checkedDataRelease`, `holidayCalendarRelease`, `modelProfileVersion`, migration state) remain operator deployment records under `BR-001` rather than public unauthenticated response fields.
- **External Telemetry and Probing Boundaries:** Correlated logs, traces, and planner metrics (`FR-011`–`FR-014`) use OpenTelemetry OTLP export to Grafana Cloud, and external availability checks (`FR-017`) probe `GET /health` and the web origin from Grafana Cloud Synthetic Monitoring. These are externally owned protocols rather than TripMind HTTP endpoints.

## Compatibility

Adding `GET /version` under the existing `System` tag is strictly additive and backward-compatible. `GET /health` (`204 No Content`) and all existing product operations remain unchanged.

## Persistence Handoff

None. `FEAT-013` introduces no new PostgreSQL tables, columns, or migrations; operational logs, traces, metrics, and alert history are retained in Grafana Cloud, while `GET /version` serves build-time metadata.

## Conformance Handoff

| Behavior Acceptance | Contract Boundary to Exercise                                                                                                                                                              |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `AC-001`, `AC-013`  | `GET /health` returns `204` over HTTPS and CORS restricts browser API calls to `WEB_ORIGIN`.                                                                                               |
| `AC-004`, `AC-019`  | `GET /version` returns `200` with `Cache-Control: no-store`, valid `apiVersion`/`revision`/`shortRevision`/`builtAt`, matching the deployed build revision and unchanged on failed deploy. |
| `AC-023`            | `GET /version` response contains no credentials, internal hostnames, or environment configuration values.                                                                                  |
| `AC-027`            | After backend rollback, `GET /version` immediately reports the restored revision with `Cache-Control: no-store`.                                                                           |

Contract tests live under `docs/contracts/tests/contract/system/` and API scenarios under `docs/contracts/tests/api/system/`, run against an isolated backend per [docs/contracts/README.md](../../contracts/README.md).
