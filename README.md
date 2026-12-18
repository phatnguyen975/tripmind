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

**Run the agent on a file of requests.** This is the agent command for the held-out run. Download the Go modules while the network is available, then build the runner from the repository root:

```sh
go -C apps/backend mod download
go -C apps/backend build -o bin/tripmind-eval ./cmd/eval
```

Put the four variables of `marking.env` in the environment: `AGENT_MODEL_ENDPOINT`, `AGENT_MODEL_ID`, `AGENT_MODEL_API_KEY` and `AGENT_MODEL_PROFILE_VERSION`. Then run from the repository root:

```sh
apps/backend/bin/tripmind-eval --data <data-folder> --requests <requests.jsonl> --calendar data/vn-public-holidays/2026/holidays-VN-2026-r1.json --calendar data/vn-public-holidays/2027/holidays-VN-2027-r1.json --out <new-output-folder>
```

`--data` is the published data folder, including its `weather.json`, and `--requests` is the requests file. The two calendars cover trip dates in 2026 and 2027. The runner plans the requests one at a time and writes `plans.jsonl` and `tool-log.jsonl` to the output folder, which must not exist yet. After the build, the only host the run needs is the model host `api.xah.io`, which serves `AGENT_MODEL_ENDPOINT` (`https://api.xah.io/v1/chat/completions`). [PA4.md](PA4.md#model-host) gives the details. For the development set, use `--data tests/evaluation/dev-data --requests tests/evaluation/travel-eval/dev-set/requests.jsonl`.

**Model and cost.** The submitted agent uses `phamhuyhoang28072005/gemini-3.8-flash-high`. One CI evaluation of the 12 development and 10 project-owned requests reported 212,444 input and 130,275 output tokens. At the published price, one CI run costs at least about 515 VND, as [PA4.md](PA4.md#cost-of-one-ci-run) shows.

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
