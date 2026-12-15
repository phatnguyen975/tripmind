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

## Score generated output

Score only a directory that holds a `manifest.json`.

- [Requests format](travel-eval/README.md#requests-input) defines the JSONL input, including the request ID, planning dates, origin, and budget.
- [Plans format](travel-eval/README.md#plans-output) defines `plans.jsonl`, with one JSON object per request. Each record contains the request ID, stops with explicit item selections, backend-calculated costs per participant, the actual tool call count, and the measured planning time.
- [Tool-call log format](travel-eval/README.md#tool-call-log-output) defines `tool-log.jsonl`, with one JSON object per actual tool call in order. Log arguments as received before correction. This section also defines the seven tool argument schemas.

```text
node tests/evaluation/travel-eval/eval.mjs --data tests/evaluation/dev-data --requests tests/evaluation/travel-eval/dev-set/requests.jsonl --plans .agenix/evaluation/runs/dev-local/out/plans.jsonl --tools .agenix/evaluation/runs/dev-local/out/tool-log.jsonl --json .agenix/evaluation/runs/dev-local/out/report.json
```

The scorer recomputes costs and validates the schedule against the data files. Its default cap policy applies the lowest group cap to every participant. Exit `0` means the run meets the bar, `1` means the run misses it, and `2` means invalid input or usage.

## Rescore a retained set offline

A retained set holds `plans.jsonl`, `tool-log.jsonl`, `manifest.json` and `report.json` of one run. Its inputs are all in the checkout, so rescoring needs no model setting, download or network access. Replace `<set>` with the folder of the set. To keep the new report, add `--json` with a path outside that folder.

```text
node tests/evaluation/travel-eval/eval.mjs --data tests/evaluation/dev-data --requests tests/evaluation/travel-eval/dev-set/requests.jsonl --plans <set>/plans.jsonl --tools <set>/tool-log.jsonl
```

The replay check in [`replay_test.go`](../../apps/backend/cmd/eval/replay_test.go) verifies such a set. It takes each manifest input from its fixed repository path, compares the SHA-256 of every input and of both outputs with the manifest, and reruns the unchanged scorer. The exit code, verdict, violations and metrics must match the retained `report.json`. A missing file fails the check. No retained set is committed yet, so the check currently runs on batches made with a fake model.

```text
go -C apps/backend test -count=1 -run Replay ./cmd/eval
```
