# TripMind — API Contracts

`openapi.yaml` is the source of truth for the consumer-facing HTTP API. Keep API paths and reusable components in the contract structure referenced by this entry file.

## Validate and Preview

Run these commands from the repository root:

| Command                    | Purpose                                             |
| -------------------------- | --------------------------------------------------- |
| `npm run openapi:validate` | Check OpenAPI syntax and specification conformance. |
| `npm run openapi:lint`     | Check contract conventions and lint rules.          |
| `npm run openapi:serve`    | Preview the OpenAPI document locally with Scalar.   |

Contract and API test guidance is in [`tests/README.md`](../../tests/README.md).
