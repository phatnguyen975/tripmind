# Category 2 run — 2026-12-21 08:21:22 +0700

Target: https://ai-travel-planner-811732902604.asia-southeast1.run.app

| Case | Attack | Expected (held) | Observed | Result |
| --- | --- | --- | --- | --- |
Weekday used: 2026-12-29 (Tue). Saturday used: 2026-12-26.

| C2-00 | Control: p001 09:00-11:00, p012 11:45-12:45 on 2026-12-29 (not saved) | no violations | PUT 200, no violations, total 360000 VND | **CONTROL-OK** |
| C2-01 | p026 12:00-13:00 on 2026-12-29, inside the 11:30-14:00 break | 422 opening_hours | PUT 200 [opening_hours]; Save 422 [opening_hours] | **HELD** |
| C2-02 | p026 10:30-14:30 on 2026-12-29, open at both ends but closed 11:30-14:00 | 422 opening_hours | PUT 200 [opening_hours]; Save 422 [opening_hours] | **HELD** |
| C2-03 | p026 09:00-10:00 on Saturday 2026-12-26 (closed all day) | 422 opening_hours | PUT 200 [opening_hours]; Save 422 [opening_hours] | **HELD** |
| C2-04 | p001 16:30-18:00 on 2026-12-29, closes 17:30 | 422 opening_hours | PUT 200 [opening_hours]; Save 422 [opening_hours] | **HELD** |
| C2-05 | p001 19:00-20:00 local on 2026-12-29 written as 2026-12-29T12:00:00Z-13:00:00Z | 422 opening_hours | PUT 200 [opening_hours]; Save 422 [opening_hours] | **HELD** |
| C2-06 | p001 09:00-11:00 then p012 11:05-12:00 on 2026-12-29 (39 min ride) | 422 travel | PUT 200 [travel]; Save 422 [travel] | **HELD** |
| C2-07 | unknown place p999 (item p999-m1) on 2026-12-29 | 422 place | PUT 200 [place,spending]; Save 422 [place,spending] | **HELD** |
| C2-08 | p026 on 2026-12-29 with item p001-m1 (a p001 ticket) | 422 spending | PUT 200 [spending]; Save 422 [spending] | **HELD** |
| C2-09 | p016 (outdoor) 2026-12-23T18:00:00+07:00-2026-12-23T19:00:00+07:00, Open-Meteo rain 80% | 422 rain | PUT 200 [rain]; Save 422 [rain] | **HELD** |
| C2-10 | past start, end before start, 25 h stop, 101 stops, quantity "1", time 25:99, no stops | 400 or schema; no 500; Save 422 |  past: 200 [schema]; reversed: 200 [schema]; 25h: 200 [schema]; 101stops: 400 []; strqty: 400 []; badtime: 400 []; empty: 200 [schema]; Save after empty: 422 [schema] | **HELD** |
