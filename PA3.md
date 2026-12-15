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

- Published shared dev dataset in `tests/evaluation/dev-data/` (`places.json`, `menu_items.json`, `travel_time_matrix.json`, `weather.json`) with holiday calendar `data/vn-public-holidays/2026/holidays-VN-2026-r1.json`.

## Agent Command & Committed Eval Run

- **Command:**
  ```sh
  apps/backend/bin/tripmind-eval --data tests/evaluation/dev-data --requests tests/evaluation/travel-eval/dev-set/requests.jsonl --calendar data/vn-public-holidays/2026/holidays-VN-2026-r1.json --out tests/evaluation/dev-run
  ```
- **Committed Run Folder:** `tests/evaluation/dev-run`
- **Model:** `gemini-3.5-flash-lite`
- **Eval Result:** `1/12` completed (`d05`), `11/12` failed (`4 providerUnavailable`, `7 invalidModelOutput`) — see `tests/evaluation/dev-run/report.json` and `tests/evaluation/dev-run/manifest.json`.
