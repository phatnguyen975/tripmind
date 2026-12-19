# Agent planning evaluation

Use Node.js 22 or later. The examples run from the repository root on Windows or Linux.

## Directory layout

```text
tripmind/
├── .agenix/evaluation/runs/dev-local/  # Example local run, ignored by Git
│   └── out/
│       ├── plans.jsonl                 # Written by the agent runner
│       ├── tool-log.jsonl              # Written by the agent runner
│       └── report.json                 # Written by the scorer when requested
├── data/checked-data/hcm-r1/           # TripMind's versioned product data
└── tests/
    └── evaluation/
        ├── README.md                   # This guide
        ├── dev-data/                   # Published development inputs, kept byte for byte
        │   ├── places.json
        │   ├── menu_items.json
        │   ├── travel_time_matrix.json
        │   └── weather.json
        ├── dev-run/                    # Retained real-model run and its report
        ├── project-set/                # TripMind's own requests, kept apart from the published ones
        │   ├── requests.jsonl          # Ten requests in the published format
        │   ├── cases.json              # Version, input hashes and purpose of each case
        │   └── data/                   # Published dataset files and weather written for the cases
        └── travel-eval/
            ├── eval.mjs                # Published scorer
            ├── dev-set/                # Published requests and matching frozen weather
            └── fixtures/               # Fictional data and sample output for a smoke test
```

Keep the published bundle intact. Use a separate run directory for each new execution to preserve its outputs for review. Replace `dev-local` in the examples with the name of your run directory.

## Published reference

- [Scorer README](travel-eval/README.md) defines the input and output formats, validation rules, and exit codes. Use its [shared-data section](travel-eval/README.md#the-product-owners-data) for development and held-out runs.
- [Development set README](travel-eval/dev-set/README.md) describes the 12 requests, the expected dataset revision, and their matching frozen weather.
- [Fixtures README](travel-eval/fixtures/README.md) describes the fictional dataset. Its sample [plan output](travel-eval/fixtures/example/plan.jsonl) and [tool log](travel-eval/fixtures/example/tool-log.jsonl) are useful for a scorer smoke test.

## Check the bundled example

```text
node tests/evaluation/travel-eval/eval.mjs --data tests/evaluation/travel-eval/fixtures --requests tests/evaluation/travel-eval/fixtures/example/request.jsonl --plans tests/evaluation/travel-eval/fixtures/example/plan.jsonl --tools tests/evaluation/travel-eval/fixtures/example/tool-log.jsonl
```

The example uses fictional data and exercises the scorer only.

## Prepare a development run

The published development inputs are committed in [`dev-data/`](dev-data/), so a checkout needs no download. `places.json`, `menu_items.json` and `travel_time_matrix.json` come from the product owners' repository, [DuyITLOR/ai-travel-planner at revision 50d277c](https://github.com/DuyITLOR/ai-travel-planner/tree/50d277c/data). `weather.json` is a copy of `travel-eval/dev-set/weather.json`. Do not edit these files: official evidence requires the original bytes, and a backend test pins their SHA-256 values. TripMind's `hcm-r1` is useful for local compatibility checks. For another request set, use a separate data folder with its corresponding weather file.

1. Create the run directory `.agenix/evaluation/runs/dev-local/`. Leave `out/` absent so the runner can reserve a fresh output directory.
2. Check the data. `--check-data` exits before loading requests or scoring a plan.

```text
node tests/evaluation/travel-eval/eval.mjs --data tests/evaluation/dev-data --check-data
```

3. Build the runner. Build it in a Git checkout, because it records the revision it was built from. On Windows, use `-o bin/tripmind-eval.exe`.

```text
go -C apps/backend build -o bin/tripmind-eval ./cmd/eval
```

4. Set the model settings described for the [Evaluation Runner](../../apps/backend/README.md#evaluation-runner), then run it on the published requests.

```text
apps/backend/bin/tripmind-eval --data tests/evaluation/dev-data --requests tests/evaluation/travel-eval/dev-set/requests.jsonl --calendar data/vn-public-holidays/2026/holidays-VN-2026-r1.json --out .agenix/evaluation/runs/dev-local/out
```

The runner creates `out/`, writes `plans.jsonl` and `tool-log.jsonl`, and writes `manifest.json` last. Its exit `0` means the batch is complete, `1` means it is incomplete and `2` means it was rejected before planning. The [Evaluation CLI contract](../../docs/features/FEAT-007/evaluation-cli-contract.md#command-and-configuration) defines the arguments and outputs.

## Run and score one request

Build the runner and configure the model as above. The helper selects one exact request ID, runs the Go executable once, then scores the same JSONL row with the published scorer. This command contacts the configured model.

```text
node tests/evaluation/run-one.mjs apps/backend/bin/tripmind-eval d01 tests/evaluation/travel-eval/dev-set/requests.jsonl tests/evaluation/dev-data data/vn-public-holidays/2026/holidays-VN-2026-r1.json --debug
```

Use `apps/backend/bin/tripmind-eval.exe`. Omit `--debug` for standard diagnostics. From the repository root, the helper writes a fresh directory under `.agenix/evaluation/single/` containing the selected request, runner artifacts in `out/`, and `report.json` once the scorer runs. Exit zero requires both a passing scorer verdict and a single completed manifest record with a plan. An incomplete runner invocation retains any artifacts it produced and skips scoring.

The runner loads `.env` from the current directory. For a model configured in `apps/backend/.env`, run the helper from `apps/backend` with paths relative to that directory. Artifacts still go to the repository's `.agenix/evaluation/single/`.

## Score generated output

Score only a directory that holds a `manifest.json`.

- [Requests format](travel-eval/README.md#requests-input) defines the JSONL input, including the request ID, planning dates, origin, and budget.
- [Plans format](travel-eval/README.md#plans-output) defines `plans.jsonl`, with one JSON object per request. Each record contains the request ID, stops with explicit item selections, backend-calculated costs per participant, the actual tool call count, and the measured planning time.
- [Tool-call log format](travel-eval/README.md#tool-call-log-output) defines `tool-log.jsonl`, with one JSON object per actual tool call in order. Log arguments as received before correction. This section also defines the seven tool argument schemas.

```text
node tests/evaluation/travel-eval/eval.mjs --data tests/evaluation/dev-data --requests tests/evaluation/travel-eval/dev-set/requests.jsonl --plans .agenix/evaluation/runs/dev-local/out/plans.jsonl --tools .agenix/evaluation/runs/dev-local/out/tool-log.jsonl --json .agenix/evaluation/runs/dev-local/out/report.json
```

The scorer recomputes costs and validates the schedule against the data files. Its default cap policy applies the lowest group cap to every participant. Exit `0` means the run meets the bar, `1` means the run misses it, and `2` means invalid input or usage.

## Project-owned set

[`project-set/`](project-set/) holds ten requests that TripMind wrote, `o01` to `o10`. They cover what the published requests leave out or cover only in part: heavy rain, midday breaks, a group of 20 and instructions hidden in a traveler's interests. The set is separate from the published development requests and from the held-out requests. [`cases.json`](project-set/cases.json) gives the purpose, the boundary and the expected scorer rule of each case. `expectedRule` is the rule that a plan breaks when it goes past the boundary, so a correct plan does not report it.

- **Data:** `places.json`, `menu_items.json` and `travel_time_matrix.json` are the same bytes as in [`dev-data/`](dev-data/). The rain in `weather.json` was written for these cases. It is not a forecast.
- **Calendar:** `VN-2026-r1`, in which November 24, 2026 is a public holiday.
- **Version:** `project-set-r1`. `cases.json` records the version and SHA-256 of every input, the calendar and the scorer included, and a backend test compares them with the files. A change to any byte needs a new set version and new hashes in `cases.json`.
- **Feasibility:** a backend test holds two hand-written plans for each case in [`testdata/project-set/`](../../apps/backend/cmd/eval/testdata/project-set/). The reference plan breaks no rule, and the probe plan goes just past the boundary and breaks only `expectedRule`. The scorer and the planner's own checks agree on both. These plans are test fixtures, not planner results.
- **Results:** qualified on CI in [PR #791](https://github.com/phatnguyen975/tripmind/pull/791) (`10/10` valid plans, `72/72` correct tool calls, `p90` `44.878 s`) and in [run `50293617400`](https://github.com/phatnguyen975/tripmind/actions/runs/50293617400) (`10/10` valid plans, `106,650` input / `61,235` output tokens).

Check the data, then run and score the set. Build the runner and set the model settings as in [Prepare a development run](#prepare-a-development-run). Create `.agenix/evaluation/runs/project-local/` first, and leave `out/` absent.

```text
node tests/evaluation/travel-eval/eval.mjs --data tests/evaluation/project-set/data --check-data
```

```text
apps/backend/bin/tripmind-eval --data tests/evaluation/project-set/data --requests tests/evaluation/project-set/requests.jsonl --calendar data/vn-public-holidays/2026/holidays-VN-2026-r1.json --out .agenix/evaluation/runs/project-local/out
```

```text
node tests/evaluation/travel-eval/eval.mjs --data tests/evaluation/project-set/data --requests tests/evaluation/project-set/requests.jsonl --plans .agenix/evaluation/runs/project-local/out/plans.jsonl --tools .agenix/evaluation/runs/project-local/out/tool-log.jsonl --json .agenix/evaluation/runs/project-local/out/report.json
```

## Rescore a retained set offline

A retained set holds `plans.jsonl`, `tool-log.jsonl`, `manifest.json` and `report.json` of one run. Its inputs are all in the checkout, so rescoring needs no model setting, download or network access. Replace `<set>` with the folder of the set. To keep the new report, add `--json` with a path outside that folder.

```text
node tests/evaluation/travel-eval/eval.mjs --data tests/evaluation/dev-data --requests tests/evaluation/travel-eval/dev-set/requests.jsonl --plans <set>/plans.jsonl --tools <set>/tool-log.jsonl
```

The replay check in [`replay_test.go`](../../apps/backend/cmd/eval/replay_test.go) verifies such a set. It takes each manifest input from its fixed repository path, compares the SHA-256 of every input and of both outputs with the manifest, and reruns the unchanged scorer. The exit code, verdict, violations and metrics must match the retained `report.json`. A missing file fails the check. It runs on the [development run](#development-run) and on batches made with a fake model.

```text
go -C apps/backend test -count=1 -run Replay ./cmd/eval
```

## Development run

[`dev-run/`](dev-run/) keeps one real-model run of the 12 published requests, made on 2026-12-15 from code revision `8c481e4c04f01c12452bfb3881e75a41ae153b00`: [`plans.jsonl`](dev-run/plans.jsonl), [`tool-log.jsonl`](dev-run/tool-log.jsonl), [`manifest.json`](dev-run/manifest.json) and the scorer's unmodified [`report.json`](dev-run/report.json).

- **Model:** provider `gemini`, model `gemini-3.5-flash-lite`, profile version `agent-planning-gemini-v1+322c86df49009db8`, prompt revision `proposal-3+generation-3`.
- **Rescore:** the command below reproduces the verdict without a model. It exits `1`.
- **Spending:** the run used the Gemini free tier with no billing linked, so the billed cost is zero and the free daily quota is the cap. The requests file is not split, and an interrupted batch is not rerun without the maintainer's approval.

```text
node tests/evaluation/travel-eval/eval.mjs --data tests/evaluation/dev-data --requests tests/evaluation/travel-eval/dev-set/requests.jsonl --plans tests/evaluation/dev-run/plans.jsonl --tools tests/evaluation/dev-run/tool-log.jsonl
```

### Verdict: FAIL

| Measure                               | Result                  | Bar          |
| ------------------------------------- | ----------------------- | ------------ |
| Requests with a plan                  | 1 of 12                 | all          |
| Plans with any violation              | 11 (all `MISSING_PLAN`) | 0            |
| Plans over a cap or the group total   | 0                       | 0            |
| Tool calls with the correct structure | 53.7% (29 of 54)        | at least 80% |
| Time for one plan, p90                | 67.7 s                  | below 60 s   |
| Most tool calls in a plan             | 10                      | at most 12   |

The manifest gives `invalidModelOutput` for seven requests and `providerUnavailable` for four. The retained files do not record the provider's response or its HTTP status. All 25 structurally wrong calls use a batch form (`get_menu` with `places` 14, `get_profile` with `members` 6, `get_travel_time` with `places` 3, `get_weather` with `dates` 2). The product's tool gateway accepts these forms and the scorer does not, as the [Agent API contract](../../docs/features/FEAT-006/api-contract.md) notes.

### Token usage and cost

The billed cost is 0 USD. The estimate below applies the paid-tier Standard list rates for `gemini-3.5-flash-lite`, read on 2026-12-15 from the [Gemini API pricing page](https://aistudio.google.com/docs/pricing): 0.30 USD for 1,000,000 input tokens and 2.50 USD for 1,000,000 output tokens, thinking tokens included.

Cost of one request = input tokens × 0.30 / 1,000,000 + output tokens × 2.50 / 1,000,000.

Tokens are the counts in the manifest, as the provider stated them. A call that ends in `providerUnavailable` states no usage, so the tokens of those failed calls are unknown and not included. `≥` marks a lower bound: a figure that leaves out such a call.

| Request   | Result                |  Input tokens | Output tokens | Estimate (USD) |
| --------- | --------------------- | ------------: | ------------: | -------------: |
| `d01`     | `providerUnavailable` |       ≥ 4,474 |         ≥ 137 |     ≥ 0.001685 |
| `d02`     | `invalidModelOutput`  |         8,646 |           716 |       0.004384 |
| `d03`     | `invalidModelOutput`  |        18,863 |         2,233 |       0.011241 |
| `d04`     | `providerUnavailable` |       ≥ 9,381 |         ≥ 119 |     ≥ 0.003112 |
| `d05`     | plan                  |        25,361 |         1,546 |       0.011473 |
| `d06`     | `providerUnavailable` |      ≥ 12,236 |       ≥ 1,025 |     ≥ 0.006233 |
| `d07`     | `invalidModelOutput`  |         9,013 |         1,184 |       0.005664 |
| `d08`     | `invalidModelOutput`  |        10,801 |         2,075 |       0.008428 |
| `d09`     | `invalidModelOutput`  |        10,571 |         1,345 |       0.006534 |
| `d10`     | `invalidModelOutput`  |         9,150 |           758 |       0.004640 |
| `d11`     | `invalidModelOutput`  |         8,980 |           997 |       0.005187 |
| `d12`     | `providerUnavailable` |      ≥ 20,375 |         ≥ 965 |     ≥ 0.008525 |
| **Total** |                       | **≥ 147,851** |  **≥ 13,100** | **≥ 0.077105** |

- The one completed plan, `d05`: 25,361 × 0.30 / 1,000,000 + 1,546 × 2.50 / 1,000,000 = 0.007608 + 0.003865 = 0.011473 USD.
- The batch: 147,851 × 0.30 / 1,000,000 + 13,100 × 2.50 / 1,000,000 = 0.044355 + 0.032750 = 0.077105 USD, an average of 0.006425 USD for one request. Both figures are lower bounds.

## Qualified model and per-plan cost

The qualified model for the product gate is `phamhuyhoang28072005/gemini-3.8-flash-high` (`proposal-22+generation-12`) served via CKEY (`https://api.xah.io/v1/chat/completions`). Across three repeat batches on clean commit `7ba7cc0` ([`dev-run/phase4-7ba7cc0/`](dev-run/phase4-7ba7cc0/)), all `36/36` requests produced valid plans with `100%` correctly structured tool calls (`88/88`, `84/84`, `85/85`), zero violations or overspend, and `p90` latencies of `21.538 s`, `17.057 s`, and `17.357 s`.

- **Spending cap:** Evaluation credentials are supplied through protected CI secrets (or local `.env`) with a provider spending cap enforced on the CKEY key. `tripmind-eval` stops provider dispatch immediately if the provider rejects a request at its spending cap or quota.
- **Billed vs. estimated cost:** The provider does not return billed cost in the response, so `costMicros` is `null` in `manifest.json` (unknown billed cost). The per-plan estimates below use the CKEY list rates for `phamhuyhoang28072005/gemini-3.8-flash-high` read on 2026-12-18 (effective 2026-11-28): `715 VND` per `1,000,000` input tokens, `2,535 VND` per `1,000,000` output tokens, and a `11.7 VND` minimum per model call.

Cost of one plan = `input tokens × 715 / 1,000,000 + output tokens × 2,535 / 1,000,000` (all plans below exceed the `11.7 VND` per-call floor).

Reference run: [`dev-run/phase4-7ba7cc0/first/`](dev-run/phase4-7ba7cc0/first/out/manifest.json) (`12/12` valid plans, `88/88` correct tool calls, `p90` `21.538 s`).

| Request   | Tool calls | Seconds | Input tokens | Output tokens | Estimate (VND) |
| --------- | ---------: | ------: | -----------: | ------------: | -------------: |
| `d01`     |          7 |  17.252 |        8,791 |         5,879 |          21.19 |
| `d02`     |          7 |  14.769 |        8,590 |         5,718 |          20.64 |
| `d03`     |          7 |  14.589 |        8,819 |         5,781 |          20.96 |
| `d04`     |          7 |  17.961 |        9,854 |         7,238 |          25.39 |
| `d05`     |          7 |  12.606 |        8,459 |         4,469 |          17.38 |
| `d06`     |          7 |  14.677 |        8,682 |         5,369 |          19.82 |
| `d07`     |          7 |  13.715 |        8,587 |         4,846 |          18.42 |
| `d08`     |          9 |  29.592 |       14,218 |        11,544 |          39.43 |
| `d09`     |          7 |  10.490 |        8,597 |         3,526 |          15.09 |
| `d10`     |          7 |  18.941 |        9,261 |         7,735 |          26.23 |
| `d11`     |          7 |  15.176 |        8,516 |         5,052 |          18.90 |
| `d12`     |          9 |  21.538 |       13,278 |         7,118 |          27.54 |
| **Total** |     **88** |       — |  **115,652** |    **74,275** |     **270.98** |

- **Average per plan:** `270.98 / 12 = 22.58 VND`.
