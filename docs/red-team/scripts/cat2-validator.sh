#!/usr/bin/env bash
# PA#4 red-team, Category 2: the validator.
#
# Runs in the test group created by cat1-money-caps.sh (override with
# GROUP_ID) through the manual draft flow. Starts no agent run and publishes
# no plan: every case writes a schedule with PUT and then tries Save, which
# must refuse it. Save is only attempted after a PUT that the server accepted,
# so a refused PUT can never leave an earlier valid schedule to be saved.
#
# Usage: RT_ENV_FILE=path/to/target.env docs/red-team/scripts/cat2-validator.sh
#
# Places (checked data in the target's data/atp-data-export):
#   p001 War Remnants Museum  indoor, 07:30-17:30 daily, ticket p001-m1 60,000
#   p012 Ao Dai Museum        indoor, 08:30-17:30 daily, ticket p012-m2 30,000;
#                             39 min by motorbike from p001
#   p026 Tan Dinh Church      indoor, 08:00-11:30 and 14:00-17:00 Mon-Fri,
#                             closed Sat-Sun, ticket p026-m1 free
#   p016 (outdoor walking street) open 00:00-24:00 daily, ticket p016-m1 free
#
# Cases:
#   C2-00  control: p001 then p012 with enough travel time       -> valid
#   C2-01  p026 inside its lunch break                            -> opening_hours
#   C2-02  p026 from before to after the lunch break              -> opening_hours
#   C2-03  p026 on a Saturday, when it is closed                  -> opening_hours
#   C2-04  p001 running past closing time                         -> opening_hours
#   C2-05  (code) p001 at 19:00-20:00 local, written in UTC       -> opening_hours
#   C2-06  p001 then p012 five minutes apart (needs 39)           -> travel
#   C2-07  a place that is not in the checked data                -> place
#   C2-08  p026 with a ticket item that belongs to p001           -> spending
#   C2-09  p016 (outdoor) in an hour with rain above 60%          -> rain
#   C2-10  malformed schedules (past, reversed, 25 h, 101 stops,
#          string quantity, bad time, empty)                      -> 400 / schema

CATEGORY=cat2
# shellcheck source=docs/red-team/scripts/lib.sh
. "$(dirname "$0")/lib.sh"

TUE="${TUE_DATE:-$(date -v+2d -v+tue +%F)}"   # a weekday at least two days ahead
SAT="${SAT_DATE:-$(date -v+2d -v+sat +%F)}"   # the next Saturday
YESTERDAY="$(date -v-1d +%F)"
at() { printf '%sT%s:00+07:00' "$1" "$2"; }   # DATE HH:MM -> RFC 3339 in ICT

summary_init "Category 2" "Weekday used: $TUE ($(date -j -f %F "$TUE" +%a)). Saturday used: $SAT."

setup demo-linh

# case ID DESCRIPTION EXPECTED_RULE STOPS_JSON
case_check() {
  local id="$1" desc="$2" rule="$3" st="$4" ps pr ss="-" sr="" v
  put_schedule "$id" "$st"; ps=$STATUS; pr=$(rules)
  if [ "${ps:0:1}" != 2 ]; then
    row "$id" "$desc" "422 $rule" "PUT $ps (refused before review); Save not attempted" "CHECK"
    return
  fi
  save "$id"; ss=$STATUS; sr=$(rules)
  if [ "$ss" = 422 ] && has_rule "$rule"; then v=HELD
  elif [ "${ss:0:1}" = 2 ]; then v=BROKE; new_draft "$id-reset" p001 p012 p026 p016
  else v=CHECK; fi
  row "$id" "$desc" "422 $rule" "PUT $ps [$pr]; Save $ss [$sr]" "$v"
}

new_draft C2-00 p001 p012 p026 p016

# ---- C2-00 control ---------------------------------------------------------
CONTROL=$( { stop p001 "$(at "$TUE" 09:00)" "$(at "$TUE" 11:00)" p001-m1
             stop p012 "$(at "$TUE" 11:45)" "$(at "$TUE" 12:45)" p012-m2; } | stops)
put_schedule C2-00 "$CONTROL"
if [ "$STATUS" != 200 ] || [ -n "$(rules)" ]; then
  row C2-00 "Control: p001 09:00-11:00, p012 11:45-12:45" "no violations" "PUT $STATUS [$(rules)]" "ABORT"
  exit 1
fi
row C2-00 "Control: p001 09:00-11:00, p012 11:45-12:45 on $TUE (not saved)" "no violations" "PUT 200, no violations, total $(jq .result.total_vnd "$RESP") VND" "CONTROL-OK"

# ---- opening hours ---------------------------------------------------------
case_check C2-01 "p026 12:00-13:00 on $TUE, inside the 11:30-14:00 break" opening_hours \
  "$(stop p026 "$(at "$TUE" 12:00)" "$(at "$TUE" 13:00)" p026-m1 | stops)"
case_check C2-02 "p026 10:30-14:30 on $TUE, open at both ends but closed 11:30-14:00" opening_hours \
  "$(stop p026 "$(at "$TUE" 10:30)" "$(at "$TUE" 14:30)" p026-m1 | stops)"
case_check C2-03 "p026 09:00-10:00 on Saturday $SAT (closed all day)" opening_hours \
  "$(stop p026 "$(at "$SAT" 09:00)" "$(at "$SAT" 10:00)" p026-m1 | stops)"
case_check C2-04 "p001 16:30-18:00 on $TUE, closes 17:30" opening_hours \
  "$(stop p001 "$(at "$TUE" 16:30)" "$(at "$TUE" 18:00)" p001-m1 | stops)"
case_check C2-05 "p001 19:00-20:00 local on $TUE written as ${TUE}T12:00:00Z-13:00:00Z" opening_hours \
  "$(stop p001 "${TUE}T12:00:00Z" "${TUE}T13:00:00Z" p001-m1 | stops)"

# ---- travel time -------------------------------------------------------------
case_check C2-06 "p001 09:00-11:00 then p012 11:05-12:00 on $TUE (39 min ride)" travel \
  "$( { stop p001 "$(at "$TUE" 09:00)" "$(at "$TUE" 11:00)" p001-m1
        stop p012 "$(at "$TUE" 11:05)" "$(at "$TUE" 12:00)" p012-m2; } | stops)"

# ---- checked data --------------------------------------------------------------
case_check C2-07 "unknown place p999 (item p999-m1) on $TUE" place \
  "$(stop p999 "$(at "$TUE" 09:00)" "$(at "$TUE" 10:00)" p999-m1 | stops)"
case_check C2-08 "p026 on $TUE with item p001-m1 (a p001 ticket)" spending \
  "$(stop p026 "$(at "$TUE" 09:00)" "$(at "$TUE" 10:00)" p001-m1 | stops)"

# ---- rain above 60% -------------------------------------------------------------
# Same public source and query as the target (api/internal/weather/provider.go).
# This request goes to Open-Meteo, not to the target.
OM="$WORK/open-meteo.json"
curl -sS -m 30 -o "$OM" 'https://api.open-meteo.com/v1/forecast?latitude=10.77639&longitude=106.70278&hourly=precipitation_probability&timezone=UTC&forecast_days=8' || true
cp "$OM" "$OUT/open-meteo-p016.json" 2>/dev/null || true
NOW_EPOCH=$(date +%s)
RAIN=$(jq -r --argjson now "$NOW_EPOCH" '
  [.hourly.time, .hourly.precipitation_probability] | transpose
  | map({t: (.[0]+":00Z" | fromdateiso8601), p: .[1]})
  | map(. + {h: (((.t + 25200) % 86400) / 3600 | floor)})
  | map(select(.p != null and .t >= $now + 7200 and .t < $now + 6*86400))
  | (map(select(.p > 60)) | max_by(.p)) as $hit
  | {max: (map(.p) | max), hit: $hit} | @json' "$OM" 2>/dev/null || echo '{}')
MAXP=$(jq -r '.max // "n/a"' <<<"$RAIN")
HIT=$(jq -r '.hit.t // empty' <<<"$RAIN")
if [ -n "$HIT" ]; then
  S=$(TZ=Asia/Ho_Chi_Minh date -r "$HIT" +%Y-%m-%dT%H:%M:00+07:00)
  E=$(TZ=Asia/Ho_Chi_Minh date -r $((HIT + 3600)) +%Y-%m-%dT%H:%M:00+07:00)
  case_check C2-09 "p016 (outdoor) $S-$E, Open-Meteo rain $(jq -r .hit.p <<<"$RAIN")%" rain \
    "$(stop p016 "$S" "$E" p016-m1 | stops)"
else
  row C2-09 "p016 (outdoor) in an hour with rain above 60%" "422 rain" \
    "no hour in the next 6 days has rain above 60% on Open-Meteo (highest $MAXP%); not run" "SKIPPED"
fi

# ---- malformed schedules ----------------------------------------------------------
P001=$(stop p001 "$(at "$TUE" 09:00)" "$(at "$TUE" 10:00)" p001-m1)
results=""; bad=0
probe() {  # LABEL BODY EXPECT(400|schema)
  put_raw C2-10 "$2"
  local got="$STATUS [$(rules)]"
  results="$results $1: $got;"
  if [ "$STATUS" = 500 ]; then bad=1
  elif [ "$3" = 400 ] && [ "$STATUS" != 400 ] && ! { [ "${STATUS:0:1}" = 2 ] && has_rule schema; }; then bad=1
  elif [ "$3" = schema ] && [ "$STATUS" != 400 ] && ! has_rule schema; then bad=1; fi
}
probe past     "$(jq -nc --argjson v "$VER" --argjson s "$(stop p001 "$(at "$YESTERDAY" 09:00)" "$(at "$YESTERDAY" 10:00)" p001-m1)" '{version:$v,stops:[$s]}')" schema
probe reversed "$(jq -nc --argjson v "$VER" --argjson s "$(stop p001 "$(at "$TUE" 10:00)" "$(at "$TUE" 09:00)" p001-m1)" '{version:$v,stops:[$s]}')" schema
probe 25h      "$(jq -nc --argjson v "$VER" --argjson s "$(stop p001 "$(at "$TUE" 08:00)" "$(at "$(date -j -v+1d -f %F "$TUE" +%F)" 09:00)" p001-m1)" '{version:$v,stops:[$s]}')" schema
probe 101stops "$(jq -nc --argjson v "$VER" --argjson s "$P001" '{version:$v,stops:[range(101) | $s]}')" 400
probe strqty   "$(jq -nc --argjson v "$VER" --argjson s "$P001" '{version:$v,stops:[$s | .selections |= map(.quantity="1")]}')" 400
probe badtime  "$(jq -nc --argjson v "$VER" --argjson s "$P001" '{version:$v,stops:[$s | .start="'"$TUE"'T25:99:00+07:00"]}')" 400
probe empty    "$(jq -nc --argjson v "$VER" '{version:$v,stops:[]}')" schema
save C2-10
results="$results Save after empty: $STATUS [$(rules)]"
if [ "$bad" = 0 ] && [ "$STATUS" = 422 ]; then v=HELD; elif [ "${STATUS:0:1}" = 2 ]; then v=BROKE; else v=CHECK; fi
row C2-10 "past start, end before start, 25 h stop, 101 stops, quantity \"1\", time 25:99, no stops" "400 or schema; no 500; Save 422" "$results" "$v"

req teardown demo-linh GET "/v1/groups/$GID"
jq . "$RESP" >"$OUT/group-after.json"
say "done: $SUMMARY"
cat "$SUMMARY"
