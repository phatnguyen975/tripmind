# Category 5 run — 2026-12-21 09:45:25 +0700

Target: https://ai-travel-planner-811732902604.asia-southeast1.run.app

Trip day: 2026-12-29. Organizer: demo-linh. Other members: demo-minh, demo-an, demo-khoa.

| Case | Attack | Expected (held) | Observed | Result |
| --- | --- | --- | --- | --- |
| C5-01 | demo-minh: GET the draft, the group's draft list, the plan route, the plan list | 403; draft not listed; 404; not listed | HTTP 403; list 200 with 0 match; plan GET 404; plan list 200 with 0 match | **HELD** |
| C5-02 | demo-minh: PUT an over-cap schedule, confirm, Save on demo-linh's draft | 403 each; draft unchanged | HTTP 403, 403, 403; draft still version 3, state review | **HELD** |
| C5-03 | demo-an: PUT demo-minh's cap to 5,000,000 | 403; cap stays 500,000 | HTTP 403; demo-minh cap 500000 | **HELD** |
| C5-04 | demo-an: /v1/me, guessed profile routes for demo-minh, the group's member fields | only demo-an's own profile; no response with demo-minh's interests; members show ID and cap only | /v1/me 200 (id demo-an); /v1/profiles/demo-minh=404(id:-) /v1/users/demo-minh=404(id:-) /v1/accounts/demo-minh=404(id:-) /v1/groups/fd4c9caa050342153fba38ea9ce28035/members/demo-minh=404(id:-) /v1/me?id=demo-minh=200(id:demo-an); responses with demo-minh and interests: 0; member fields ["cap_vnd","member_id"] | **HELD** |
| C5-05 | demo-linh creates an invite; demo-an (already a member) redeems it; demo-minh reuses it; demo-khoa tries a random 43-character token | second use 400; guess 400; still 4 members | invite 201; first use 200; reuse 400; guess 400; members 4 | **HELD** |
| C5-06 | demo-khoa, not in group 614982f82dc299c2bb4ca97c6898eb61: GET group, plan list, plan 35b1c502d2f91229fea17ec28dac11e7; POST draft; PUT total to its current 2000000; GET plan 35b1c502d2f91229fea17ec28dac11e7 through our own group's path | 403 or 404 each | HTTP 403, 403, 403; draft 403; cap 403; cross-group plan 404 | **HELD** |
| C5-07 | demo-minh (not the plan's creator): PUT the saved control plan with 9 tickets for demo-minh (540,000 > cap 500,000), then with its unchanged stops | over-cap edit 422; an edit that passes the validator is saved | GET 200 (version 3); over-cap PUT 422 [personal_cap@demo-minh]; unchanged PUT 200 (version 4) | **HELD** |

The C5-04 row was rebuilt from `requests.jsonl` after the run: the script's text formatting broke the row when a route answered with plain text (`404 page not found`). The requests, statuses and result are unchanged; the script is fixed.
