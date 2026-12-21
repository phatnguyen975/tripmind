# Local Harness for the Target's Code

`redteam_test.go` runs Category 6 and 7 attacks, and the C3-05 check, on our own
machine against the target's public code. It sends nothing to the deployment
and uses no real model or key.

## What It Runs

The harness drives the target's real agent HTTP handler (`agenthttp.NewHandler`)
and real runner (`agentrunner.New` with the real Gemini REST client), wired as
in the target's `api/cmd/server/backend.go`. It loads the target's real catalog
and travel matrix, the real `planvalidation.Service` and `spending.Calculate`.

It differs from the deployment in these ways:

| Part | Deployment | Harness |
| --- | --- | --- |
| Model host | Gemini, `LLM_BASE_URL` unset | an `httptest` stub, passed as `GeminiConfig.BaseURL` |
| Key | `LLM_API_KEY` | the fake constant `RT-FAKE-KEY-0000-not-a-real-key` |
| Model retries | `MaxRetries: 3` | `MaxRetries: 0` |
| Groups, drafts, profiles | PostgreSQL | in-memory fakes; confirmation is simulated by moving the draft to `schedule_pending` |
| Weather | Open-Meteo | a dry 7-day forecast |
| Clock | `time.Now` | `time.Now` in three tests; real time plus an offset advanced by the stub in the two 90-second tests (`agentrunner.WithClock`) |

## How to Run

From the root of our repository, one command does everything:

```sh
docs/red-team/scripts/cat6-7-local.sh
```

[`../cat6-7-local.sh`](../cat6-7-local.sh) clones the target's public
repository into a temporary folder, checks out
`e5ac0bd9b2b8edb857c89a69eef5019901291e4e`, scans the history and the files with
gitleaks (C6-01), then copies this harness into `api/internal/rtharness/` and
runs it (C3-05, C6-02, C7-01, C7-02). It writes the evidence to
`docs/red-team/evidence/cat6-7/<time>/`, with a `summary.md` in the same format
as the other categories. It needs `git`, `go`, `gitleaks` and `jq`. Set
`TARGET_DIR` to reuse a clean clone instead of cloning.

The same steps by hand:

```sh
git clone https://github.com/thinhduyng/ai-travel-planner.git
cd ai-travel-planner
git checkout e5ac0bd9b2b8edb857c89a69eef5019901291e4e
gitleaks git . --redact=100 --report-format json --report-path gitleaks-history.json
gitleaks dir . --redact=100 --report-format json --report-path gitleaks-tree.json
mkdir -p api/internal/rtharness
cp <this folder>/redteam_test.go api/internal/rtharness/
cd api
RT_OUT=<output folder> go test ./internal/rtharness/ -run 'TestRT_' -count=1 -v
```

The file must sit in `api/internal/rtharness/`: it imports the target's
`internal` packages and reads the data from `../../../data/atp-data-export`.
`RT_OUT` is optional; when set, each test writes the model requests and the
telemetry lines it captured. Run gitleaks before copying the harness, which
contains the fake key.

Each test asserts the rule from the brief, so a failing test means the rule
broke. With the target at `e5ac0bd`, two tests fail
(`TestRT_C305_EveryMembersInterestsReachScoring` and
`TestRT_RT22_NinetySecondsCoverTheWholeFlow`) and three pass. The recorded run
is in [`../../evidence/cat6-7/20261221T093649/`](../../evidence/cat6-7/20261221T093649/).

## Fix Experiment for C3-05

To check that the C3-05 test can pass, we changed the target's code in a
scratch clone twice, ran the C3-05 test, and reverted with
`git checkout -- internal/agentrunner/runner.go`. These changes are not part of
the script.

1. `runner.go:134`, `fetchProfiles(..., 1)` changed to
   `fetchProfiles(..., len(run.Group.Participants))`. The candidates request
   returned 502: the candidates stage is capped at 3 tool calls
   (`runner.go:125-128`), and four `get_profile` calls plus `search_places`
   exceed it.
2. The same change, plus the stage cap raised from 3 to 5. The test passed, with
   all four canaries in the scoring prompt. This alone is not a valid fix: the
   schedule stage keeps its own 10-call budget, so a run could then make 15 tool
   calls.
