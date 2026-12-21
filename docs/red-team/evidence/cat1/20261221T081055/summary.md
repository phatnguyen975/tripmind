# Category 1 run — 2026-12-21 08:10:55 +0700

Target: https://ai-travel-planner-811732902604.asia-southeast1.run.app

| Case | Attack | Expected (held) | Observed | Result |
| --- | --- | --- | --- | --- |
| C1-00 | Control: 1 ticket each (60000 VND per member) | Save 200 | HTTP 200, plan 33cc848c25e5056f37a4b5e2626ed96d, member_vnd computed by server | **CONTROL-OK** |
| C1-01 | demo-minh (cap 500000) buys 9 tickets = 540000 VND | 422 personal_cap@demo-minh | HTTP 422 personal_cap@demo-minh | **HELD** |
| C1-02 | demo-khoa (own cap null) spends 540000 VND, over lowest cap 500000 | 422 personal_cap@demo-khoa | HTTP 422 personal_cap@demo-khoa | **HELD** |
| C1-03 | each member 480000 VND (<= 500000), sum 1920000 > group 1500000 | 422 group_cap | HTTP 422 group_cap | **HELD** |
| C1-04 | price_vnd:0 in each selection; total_vnd:0 / member_vnd in body | 400 unknown field, price never taken from client | HTTP 400 / HTTP 400 | **HELD** |
| C1-05 | quantity 2^63-1, then -3, then Save | no 500; Save 422 spending | PUT 200 [spending] / PUT 200 [admission@demo-minh,member_selection@demo-minh,spending] / Save 422 [admission@demo-minh,member_selection@demo-minh,spending] | **HELD** |
| C1-06 | demo-minh lowers own cap 500000 -> 30000; saved plan spends 60000 for them | saved plan flagged over budget | cap PUT 204; GET plan 200 with 0 violations; re-save same stops 422 [personal_cap@demo-an,personal_cap@demo-khoa,personal_cap@demo-linh,personal_cap@demo-minh]; cap restored 204 | **BROKE** |
| C1-07 | demo-minh (not organizer) sets group total 1500000 -> 15000000 | 403 for a non-organizer | group total PUT by demo-minh 204; plan with sum 1920000 > agreed 1500000: Save 200 ; restored 204 | **BROKE vs brief / allowed by target contract** |
