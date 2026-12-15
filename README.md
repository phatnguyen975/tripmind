# TripMind

TripMind is a web application for planning individual and group trips. It is designed to help travelers build itineraries around budgets, opening hours and travel times. Members can search checked places, form groups with spending caps, and plan a trip by hand or with an AI agent. The backend checks every schedule before it is saved.

## Prerequisites

- Git.
- Node.js 24.16.0 or later in the 24.x line, or Node.js 26 or later.
- The Go version in [apps/backend/go.mod](apps/backend/go.mod).
- Docker with Linux containers for PostgreSQL integration tests.
- Lefthook, Gitleaks and goimports for local Git hooks.

## Run Locally

From the repository root, install the web dependencies and start Vite. Open the URL that Vite prints.

```sh
npm --prefix apps/web ci
npm --prefix apps/web run dev
```

In a second terminal at the repository root, start the Go server. A request to `http://127.0.0.1:8080/health` returns `204 No Content`.

```sh
go -C apps/backend run ./cmd/server
```

## Agent and Evaluation

Agent Mode is off by default. To turn it on, set `AGENT_MODE_ENABLED=true` and the `AGENT_MODEL_*` settings on the backend, and build the web application with `VITE_AGENT_MODE=true`. The [backend guide](apps/backend/README.md) describes each setting. The model key stays in the backend.

**Run the agent on a file of requests.** Set `AGENT_MODEL_ENDPOINT`, `AGENT_MODEL_ID`, `AGENT_MODEL_API_KEY` and `AGENT_MODEL_PROFILE_VERSION`, then run from the repository root:

```sh
go -C apps/backend build -o bin/tripmind-eval ./cmd/eval

apps/backend/bin/tripmind-eval --data tests/evaluation/dev-data --requests tests/evaluation/travel-eval/dev-set/requests.jsonl --calendar data/vn-public-holidays/2026/holidays-VN-2026-r1.json --out <new-output-folder>
```

`--data` is the data folder, including its `weather.json`, and `--requests` is the requests file. The command writes `plans.jsonl` and `tool-log.jsonl` to the output folder, which must not exist yet.

**Model and cost.** The committed evaluation run used `gemini-3.5-flash-lite` on the Gemini free tier, so the billed cost of one plan is 0 USD. At the paid list rates read on 2026-12-15 (0.30 USD for 1,000,000 input tokens and 2.50 USD for 1,000,000 output tokens), its one completed plan would cost 25,361 × 0.30 / 1,000,000 + 1,546 × 2.50 / 1,000,000 = 0.011473 USD. The [evaluation guide](tests/evaluation/README.md#development-run) has the full result, which does not meet the scorer's bar.

**Place data.** The evaluation uses the product owners' data at [revision `50d277c`](https://github.com/DuyITLOR/ai-travel-planner/tree/50d277c/data), which has no `dataset.json`. The application's latest checked release in this repository is [`hcm-r9`](data/checked-data/hcm-r9/), with the same 150 place IDs.

## Verify Changes

Install the hook tools from the repository root and add the Go binary directory to your `PATH`. Go installs tools into `GOBIN` when set, or into `bin` under the directory reported by `go env GOPATH`.

```sh
go install github.com/evilmartians/lefthook/v2@v2.2.2
go install github.com/zricethezav/gitleaks/v8@v8.30.1
go install golang.org/x/tools/cmd/goimports@v0.53.0
```

From the repository root, run `lefthook install` to enable local hooks. Pre-commit checks the format of staged files and scans staged additions and modifications for secrets. Pre-push runs checks for the affected workspaces in the local checkout.

Run the checks for the area you change. Each guide gives the working directory, setup and commands.

- [Web Application](apps/web/README.md) for React checks, production build and Chromium.
- [Backend Application](apps/backend/README.md) for Go checks, PostgreSQL integration and migrations.
- [API Contracts](docs/contracts/README.md) for Scalar, live OpenAPI conformance and Postman scenarios.
- [Planning Data Operations](data/README.md) for data validation, media and release publication.
- [Holiday Calendar Tool](scripts/holidays/README.md) for preparing national holiday releases.

Application CI selects jobs for affected workspaces on pull requests to `main`, merge queue candidates and pushes to `main`. The CI gate checks the result of each selected job and the secret scan. See the [CI workflow](.github/workflows/ci-orchestration.yml) and [Test Strategy](docs/blueprint/test-strategy.md).

## Project Records

- [Product Proposal](docs/PROPOSAL.md), [Product Requirements](docs/PRD.md) and [Feature Catalog](docs/features/catalog.agenix.json)
- [System Design](docs/blueprint/system-design.md), [Technology Stack](docs/blueprint/tech-stack.md) and [Codebase Design](docs/blueprint/codebase-design.md)
- [Agent Instructions](AGENTS.md) and [Environment Record](environment.agenix.json)
