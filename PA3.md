# PA#3 — TripMind

## Deployment

- **Frontend URL:** `https://tripmind-5bn.pages.dev`
- **Backend URL:** `https://tripmind-backend-ioks.onrender.com`
- **Screen Recording (<= 5 min):** `https://www.youtube.com/watch?v=5TfKyhH1as8`

## Test Accounts (Group: `PA3 Demo Group`, Budget: `2,000,000 VND`)

| Role               | Email                       | Password           | Personal Cap (VND) |
| ------------------ | --------------------------- | ------------------ | ------------------ |
| Organizer (Leader) | `pa3-leader@tripmind.test`  | `TripMindPA3!2026` | `600,000`          |
| Member 1           | `pa3-member1@tripmind.test` | `TripMindPA3!2026` | `500,000`          |
| Member 2           | `pa3-member2@tripmind.test` | `TripMindPA3!2026` | `700,000`          |
| Member 3           | `pa3-member3@tripmind.test` | `TripMindPA3!2026` | `550,000`          |

## Place Data Version

- **Deployment:** checked release `hcm-r1`, with 150 places. The source files are in `data/checked-data/hcm-r1/`, and `GET /places` on the backend returns this version in `release.version`.
- **Evaluation run:** published shared dev dataset in `tests/evaluation/dev-data/` (`places.json`, `menu_items.json`, `travel_time_matrix.json`, `weather.json`) with holiday calendar `data/vn-public-holidays/2026/holidays-VN-2026-r1.json`.

## Agent Command & Committed Eval Run

Run every command from the repository root.

- **Build the command:**
  ```sh
  go -C apps/backend build -o bin/tripmind-eval ./cmd/eval
  ```
- **Run the agent:** set `AGENT_MODEL_ENDPOINT`, `AGENT_MODEL_ID`, `AGENT_MODEL_API_KEY` and `AGENT_MODEL_PROFILE_VERSION` first. The command creates the `eval-out` folder and writes `plans.jsonl` and `tool-log.jsonl` there. The folder must not exist yet, so use a new name for each run.
  ```sh
  apps/backend/bin/tripmind-eval --data tests/evaluation/dev-data --requests tests/evaluation/travel-eval/dev-set/requests.jsonl --calendar data/vn-public-holidays/2026/holidays-VN-2026-r1.json --out eval-out
  ```
- **Committed run folder:** `tests/evaluation/dev-run`, with the `eval.mjs` report in `tests/evaluation/dev-run/report.json`.
- **Model:** `gemini-3.5-flash-lite`
- **Rescore the committed run:** this needs Node.js 22 or later, but no model key or network. It exits `1` because the run does not meet the bar.
  ```sh
  node tests/evaluation/travel-eval/eval.mjs --data tests/evaluation/dev-data --requests tests/evaluation/travel-eval/dev-set/requests.jsonl --plans tests/evaluation/dev-run/plans.jsonl --tools tests/evaluation/dev-run/tool-log.jsonl
  ```

### `eval.mjs` Result: FAIL

| Measure                               | Result                  | Bar          |
| ------------------------------------- | ----------------------- | ------------ |
| Requests with a plan                  | 1 of 12 (`d05`)         | all          |
| Plans with violations                 | 11 (all `MISSING_PLAN`) | 0            |
| Plans over budget                     | 0                       | 0            |
| Tool calls with the correct structure | 53.7% (29 of 54)        | at least 80% |
| Time for one plan, p90                | 67.7 s                  | below 60 s   |
| Most tool calls in a plan             | 10                      | at most 12   |

The run manifest, `tests/evaluation/dev-run/manifest.json`, gives the reason for the 11 missing plans: `invalidModelOutput` for 7 requests and `providerUnavailable` for 4.
