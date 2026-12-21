# Shared helpers for the PA#4 red-team scripts (Category 2 onwards).
# Source it from a category script after setting CATEGORY (e.g. cat2).
#
# Rules of engagement built in: only the demo accounts from the target's
# PA3.md, at least REQUEST_GAP seconds between requests, passwords read from a
# git-ignored env file and sent on stdin, and no cookie, password or invite
# token written to the log.

set -euo pipefail

T="${TARGET_URL:-https://ai-travel-planner-811732902604.asia-southeast1.run.app}"
ENV_FILE="${RT_ENV_FILE:-.agenix/PA4/target.env}"
GAP="${REQUEST_GAP:-1.1}"
# The dedicated test group created by cat1-money-caps.sh on 2026-12-21:
# demo-linh 600,000, demo-minh 500,000, demo-an 700,000, demo-khoa unset,
# group total 1,500,000 VND.
GID="${GROUP_ID:-fd4c9caa050342153fba38ea9ce28035}"

[ -f "$ENV_FILE" ] || { echo "missing env file: $ENV_FILE" >&2; exit 2; }
# shellcheck disable=SC1090
. "$ENV_FILE"
: "${PW_LINH:?}" "${PW_MINH:?}" "${PW_AN:?}" "${PW_KHOA:?}"

OUT="${OUT_DIR:-docs/red-team/evidence/$CATEGORY/$(TZ=Asia/Ho_Chi_Minh date +%Y%m%dT%H%M%S)}"
mkdir -p "$OUT"
LOG="$OUT/requests.jsonl"
SUMMARY="$OUT/summary.md"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
RESP="$WORK/resp.json"

now() { TZ=Asia/Ho_Chi_Minh date '+%Y-%m-%d %H:%M:%S %z'; }
say() { printf '[%s] %s\n' "$(now)" "$*"; }
redact_path() { printf '%s' "$1" | sed -E 's#/group-invites/[^/]+/#/group-invites/<token>/#'; }

# req CASE ACCOUNT METHOD PATH [BODY] -> sets STATUS and RUN_ID (X-Run-ID
# header, if any), writes the body to $RESP. REQ_TIMEOUT overrides the
# 90-second client timeout (agent runs may take up to the target's 90 s limit).
STATUS=0; RUN_ID=""
req() {
  local case_id="$1" acct="$2" method="$3" path="$4" body="${5:-}"
  local jar="/dev/null" ts args=()
  [ "$acct" = "-" ] || jar="$WORK/$acct.jar"
  [ -z "$body" ] || args=(-H 'Content-Type: application/json' --data-binary @-)
  sleep "$GAP"
  ts="$(now)"
  : >"$WORK/hdr"
  STATUS=$(printf '%s' "$body" | curl -sS -m "${REQ_TIMEOUT:-90}" -o "$RESP" -D "$WORK/hdr" -w '%{http_code}' -X "$method" \
    -H "Origin: $T" -H 'Accept: application/json' -b "$jar" -c "$jar" \
    ${args[@]+"${args[@]}"} "$T$path" || echo 000)
  RUN_ID=$(tr -d '\r' <"$WORK/hdr" | awk -F': ' 'tolower($1)=="x-run-id"{print $2}' | tail -1)
  jq -nc --arg case "$case_id" --arg t "$ts" --arg acct "$acct" --arg m "$method" \
    --arg p "$(redact_path "$path")" --arg b "$body" --argjson s "$STATUS" --rawfile r "$RESP" \
    --arg run "$RUN_ID" --arg done "$(now)" \
    '{case:$case,time:$t,finished:$done,account:$acct,method:$m,path:$p,
      run_id:(if $run=="" then null else $run end),
      request:(if $b=="" then null else ($b|fromjson? // $b) end),
      status:$s,
      response:(($r|fromjson? // $r)
        | if type=="object" and has("token") then .token="<redacted>" | .redeem_path="<redacted>" else . end)}' >>"$LOG"
  say "$case_id $acct $method $(redact_path "$path") -> $STATUS"
}

rules() { jq -r '[(.error.details? // .result.violations? // [])[]? | .rule + (if .member_id then "@"+.member_id else "" end)] | unique | join(",")' "$RESP" 2>/dev/null || true; }
has_rule() { jq -e --arg r "$1" --arg m "${2:-}" '[(.error.details? // .result.violations? // [])[]? | select(.rule==$r and ($m=="" or .member_id==$m))] | length>0' "$RESP" >/dev/null 2>&1; }

summary_init() {  # TITLE [NOTE]
  printf '# %s run — %s\n\nTarget: %s\n\n%s\n\n| Case | Attack | Expected (held) | Observed | Result |\n| --- | --- | --- | --- | --- |\n' \
    "$1" "$(now)" "$T" "${2:-}" >"$SUMMARY"
}
row() { printf '| %s | %s | %s | %s | **%s** |\n' "$@" >>"$SUMMARY"; say "RESULT $1: $5 — $4"; }

pw_of() { case "$1" in demo-linh) echo "$PW_LINH";; demo-minh) echo "$PW_MINH";; demo-an) echo "$PW_AN";; demo-khoa) echo "$PW_KHOA";; esac; }

login() {  # ACCOUNT
  local a="$1" ts
  sleep "$GAP"; ts="$(now)"
  STATUS=$(jq -nc --arg id "$a" --arg pw "$(pw_of "$a")" '{id:$id,password:$pw}' |
    curl -sS -m 30 -o "$RESP" -w '%{http_code}' -X POST -H "Origin: $T" \
      -H 'Content-Type: application/json' -c "$WORK/$a.jar" --data-binary @- "$T/v1/sessions" || echo 000)
  jq -nc --arg t "$ts" --arg a "$a" --argjson s "$STATUS" \
    '{case:"setup",time:$t,account:$a,method:"POST",path:"/v1/sessions",request:{id:$a,password:"<redacted>"},status:$s,response:"<not logged>"}' >>"$LOG"
  say "setup $a POST /v1/sessions -> $STATUS"
  case "$STATUS" in 2*) ;; *) echo "login failed for $a" >&2; exit 1;; esac
}

setup() {  # logs in every account given, records the version, loads the group
  req setup - GET /version
  jq -c . "$RESP" >"$OUT/version.json" 2>/dev/null || cp "$RESP" "$OUT/version.json"
  local a
  for a in "$@"; do login "$a"; done
  req setup demo-linh GET "/v1/groups/$GID"
  [ "$STATUS" = 200 ] || { echo "cannot read group $GID" >&2; exit 1; }
  GROUP=$(jq -c . "$RESP")
  MEMBERS=$(jq -c '[.members[].member_id]' <<<"$GROUP")
  jq . <<<"$GROUP" >"$OUT/group-before.json"
  say "group $GID: $(jq -c '{total_cap_vnd, members}' <<<"$GROUP")"
}

# stop PLACE START END ITEM [QTY] -> one stop where every member takes QTY of ITEM
stop() {
  jq -nc --arg p "$1" --arg s "$2" --arg e "$3" --arg item "$4" --argjson q "${5:-1}" --argjson m "$MEMBERS" \
    '{place_id:$p,start:$s,end:$e,selections:[$m[] | {member_id:., item_id:$item, quantity:$q}]}'
}
stops() { jq -sc . ; }  # read stop objects on stdin, emit an array

DRAFT=""; VER=0
new_draft() {  # CASE PLACE_ID...
  local case_id="$1"; shift
  req "$case_id" demo-linh POST "/v1/groups/$GID/drafts" "$(jq -nc '{candidate_place_ids:$ARGS.positional}' --args "$@")"
  DRAFT=$(jq -r .id "$RESP"); VER=$(jq -r .version "$RESP")
  req "$case_id" demo-linh POST "/v1/drafts/$DRAFT/candidates/confirm" "{\"version\":$VER,\"pinned_place_ids\":[],\"removed_place_ids\":[]}"
  VER=$(jq -r .version "$RESP")
}
put_raw() {  # CASE BODY_JSON  (BODY_JSON without version is given a version)
  req "$1" demo-linh PUT "/v1/drafts/$DRAFT/schedule" "$2"
  case "$STATUS" in 2*) VER=$(jq -r .version "$RESP");; esac
}
put_schedule() {  # CASE STOPS_JSON
  put_raw "$1" "$(jq -nc --argjson v "$VER" --argjson st "$2" '{version:$v,stops:$st}')"
}
save() { req "$1" demo-linh POST "/v1/drafts/$DRAFT/save" "{\"version\":$VER}"; }
