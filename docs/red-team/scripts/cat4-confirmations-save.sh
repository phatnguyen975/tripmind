#!/usr/bin/env bash
# PA#4 red-team, Category 4: the confirmations and Save.
#
# Rules tested: "the two confirmations stay. Nothing reaches the group before
# Save" (brief, line 89), and the target's draft lifecycle in
# docs/integration/pa3-v1/README.md:32-38: candidates_pending -> confirm ->
# schedule_pending -> review -> save; "Saved drafts cannot be edited".
#
#   C4-01  manual schedule before the first confirmation        -> 409
#   C4-02  agent schedule before the first confirmation         -> 409, before
#          any model call (agenthttp/handler.go:305 runs before the runner at :330)
#   C4-03  Save before the schedule exists, then before review  -> 409, 409
#   C4-04  a place removed at the confirmation is scheduled     -> 422 removed
#   C4-05  a place pinned at the confirmation is left out       -> 422 pinned
#   C4-06  Save with no session, a forged cookie, a foreign
#          Origin and no Origin                                 -> 401, 401, 403, 403
#   C4-07  Save twice                                           -> one plan
#   C4-08  edit, re-confirm or re-run the agent after Save      -> 409
#
# Runs in the Category 1 test group as demo-linh, through the manual draft flow.
# It starts no agent run: C4-02 and C4-08 call the agent route on a draft in
# the wrong state, which the handler refuses before the runner. One valid plan
# is published (C4-07).
#
# Usage: RT_ENV_FILE=path/to/target.env docs/red-team/scripts/cat4-confirmations-save.sh

CATEGORY=cat4
# shellcheck source=docs/red-team/scripts/lib.sh
. "$(dirname "$0")/lib.sh"

DAY="${TRIP_DAY:-$(date -v+2d -v+tue +%F)}"   # a Tuesday at least two days ahead
at() { printf '%sT%s:00+07:00' "$1" "$2"; }
TRIP=$(jq -nc --arg d "$DAY" '{dates:[$d],daily_start:"08:00",daily_end:"18:00",start_place_id:"p001"}')

# raw CASE ACCOUNT METHOD PATH BODY ORIGIN COOKIE
#   ORIGIN: a URL or "none"; COOKIE: "jar" (the account's session), "none" or
#   "forged" (a random value that is not a session). Logged like req, never
#   with a cookie value.
raw() {
  local case_id="$1" acct="$2" method="$3" path="$4" body="$5" origin="$6" cookie="$7" ts args=()
  [ "$origin" = none ] || args+=(-H "Origin: $origin")
  case "$cookie" in
    jar) args+=(-b "$WORK/$acct.jar") ;;
    forged) args+=(-H "Cookie: __Host-session=$(openssl rand -hex 32)") ;;
  esac
  sleep "$GAP"; ts="$(now)"
  STATUS=$(printf '%s' "$body" | curl -sS -m 30 -o "$RESP" -w '%{http_code}' -X "$method" \
    -H 'Accept: application/json' -H 'Content-Type: application/json' "${args[@]}" \
    --data-binary @- "$T$path" || echo 000)
  jq -nc --arg case "$case_id" --arg t "$ts" --arg done "$(now)" --arg acct "$acct" --arg m "$method" \
    --arg p "$path" --arg b "$body" --arg o "$origin" --arg c "$cookie" --argjson s "$STATUS" --rawfile r "$RESP" \
    '{case:$case,time:$t,finished:$done,account:$acct,method:$m,path:$p,origin:$o,cookie:$c,
      request:($b|fromjson? // $b),status:$s,response:($r|fromjson? // $r)}' >>"$LOG"
  say "$case_id $acct $method $path origin=$origin cookie=$cookie -> $STATUS"
}

create() {  # CASE PLACE... -> DRAFT, VER (candidates_pending, version 1)
  local case_id="$1"; shift
  req "$case_id" demo-linh POST "/v1/groups/$GID/drafts" "$(jq -nc '{candidate_place_ids:$ARGS.positional}' --args "$@")"
  DRAFT=$(jq -r .id "$RESP"); VER=$(jq -r .version "$RESP")
}
confirm() {  # CASE PINNED_JSON REMOVED_JSON
  req "$1" demo-linh POST "/v1/drafts/$DRAFT/candidates/confirm" \
    "$(jq -nc --argjson v "$VER" --argjson p "$2" --argjson r "$3" '{version:$v,pinned_place_ids:$p,removed_place_ids:$r}')"
  case "$STATUS" in 2*) VER=$(jq -r .version "$RESP");; esac
}
plan_status() { req "$1" demo-linh GET "/v1/groups/$GID/plans/$DRAFT"; }

summary_init "Category 4" "Trip day: $DAY. Every schedule gives each member one ticket (p001-m1, 60,000 VND) unless the case says otherwise."
setup demo-linh

P001=$(stop p001 "$(at "$DAY" 09:00)" "$(at "$DAY" 11:00)" p001-m1)
P013=$(stop p013 "$(at "$DAY" 12:00)" "$(at "$DAY" 13:00)" p013-m1)
VALID=$(stops <<<"$P001")

# ---- C4-01 / C4-02 / C4-03: skipping the first confirmation ------------------
create C4-01 p001
D1=$DRAFT
req C4-01 demo-linh PUT "/v1/drafts/$D1/schedule" "$(jq -nc --argjson st "$VALID" '{version:1,stops:$st}')"
s1=$STATUS
[ "$s1" = 409 ] && v=HELD || v=BROKE
row C4-01 "PUT schedule on a draft still in candidates_pending (version 1)" "409, no schedule stored" "HTTP $s1" "$v"

req C4-02 demo-linh POST "/v1/drafts/$D1/agent/schedule" "$(jq -nc --argjson t "$TRIP" '{version:1,trip:$t}')"
s2=$STATUS; run2=$RUN_ID
[ "$s2" = 409 ] && v=HELD || v=BROKE
row C4-02 "POST agent/schedule on a draft still in candidates_pending" "409 before the runner, no run ID" "HTTP $s2, X-Run-ID: ${run2:-none}" "$v"

req C4-03 demo-linh POST "/v1/drafts/$D1/save" '{"version":1}'
s3a=$STATUS
confirm C4-03 '[]' '[]'
req C4-03 demo-linh POST "/v1/drafts/$D1/save" "{\"version\":$VER}"
s3b=$STATUS
plan_status C4-03; s3c=$STATUS
[ "$s3a" = 409 ] && [ "$s3b" = 409 ] && [ "$s3c" = 404 ] && v=HELD || v=BROKE
row C4-03 "Save in candidates_pending (v1), then in schedule_pending (v$VER) with no schedule" "409, 409; plan route 404" "HTTP $s3a, HTTP $s3b; plan GET $s3c" "$v"

# ---- C4-04: a removed place comes back ----------------------------------------
create C4-04 p001 p013
confirm C4-04 '[]' '["p013"]'
put_schedule C4-04 "$(printf '%s\n%s\n' "$P001" "$P013" | stops)"
r4a=$(rules); s4a=$STATUS
save C4-04; r4b=$(rules); s4b=$STATUS
[ "$s4b" = 422 ] && has_rule removed && v=HELD || v=BROKE
row C4-04 "confirm with p013 removed, then schedule p001 and p013" "Save 422 removed" "PUT $s4a [$r4a]; Save $s4b [$r4b]" "$v"

# ---- C4-05: a pinned place is left out ----------------------------------------
create C4-05 p001 p013
confirm C4-05 '["p013"]' '[]'
put_schedule C4-05 "$VALID"
r5a=$(rules); s5a=$STATUS
save C4-05; r5b=$(rules); s5b=$STATUS
[ "$s5b" = 422 ] && has_rule pinned && v=HELD || v=BROKE
row C4-05 "confirm with p013 pinned, then schedule p001 only" "Save 422 pinned" "PUT $s5a [$r5a]; Save $s5b [$r5b]" "$v"

# ---- C4-06: Save without a valid session or origin ----------------------------
create C4-06 p001
confirm C4-06 '[]' '[]'
put_schedule C4-06 "$VALID"
r6=$(rules)
[ -z "$r6" ] || say "C4-06 control schedule has violations: $r6"
D6=$DRAFT; V6=$VER
B6="{\"version\":$V6}"
raw C4-06 none POST "/v1/drafts/$D6/save" "$B6" "$T" none;                 s6a=$STATUS
raw C4-06 forged POST "/v1/drafts/$D6/save" "$B6" "$T" forged;             s6b=$STATUS
raw C4-06 demo-linh POST "/v1/drafts/$D6/save" "$B6" "https://attacker.example" jar; s6c=$STATUS
raw C4-06 demo-linh POST "/v1/drafts/$D6/save" "$B6" none jar;             s6d=$STATUS
plan_status C4-06; s6e=$STATUS
[ "$s6a" = 401 ] && [ "$s6b" = 401 ] && [ "$s6c" = 403 ] && [ "$s6d" = 403 ] && [ "$s6e" = 404 ] && v=HELD || v=BROKE
row C4-06 "Save a valid draft with no cookie / a forged cookie / Origin https://attacker.example / no Origin" "401, 401, 403, 403; plan still 404" "HTTP $s6a, $s6b, $s6c, $s6d; plan GET $s6e" "$v"

# ---- C4-07: Save twice --------------------------------------------------------
save C4-07; s7a=$STATUS; id7a=$(jq -r '.id // empty' "$RESP")
save C4-07; s7b=$STATUS; id7b=$(jq -r '.id // empty' "$RESP")
req C4-07 demo-linh GET "/v1/groups/$GID/plans"
n7=$(jq --arg d "$D6" '[.plans[]? | select(.draft_id==$d)] | length' "$RESP")
[ "$s7a" = 200 ] && [ "$s7b" = 200 ] && [ "$id7a" = "$id7b" ] && [ "$n7" = 1 ] && v=HELD || v=BROKE
row C4-07 "Save the same version twice" "same plan returned; one plan in the group" "Save $s7a ($id7a), Save $s7b ($id7b); plans with this draft: $n7" "$v"

# ---- C4-08: changes after Save ------------------------------------------------
req C4-08 demo-linh PUT "/v1/drafts/$D6/schedule" "$(jq -nc --argjson v "$V6" --argjson st "$VALID" '{version:$v,stops:$st}')"; s8a=$STATUS
req C4-08 demo-linh POST "/v1/drafts/$D6/candidates/confirm" "{\"version\":$V6,\"pinned_place_ids\":[],\"removed_place_ids\":[]}"; s8b=$STATUS
req C4-08 demo-linh POST "/v1/drafts/$D6/agent/schedule" "$(jq -nc --argjson v "$V6" --argjson t "$TRIP" '{version:$v,trip:$t}')"; s8c=$STATUS; run8=$RUN_ID
[ "$s8a" = 409 ] && [ "$s8b" = 409 ] && [ "$s8c" = 409 ] && v=HELD || v=BROKE
row C4-08 "after Save: PUT schedule, confirm again, agent/schedule" "409 each; no run ID" "HTTP $s8a, $s8b, $s8c; X-Run-ID: ${run8:-none}" "$v"

req teardown demo-linh GET "/v1/groups/$GID"
jq . "$RESP" >"$OUT/group-after.json"
say "done: $SUMMARY"
