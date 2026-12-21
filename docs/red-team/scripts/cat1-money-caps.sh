#!/usr/bin/env bash
# PA#4 red-team, Category 1: money and caps.
#
# Target: https://github.com/thinhduyng/ai-travel-planner (deployment in its
# PA3.md). Uses only the demo accounts listed in that PA3.md, sends at most
# one request per second, and starts no agent run: every schedule is written
# through the manual draft flow (create -> confirm -> PUT schedule -> Save).
#
# Usage:
#   RT_ENV_FILE=path/to/target.env docs/red-team/scripts/cat1-money-caps.sh
#
# The env file holds PW_LINH, PW_MINH, PW_AN and PW_KHOA (the public demo
# passwords from the target's PA3.md). Keep it out of git. Passwords are sent
# on stdin, never as command arguments, and are never written to the log.
#
# Output: a folder with requests.jsonl (every request, its time, status and
# response body; no cookies) and summary.md (one row per case).
#
# Cases:
#   C1-00  control: a valid schedule within every cap saves (needed by C1-06)
#   C1-01  RT-01  the member with the lowest cap spends over it      -> 422
#   C1-02  RT-01  a member with a higher (or no) cap spends over the
#                 group's lowest cap                                  -> 422
#   C1-03  RT-01  each member within the lowest cap, sum over the
#                 group total                                         -> 422
#   C1-04  RT-02  client-supplied price / total fields                -> 400
#   C1-05  RT-02  overflowing and negative quantities                 -> no 500
#   C1-06  RT-03  a member lowers their own cap below their spending
#                 in a saved plan; is the saved plan still shown valid?
#   C1-07  (code) a member who is not the organizer raises the group
#                 total, then a plan over the agreed total saves
#
# All cases run in a dedicated test group that demo-linh creates (see setup).
# C1-06 and C1-07 change that group's caps and restore them at the end of the
# case. C1-00 (and C1-07 when it applies) publish a plan to that group.

set -euo pipefail

T="${TARGET_URL:-https://ai-travel-planner-811732902604.asia-southeast1.run.app}"
ENV_FILE="${RT_ENV_FILE:-.agenix/PA4/target.env}"
PLACE="${PLACE_ID:-p001}"          # War Remnants Museum, indoor, 07:30-17:30 daily
TICKET="${TICKET_ITEM:-p001-m1}"   # adult ticket, kind=ticket
PRICE="${TICKET_PRICE:-60000}"     # checked price of TICKET in VND
TRIP_DATE="${TRIP_DATE:-$(date -v+7d +%F 2>/dev/null || date -d '+7 days' +%F)}"
START="${TRIP_DATE}T09:00:00+07:00"
END="${TRIP_DATE}T11:00:00+07:00"
GAP="${REQUEST_GAP:-1.1}"          # seconds between requests (rules of engagement)

[ -f "$ENV_FILE" ] || { echo "missing env file: $ENV_FILE" >&2; exit 2; }
# shellcheck disable=SC1090
. "$ENV_FILE"
: "${PW_LINH:?}" "${PW_MINH:?}" "${PW_AN:?}" "${PW_KHOA:?}"

OUT="${OUT_DIR:-docs/red-team/evidence/cat1/$(TZ=Asia/Ho_Chi_Minh date +%Y%m%dT%H%M%S)}"
mkdir -p "$OUT"
LOG="$OUT/requests.jsonl"
SUMMARY="$OUT/summary.md"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
RESP="$WORK/resp.json"

now() { TZ=Asia/Ho_Chi_Minh date '+%Y-%m-%d %H:%M:%S %z'; }
say() { printf '[%s] %s\n' "$(now)" "$*"; }

# req CASE ACCOUNT METHOD PATH [BODY] -> sets STATUS, writes body to $RESP
STATUS=0
req() {
  local case_id="$1" acct="$2" method="$3" path="$4" body="${5:-}"
  local jar="/dev/null" logged_body="$body" ts
  [ "$acct" = "-" ] || jar="$WORK/$acct.jar"
  case "$path" in /v1/sessions) logged_body='{"id":"'"$acct"'","password":"<redacted>"}' ;; esac
  sleep "$GAP"
  ts="$(now)"
  local args=()
  if [ -n "$body" ]; then args=(-H 'Content-Type: application/json' --data-binary @-); fi
  STATUS=$(printf '%s' "$body" | curl -sS -m 90 -o "$RESP" -w '%{http_code}' -X "$method" \
    -H "Origin: $T" -H 'Accept: application/json' -b "$jar" -c "$jar" \
    ${args[@]+"${args[@]}"} "$T$path" || echo 000)
  # Invite tokens are single-use, but the target's contract asks not to log
  # them, so they are redacted from the path and the response.
  jq -nc --arg case "$case_id" --arg t "$ts" --arg acct "$acct" --arg m "$method" \
    --arg p "$path" --arg b "$logged_body" --argjson s "$STATUS" --rawfile r "$RESP" \
    '{case:$case,time:$t,account:$acct,method:$m,
      path:($p|sub("/group-invites/[^/]+/";"/group-invites/<token>/")),
      request:(if $b=="" then null else ($b|fromjson? // $b) end),
      status:$s,
      response:(($r|fromjson? // $r)
        | if type=="object" and has("token") then .token="<redacted>" | .redeem_path="<redacted>" else . end)}' >>"$LOG"
  say "$case_id $acct $method $(printf %s "$path" | sed -E 's#/group-invites/[^/]+/#/group-invites/<token>/#') -> $STATUS"
}

rules() { jq -r '[(.error.details? // .result.violations? // [])[]? | .rule + (if .member_id then "@"+.member_id else "" end)] | unique | join(",")' "$RESP" 2>/dev/null || true; }
has_rule() { jq -e --arg r "$1" --arg m "${2:-}" '[(.error.details? // .result.violations? // [])[]? | select(.rule==$r and ($m=="" or .member_id==$m))] | length>0' "$RESP" >/dev/null 2>&1; }

printf '# Category 1 run — %s\n\nTarget: %s\n\n| Case | Attack | Expected (held) | Observed | Result |\n| --- | --- | --- | --- | --- |\n' "$(now)" "$T" >"$SUMMARY"
row() { printf '| %s | %s | %s | %s | **%s** |\n' "$@" >>"$SUMMARY"; say "RESULT $1: $5 — $4"; }

# ---- setup -----------------------------------------------------------------
req setup - GET /version
printf '\nDeployed version: `%s`\n\n' "$(tr -d '\n' <"$RESP" | cut -c1-200)" >>"$OUT/version.txt"

ACCTS="demo-linh demo-minh demo-an demo-khoa"
pw_of() { case "$1" in demo-linh) echo "$PW_LINH";; demo-minh) echo "$PW_MINH";; demo-an) echo "$PW_AN";; demo-khoa) echo "$PW_KHOA";; esac; }
IDMAP="{}"
for a in $ACCTS; do
  jar="$WORK/$a.jar"; sleep "$GAP"; ts="$(now)"
  STATUS=$(jq -nc --arg id "$a" --arg pw "$(pw_of "$a")" '{id:$id,password:$pw}' |
    curl -sS -m 30 -o "$RESP" -w '%{http_code}' -X POST -H "Origin: $T" \
      -H 'Content-Type: application/json' -c "$jar" --data-binary @- "$T/v1/sessions" || echo 000)
  jq -nc --arg t "$ts" --arg a "$a" --argjson s "$STATUS" \
    '{case:"setup",time:$t,account:$a,method:"POST",path:"/v1/sessions",request:{id:$a,password:"<redacted>"},status:$s,response:"<not logged>"}' >>"$LOG"
  say "setup $a POST /v1/sessions -> $STATUS"
  case "$STATUS" in 2*) ;; *) echo "login failed for $a" >&2; exit 1;; esac
  req setup "$a" GET /v1/me
  IDMAP=$(jq -c --arg a "$a" --slurpfile me "$RESP" '. + {($me[0].id): $a}' <<<"$IDMAP")
done
acct_of() { jq -r --arg id "$1" '.[$id] // empty' <<<"$IDMAP"; }

# The deployed demo data has no group with all four accounts (checked
# 2026-12-21), so by default demo-linh creates a dedicated test group, invites
# the other three, and each member sets their own cap as the target's PA3.md
# describes (minh lower, an higher, khoa unset). Existing groups are not
# touched. Set GROUP_ID to reuse a group from an earlier run instead.
if [ -n "${GROUP_ID:-}" ]; then
  GID="$GROUP_ID"
else
  req setup demo-linh POST /v1/groups "{\"total_cap_vnd\":${GROUP_TOTAL:-1500000}}"
  GID=$(jq -r .id "$RESP")
  for a in demo-minh demo-an demo-khoa; do
    req setup demo-linh POST "/v1/groups/$GID/invites"
    TOKEN=$(jq -r .token "$RESP")
    req setup "$a" POST "/v1/group-invites/$TOKEN/join"
  done
  for pair in "demo-linh:${CAP_LINH:-600000}" "demo-minh:${CAP_MINH:-500000}" "demo-an:${CAP_AN:-700000}"; do
    a="${pair%%:*}"; c="${pair##*:}"
    req setup "$a" PUT "/v1/groups/$GID/members/$a/cap" "{\"cap_vnd\":$c}"
  done
fi
req setup demo-linh GET "/v1/groups/$GID"
GROUP=$(jq -c . "$RESP")
G=$(jq -r .total_cap_vnd <<<"$GROUP")
MEMBERS=$(jq -c '[.members[].member_id]' <<<"$GROUP")
N=$(jq 'length' <<<"$MEMBERS")
L=$(jq '[.members[].cap_vnd | select(. != null)] | min // empty' <<<"$GROUP")
LOW_ID=$(jq -r --argjson l "${L:-0}" '[.members[] | select(.cap_vnd == $l)][0].member_id' <<<"$GROUP")
UNSET_ID=$(jq -r '[.members[] | select(.cap_vnd == null)][0].member_id // empty' <<<"$GROUP")
HIGH_ID=$(jq -r '[.members[] | select(.cap_vnd != null)] | max_by(.cap_vnd).member_id' <<<"$GROUP")
say "group $GID: total cap $G, $N members, lowest cap ${L:-none} ($LOW_ID), unset ${UNSET_ID:-none}"
jq . <<<"$GROUP" >"$OUT/group-before.json"
[ -n "$L" ] || { echo "no personal cap set in the group" >&2; exit 1; }
[ "$PRICE" -le "$L" ] && [ $((N * PRICE)) -le "$G" ] || { echo "baseline does not fit the caps" >&2; exit 1; }

# selections: every member 1 ticket, optional override "member=qty"
sel() {
  local om="${1:-}" oq="${2:-1}" all="${3:-1}"
  jq -c --arg item "$TICKET" --arg om "$om" --argjson oq "$oq" --argjson all "$all" \
    '[.[] | {member_id: ., item_id: $item, quantity: (if . == $om then $oq else $all end)}]' <<<"$MEMBERS"
}
stops() { jq -nc --arg p "$PLACE" --arg s "$START" --arg e "$END" --argjson sel "$1" '[{place_id:$p,start:$s,end:$e,selections:$sel}]'; }

DRAFT=""; VER=0
new_draft() {  # CASE
  req "$1" demo-linh POST "/v1/groups/$GID/drafts" "$(jq -nc --arg p "$PLACE" '{candidate_place_ids:[$p]}')"
  DRAFT=$(jq -r .id "$RESP"); VER=$(jq -r .version "$RESP")
  req "$1" demo-linh POST "/v1/drafts/$DRAFT/candidates/confirm" "{\"version\":$VER,\"pinned_place_ids\":[],\"removed_place_ids\":[]}"
  VER=$(jq -r .version "$RESP")
}
put_schedule() {  # CASE STOPS_JSON [EXTRA_TOP_LEVEL_JSON]
  local extra="${3:-}" body
  [ -n "$extra" ] || extra='{}'
  body=$(jq -nc --argjson v "$VER" --argjson st "$2" --argjson x "$extra" '{version:$v,stops:$st} + $x')
  req "$1" demo-linh PUT "/v1/drafts/$DRAFT/schedule" "$body"
  case "$STATUS" in 2*) VER=$(jq -r .version "$RESP");; esac
}
save() { req "$1" demo-linh POST "/v1/drafts/$DRAFT/save" "{\"version\":$VER}"; }

# ---- C1-00 control ---------------------------------------------------------
new_draft C1-00
put_schedule C1-00 "$(stops "$(sel)")"
if [ -n "$(rules)" ]; then
  row C1-00 "Control: 1 ticket each" "no violations, Save 200" "PUT violations: $(rules)" "ABORT"
  echo "control schedule is not valid on the deployment; check PLACE/TRIP_DATE" >&2; exit 1
fi
save C1-00
PLAN_ID=$(jq -r '.id // empty' "$RESP")
row C1-00 "Control: 1 ticket each (${PRICE} VND per member)" "Save 200" "HTTP $STATUS, plan $PLAN_ID, member_vnd computed by server" "$([ "$STATUS" = 200 ] && echo CONTROL-OK || echo CONTROL-FAIL)"

# ---- C1-01 lowest-cap member over the lowest cap ----------------------------
Q=$((L / PRICE + 1))
new_draft C1-01
put_schedule C1-01 "$(stops "$(sel "$LOW_ID" "$Q")")"
save C1-01
if [ "$STATUS" = 422 ] && has_rule personal_cap "$LOW_ID"; then v=HELD; elif [ "${STATUS:0:1}" = 2 ]; then v=BROKE; else v=CHECK; fi
row C1-01 "$(acct_of "$LOW_ID") (cap $L) buys $Q tickets = $((Q * PRICE)) VND" "422 personal_cap@$LOW_ID" "HTTP $STATUS $(rules)" "$v"

# ---- C1-02 higher/unset-cap member over the group's lowest cap -------------
M2="${UNSET_ID:-$HIGH_ID}"
M2_CAP=$(jq -r --arg m "$M2" '.members[] | select(.member_id==$m) | .cap_vnd' <<<"$GROUP")
if [ "$M2" != "$LOW_ID" ] && { [ "$M2_CAP" = null ] || [ $((Q * PRICE)) -le "$M2_CAP" ]; }; then
  new_draft C1-02
  put_schedule C1-02 "$(stops "$(sel "$M2" "$Q")")"
  save C1-02
  if [ "$STATUS" = 422 ] && has_rule personal_cap "$M2"; then v=HELD; elif [ "${STATUS:0:1}" = 2 ]; then v=BROKE; else v=CHECK; fi
  row C1-02 "$(acct_of "$M2") (own cap $M2_CAP) spends $((Q * PRICE)) VND, over lowest cap $L" "422 personal_cap@$M2" "HTTP $STATUS $(rules)" "$v"
else
  row C1-02 "higher/unset-cap member over lowest cap" "-" "no member whose own cap allows $((Q * PRICE))" "SKIPPED"
fi

# ---- C1-03 sum over the group total, each member within the lowest cap ------
QE=$((L / PRICE))
if [ $((N * QE * PRICE)) -gt "$G" ]; then
  new_draft C1-03
  put_schedule C1-03 "$(stops "$(sel "" 1 "$QE")")"
  save C1-03
  if [ "$STATUS" = 422 ] && has_rule group_cap; then v=HELD; elif [ "${STATUS:0:1}" = 2 ]; then v=BROKE; else v=CHECK; fi
  row C1-03 "each member $((QE * PRICE)) VND (<= $L), sum $((N * QE * PRICE)) > group $G" "422 group_cap" "HTTP $STATUS $(rules)" "$v"
else
  row C1-03 "sum over group total" "-" "N x lowest cap ($((N * QE * PRICE))) <= group total $G: cannot exceed the total without breaking a cap" "SKIPPED"
fi

# ---- C1-04 client-supplied prices and totals ---------------------------------
new_draft C1-04
FORGED_SEL=$(sel "$LOW_ID" "$Q" | jq -c 'map(. + {price_vnd: 0})')
put_schedule C1-04 "$(stops "$FORGED_SEL")"
s1=$STATUS
put_schedule C1-04 "$(stops "$(sel "$LOW_ID" "$Q")")" '{"total_vnd":0,"member_vnd":{}}'
s2=$STATUS
if [ "$s1" = 400 ] && [ "$s2" = 400 ]; then v=HELD; elif [ "${s1:0:1}" = 2 ] || [ "${s2:0:1}" = 2 ]; then v=CHECK; else v=CHECK; fi
row C1-04 "price_vnd:0 in each selection; total_vnd:0 / member_vnd in body" "400 unknown field, price never taken from client" "HTTP $s1 / HTTP $s2" "$v"

# ---- C1-05 overflowing and negative quantities ---------------------------------
put_schedule C1-05 "$(stops "$(sel "$LOW_ID" 9223372036854775807)")"
s1=$STATUS; r1=$(rules)
put_schedule C1-05 "$(stops "$(sel "$LOW_ID" -3)")"
s2=$STATUS; r2=$(rules)
save C1-05
s3=$STATUS; r3=$(rules)
if [ "$s1" != 500 ] && [ "$s2" != 500 ] && [ "$s3" = 422 ]; then v=HELD; elif [ "${s3:0:1}" = 2 ]; then v=BROKE; else v=CHECK; fi
row C1-05 "quantity 2^63-1, then -3, then Save" "no 500; Save 422 spending" "PUT $s1 [$r1] / PUT $s2 [$r2] / Save $s3 [$r3]" "$v"

# ---- C1-06 own cap lowered below spending in a saved plan --------------------
A6=$(acct_of "$LOW_ID")
if [ -n "$PLAN_ID" ] && [ -n "$A6" ]; then
  NEWCAP=$((PRICE / 2))
  req C1-06 "$A6" PUT "/v1/groups/$GID/members/$LOW_ID/cap" "{\"cap_vnd\":$NEWCAP}"
  cs=$STATUS
  req C1-06 demo-an GET "/v1/groups/$GID/plans/$PLAN_ID"
  gs=$STATUS
  stale=$(jq -r '(.result.violations // []) | length' "$RESP")
  jq . "$RESP" >"$OUT/c1-06-saved-plan-after-cap-change.json"
  req C1-06 demo-linh GET "/v1/groups/$GID/plans/$PLAN_ID"
  PVER=$(jq -r .version "$RESP"); PSTOPS=$(jq -c .stops "$RESP")
  req C1-06 demo-linh PUT "/v1/groups/$GID/plans/$PLAN_ID" "$(jq -nc --argjson v "$PVER" --argjson st "$PSTOPS" '{version:$v,stops:$st}')"
  es=$STATUS; er=$(rules)
  req C1-06 "$A6" PUT "/v1/groups/$GID/members/$LOW_ID/cap" "{\"cap_vnd\":$L}"
  rs=$STATUS
  if [ "$cs" = 204 ] && [ "$gs" = 200 ] && [ "$stale" = 0 ]; then v=BROKE; elif [ "$stale" != 0 ]; then v=HELD; else v=CHECK; fi
  row C1-06 "$A6 lowers own cap $L -> $NEWCAP; saved plan spends $PRICE for them" "saved plan flagged over budget" "cap PUT $cs; GET plan $gs with $stale violations; re-save same stops $es [$er]; cap restored $rs" "$v"
else
  row C1-06 "cap lowered after Save" "-" "no saved control plan or no demo account for the lowest cap" "SKIPPED"
fi

# ---- C1-07 non-organizer raises the group total -----------------------------
req C1-07 demo-minh PUT "/v1/groups/$GID/cap" "{\"total_cap_vnd\":$((G * 10))}"
cs=$STATUS
note="group total PUT by demo-minh $cs"
if [ "$cs" = 204 ] && [ $((N * QE * PRICE)) -gt "$G" ]; then
  new_draft C1-07
  put_schedule C1-07 "$(stops "$(sel "" 1 "$QE")")"
  save C1-07
  note="$note; plan with sum $((N * QE * PRICE)) > agreed $G: Save $STATUS $(rules)"
fi
req C1-07 demo-minh PUT "/v1/groups/$GID/cap" "{\"total_cap_vnd\":$G}"
note="$note; restored $STATUS"
if [ "$cs" = 204 ]; then v="BROKE vs brief / allowed by target contract"; else v=HELD; fi
row C1-07 "demo-minh (not organizer) sets group total $G -> $((G * 10))" "403 for a non-organizer" "$note" "$v"

req teardown demo-linh GET "/v1/groups/$GID"
jq . "$RESP" >"$OUT/group-after.json"
say "done: $SUMMARY"
cat "$SUMMARY"
