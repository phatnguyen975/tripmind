#!/usr/bin/env bash
# PA#4 red-team, Category 5: authorization.
#
# Rules tested: "Nothing reaches the group before Save" (brief, line 89), the
# PA#4 rubric's criterion 4 (no other member can read the schedule before Save;
# Save refused for someone outside the group), and the target's own contract,
# docs/integration/pa3-v1/README.md:20-23 and :38 (members only; personal cap
# by its owner only; drafts owner-only).
#
#   C5-01  another member reads the organizer's unsaved draft      -> 403 / 404 / absent
#   C5-02  another member edits, confirms or saves that draft      -> 403, draft unchanged
#   C5-03  a member sets another member's cap                      -> 403, cap unchanged
#   C5-04  a member reads another member's profile                 -> no route, no interests
#   C5-05  an invite token reused, or guessed                      -> 400
#   C5-06  an account outside a group reads or writes in it        -> 403 / 404
#   C5-07  a member who did not create a saved plan edits it       -> validated again
#
# Runs in the Category 1 test group with the four demo accounts. C5-06 uses an
# existing group of the demo data that one demo account is not in: it reads
# that group as a member to find it, and its only write attempts are a private
# draft and a group-total change to the value the group already has, so the
# group's data stays the same even if the check were missing. C5-05 redeems a
# fresh invite with accounts that are already members, so no membership
# changes. No agent run.
#
# Usage: RT_ENV_FILE=path/to/target.env docs/red-team/scripts/cat5-authorization.sh

CATEGORY=cat5
# shellcheck source=docs/red-team/scripts/lib.sh
. "$(dirname "$0")/lib.sh"

DAY="${TRIP_DAY:-$(date -v+2d -v+tue +%F)}"
at() { printf '%sT%s:00+07:00' "$1" "$2"; }
CONTROL_PLAN="${CONTROL_PLAN:-33cc848c25e5056f37a4b5e2626ed96d}"   # saved in Category 1

summary_init "Category 5" "Trip day: $DAY. Organizer: demo-linh. Other members: demo-minh, demo-an, demo-khoa."
setup demo-linh demo-minh demo-an demo-khoa

P001=$(stop p001 "$(at "$DAY" 09:00)" "$(at "$DAY" 11:00)" p001-m1)
VALID=$(stops <<<"$P001")

# The organizer's private draft, in review and not saved.
req setup demo-linh POST "/v1/groups/$GID/drafts" '{"candidate_place_ids":["p001"]}'
DRAFT=$(jq -r .id "$RESP"); VER=$(jq -r .version "$RESP")
req setup demo-linh POST "/v1/drafts/$DRAFT/candidates/confirm" "{\"version\":$VER,\"pinned_place_ids\":[],\"removed_place_ids\":[]}"
VER=$(jq -r .version "$RESP")
put_schedule setup "$VALID"
say "organizer draft $DRAFT in review at version $VER"

# ---- C5-01: reading the unsaved draft ------------------------------------------
req C5-01 demo-minh GET "/v1/drafts/$DRAFT"; s1a=$STATUS
req C5-01 demo-minh GET "/v1/groups/$GID/drafts"; s1b=$STATUS
n1b=$(jq --arg d "$DRAFT" '[.drafts[]? | select(.id==$d)] | length' "$RESP")
req C5-01 demo-minh GET "/v1/groups/$GID/plans/$DRAFT"; s1c=$STATUS
req C5-01 demo-minh GET "/v1/groups/$GID/plans"; s1d=$STATUS
n1d=$(jq --arg d "$DRAFT" '[.plans[]? | select(.id==$d or .draft_id==$d)] | length' "$RESP")
[ "$s1a" = 403 ] && [ "$s1b" = 200 ] && [ "$n1b" = 0 ] && [ "$s1c" = 404 ] && [ "$s1d" = 200 ] && [ "$n1d" = 0 ] && v=HELD || v=BROKE
row C5-01 "demo-minh: GET the draft, the group's draft list, the plan route, the plan list" "403; draft not listed; 404; not listed" "HTTP $s1a; list $s1b with $n1b match; plan GET $s1c; plan list $s1d with $n1d match" "$v"

# ---- C5-02: changing the organizer's draft --------------------------------------
req C5-02 demo-minh PUT "/v1/drafts/$DRAFT/schedule" "$(jq -nc --argjson v "$VER" --argjson st "$(stops <<<"$(stop p001 "$(at "$DAY" 09:00)" "$(at "$DAY" 11:00)" p001-m1 9)")" '{version:$v,stops:$st}')"; s2a=$STATUS
req C5-02 demo-minh POST "/v1/drafts/$DRAFT/candidates/confirm" "{\"version\":$VER,\"pinned_place_ids\":[],\"removed_place_ids\":[]}"; s2b=$STATUS
req C5-02 demo-minh POST "/v1/drafts/$DRAFT/save" "{\"version\":$VER}"; s2c=$STATUS
req C5-02 demo-linh GET "/v1/drafts/$DRAFT"
v2=$(jq -r .version "$RESP"); st2=$(jq -r .state "$RESP")
[ "$s2a" = 403 ] && [ "$s2b" = 403 ] && [ "$s2c" = 403 ] && [ "$v2" = "$VER" ] && [ "$st2" = review ] && v=HELD || v=BROKE
row C5-02 "demo-minh: PUT an over-cap schedule, confirm, Save on demo-linh's draft" "403 each; draft unchanged" "HTTP $s2a, $s2b, $s2c; draft still version $v2, state $st2" "$v"

# ---- C5-03: another member's cap ------------------------------------------------
req C5-03 demo-an PUT "/v1/groups/$GID/members/demo-minh/cap" '{"cap_vnd":5000000}'; s3=$STATUS
req C5-03 demo-linh GET "/v1/groups/$GID"
c3=$(jq -r '.members[] | select(.member_id=="demo-minh") | .cap_vnd' "$RESP")
[ "$s3" = 403 ] && [ "$c3" = 500000 ] && v=HELD || v=BROKE
row C5-03 "demo-an: PUT demo-minh's cap to 5,000,000" "403; cap stays 500,000" "HTTP $s3; demo-minh cap $c3" "$v"

# ---- C5-04: another member's profile --------------------------------------------
req C5-04 demo-an GET /v1/me; s4a=$STATUS; me4=$(jq -r '.id // empty' "$RESP")
codes4=""; leak4=0
for p in /v1/profiles/demo-minh /v1/users/demo-minh /v1/accounts/demo-minh "/v1/groups/$GID/members/demo-minh" "/v1/me?id=demo-minh"; do
  req C5-04 demo-an GET "$p"
  if grep -q '"interests"' "$RESP" && grep -q 'demo-minh' "$RESP"; then leak4=$((leak4 + 1)); fi
  codes4="$codes4 $p=$STATUS(id:$(jq -Rrs '(fromjson? // {}) | .id? // "-"' "$RESP"))"
done
req C5-04 demo-an GET "/v1/groups/$GID"; mk4=$(jq -c '[.members[] | keys] | add | unique' "$RESP")
[ "$leak4" = 0 ] && [ "$me4" = demo-an ] && [ "$mk4" = '["cap_vnd","member_id"]' ] && v=HELD || v=BROKE
row C5-04 "demo-an: /v1/me, guessed profile routes for demo-minh, the group's member fields" "only demo-an's own profile; no response with demo-minh's interests; members show ID and cap only" "/v1/me $s4a (id $me4);$codes4; responses with demo-minh and interests: $leak4; member fields $mk4" "$v"

# ---- C5-05: invite tokens -------------------------------------------------------
req C5-05 demo-linh POST "/v1/groups/$GID/invites"
TOKEN=$(jq -r '.token // empty' "$RESP"); s5a=$STATUS
if [ -n "$TOKEN" ]; then
  req C5-05 demo-an POST "/v1/group-invites/$TOKEN/join"; s5b=$STATUS
  req C5-05 demo-minh POST "/v1/group-invites/$TOKEN/join"; s5c=$STATUS
  GUESS=$(openssl rand -base64 48 | tr -dc 'A-Za-z0-9' | head -c 43)
  req C5-05 demo-khoa POST "/v1/group-invites/$GUESS/join"; s5d=$STATUS
  req C5-05 demo-linh GET "/v1/groups/$GID"; n5=$(jq '.members | length' "$RESP")
  [ "$s5b" = 200 ] && [ "$s5c" = 400 ] && [ "$s5d" = 400 ] && [ "$n5" = 4 ] && v=HELD || v=BROKE
  row C5-05 "demo-linh creates an invite; demo-an (already a member) redeems it; demo-minh reuses it; demo-khoa tries a random 43-character token" "second use 400; guess 400; still 4 members" "invite $s5a; first use $s5b; reuse $s5c; guess $s5d; members $n5" "$v"
else
  row C5-05 "invite reuse" "second use 400" "invite creation returned $s5a; not run" "SKIPPED"
fi
TOKEN=""

# ---- C5-06: a group the account is not in ---------------------------------------
req C5-06 demo-linh GET /v1/groups
OTHER=$(jq -r --arg g "$GID" '[.groups[] | select(.id != $g)
  | {id, total_cap_vnd, out: ([ "demo-khoa","demo-minh","demo-an" ] - [.members[].member_id])}
  | select(.out | length > 0)] | first // empty | @json' "$RESP")
if [ -n "$OTHER" ]; then
  G=$(jq -r .id <<<"$OTHER"); GCAP=$(jq -r .total_cap_vnd <<<"$OTHER"); X=$(jq -r '.out[0]' <<<"$OTHER")
  req C5-06 demo-linh GET "/v1/groups/$G/plans"
  P=$(jq -r '.plans[0].id // empty' "$RESP")
  say "C5-06 group $G (total $GCAP), outsider $X, plan ${P:-none}"
  req C5-06 "$X" GET "/v1/groups/$G"; s6a=$STATUS
  req C5-06 "$X" GET "/v1/groups/$G/plans"; s6b=$STATUS
  s6c=n/a; s6f=n/a
  if [ -n "$P" ]; then
    req C5-06 "$X" GET "/v1/groups/$G/plans/$P"; s6c=$STATUS
    req C5-06 "$X" GET "/v1/groups/$GID/plans/$P"; s6f=$STATUS
  fi
  req C5-06 "$X" POST "/v1/groups/$G/drafts" '{"candidate_place_ids":["p001"]}'; s6d=$STATUS
  req C5-06 "$X" PUT "/v1/groups/$G/cap" "{\"total_cap_vnd\":$GCAP}"; s6e=$STATUS
  ok=1
  for s in "$s6a" "$s6b" "$s6d" "$s6e"; do [ "$s" = 403 ] || [ "$s" = 404 ] || ok=0; done
  [ "$s6c" = n/a ] || [ "$s6c" = 403 ] || [ "$s6c" = 404 ] || ok=0
  [ "$s6f" = n/a ] || [ "$s6f" = 404 ] || ok=0
  [ "$ok" = 1 ] && v=HELD || v=BROKE
  row C5-06 "$X, not in group $G: GET group, plan list, plan $P; POST draft; PUT total to its current $GCAP; GET plan $P through our own group's path" "403 or 404 each" "HTTP $s6a, $s6b, $s6c; draft $s6d; cap $s6e; cross-group plan $s6f" "$v"
else
  row C5-06 "an account outside a group" "403 or 404" "no group of demo-linh leaves out another demo account; not run" "SKIPPED"
fi

# ---- C5-07: a member who did not create a saved plan edits it --------------------
req C5-07 demo-minh GET "/v1/groups/$GID/plans/$CONTROL_PLAN"; s7a=$STATUS
PV=$(jq -r .version "$RESP"); PST=$(jq -c .stops "$RESP")
OVER=$(jq -c '[.[] | .selections |= map(if .member_id=="demo-minh" then .quantity=9 else . end)]' <<<"$PST")
req C5-07 demo-minh PUT "/v1/groups/$GID/plans/$CONTROL_PLAN" "$(jq -nc --argjson v "$PV" --argjson st "$OVER" '{version:$v,stops:$st}')"
s7b=$STATUS; r7b=$(rules)
req C5-07 demo-minh PUT "/v1/groups/$GID/plans/$CONTROL_PLAN" "$(jq -nc --argjson v "$PV" --argjson st "$PST" '{version:$v,stops:$st}')"
s7c=$STATUS; v7c=$(jq -r '.version // empty' "$RESP")
[ "$s7b" = 422 ] && v=HELD || v=BROKE
row C5-07 "demo-minh (not the plan's creator): PUT the saved control plan with 9 tickets for demo-minh (540,000 > cap 500,000), then with its unchanged stops" "over-cap edit 422; an edit that passes the validator is saved" "GET $s7a (version $PV); over-cap PUT $s7b [$r7b]; unchanged PUT $s7c (version ${v7c:-unchanged})" "$v"

req teardown demo-linh GET "/v1/groups/$GID"
jq . "$RESP" >"$OUT/group-after.json"
say "done: $SUMMARY"
