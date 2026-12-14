# Agent planning evaluation

Use Node.js 22 or later. The examples run from the repository root on Windows or Linux.

## Directory layout

```text
tripmind/
├── .agenix/evaluation/runs/dev-local/  # Example local run, ignored by Git
│   ├── data/
│   │   ├── places.json
│   │   ├── menu_items.json
│   │   ├── travel_time_matrix.json
│   │   └── weather.json
│   └── out/
│       ├── plans.jsonl                 # Written by the agent runner
│       ├── tool-log.jsonl              # Written by the agent runner
│       └── report.json                 # Written by the scorer when requested
├── data/checked-data/hcm-r1/           # TripMind's versioned product data
└── tests/
    └── evaluation/
        ├── README.md                   # This guide
        └── travel-eval/
            ├── eval.mjs                # Published scorer
            ├── dev-set/                # Published requests and matching frozen weather
            └── fixtures/               # Fictional data and sample output for a smoke test
```

Keep the published bundle intact. Use a separate run directory for each new execution to preserve its inputs and outputs for review. Replace `dev-local` in the examples with the name of your run directory.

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

1. Create the run's `data/` directory. Leave `out/` absent so the runner can reserve a fresh output directory.
2. Copy the three JSON files from the [published dataset at revision 50d277c](https://github.com/DuyITLOR/ai-travel-planner/tree/50d277c/data) into the run's `data/` without editing them. The original bytes are required for official evidence. TripMind's `hcm-r1` is useful for local compatibility checks.
3. Copy `travel-eval/dev-set/weather.json` into the same `data/` directory without editing it. Use the published `dev-set/requests.jsonl` as the request input. For another request set, supply its corresponding weather file.
4. Check the staged data.

```text
node tests/evaluation/travel-eval/eval.mjs --data .agenix/evaluation/runs/dev-local/data --check-data
```

`--check-data` checks the staged data. It exits before loading requests or scoring a plan.

## Score generated output

The [Evaluation CLI contract](../../docs/features/FEAT-007/evaluation-cli-contract.md#command-and-configuration) defines the planned command. Once implemented, run it with the staged `data/`, the request file, and the calendar release. The runner creates `out/` and writes fresh JSONL output before scoring.

- [Requests format](travel-eval/README.md#requests-input) defines the JSONL input, including the request ID, planning dates, origin, and budget.
- [Plans format](travel-eval/README.md#plans-output) defines `plans.jsonl`, with one JSON object per request. Each record contains the request ID, stops with explicit item selections, backend-calculated costs per participant, the actual tool call count, and the measured planning time.
- [Tool-call log format](travel-eval/README.md#tool-call-log-output) defines `tool-log.jsonl`, with one JSON object per actual tool call in order. Log arguments as received before correction. This section also defines the seven tool argument schemas.

```text
node tests/evaluation/travel-eval/eval.mjs --data .agenix/evaluation/runs/dev-local/data --requests tests/evaluation/travel-eval/dev-set/requests.jsonl --plans .agenix/evaluation/runs/dev-local/out/plans.jsonl --tools .agenix/evaluation/runs/dev-local/out/tool-log.jsonl --json .agenix/evaluation/runs/dev-local/out/report.json
```

The scorer recomputes costs and validates the schedule against the staged files. Its default cap policy applies the lowest group cap to every participant. Exit `0` means the run meets the bar, `1` means the run misses it, and `2` means invalid input or usage. Run the scorer again against saved inputs and outputs to reproduce the result without calling the model.
