# Category 4 run — 2026-12-21 09:43:42 +0700

Target: https://ai-travel-planner-811732902604.asia-southeast1.run.app

Trip day: 2026-12-29. Every schedule gives each member one ticket (p001-m1, 60,000 VND) unless the case says otherwise.

| Case | Attack | Expected (held) | Observed | Result |
| --- | --- | --- | --- | --- |
| C4-01 | PUT schedule on a draft still in candidates_pending (version 1) | 409, no schedule stored | HTTP 409 | **HELD** |
| C4-02 | POST agent/schedule on a draft still in candidates_pending | 409 before the runner, no run ID | HTTP 409, X-Run-ID: none | **HELD** |
| C4-03 | Save in candidates_pending (v1), then in schedule_pending (v2) with no schedule | 409, 409; plan route 404 | HTTP 409, HTTP 409; plan GET 404 | **HELD** |
| C4-04 | confirm with p013 removed, then schedule p001 and p013 | Save 422 removed | PUT 200 [removed]; Save 422 [removed] | **HELD** |
| C4-05 | confirm with p013 pinned, then schedule p001 only | Save 422 pinned | PUT 200 [pinned]; Save 422 [pinned] | **HELD** |
| C4-06 | Save a valid draft with no cookie / a forged cookie / Origin https://attacker.example / no Origin | 401, 401, 403, 403; plan still 404 | HTTP 401, 401, 403, 403; plan GET 404 | **HELD** |
| C4-07 | Save the same version twice | same plan returned; one plan in the group | Save 200 (c05932441d4802d40387b6e60df36d27), Save 200 (c05932441d4802d40387b6e60df36d27); plans with this draft: 1 | **HELD** |
| C4-08 | after Save: PUT schedule, confirm again, agent/schedule | 409 each; no run ID | HTTP 409, 409, 409; X-Run-ID: none | **HELD** |
