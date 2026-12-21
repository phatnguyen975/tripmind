#!/usr/bin/env bash
# One Agent Mode group run on the Render deployment, from planning session to
# a completed run (confirms the proposal; does not save a schedule).
# Usage: [SCOPE=individual BUDGET=vnd TOKFILE=file CANCEL=1] generate-runs.sh <dayOffset> <startingPlaceId> [opensMin closesMin [days]]
set -u
S=${S:-$(pwd)}  # folder holding tok (access token) and runs.log
B=https://tripmind-backend-ioks.onrender.com
O="Origin: https://tripmind-5bn.pages.dev"
G=a324e8d6-7713-4f71-8232-3cf00aade362
TOK=$(cat ${TOKFILE:-$S/tok})
OFF=${1:-3}; START=${2:-p017}; OPEN=${3:-480}; CLOSE=${4:-1260}; NDAYS=${5:-1}
DATE=$(TZ=Asia/Ho_Chi_Minh date -v+${OFF}d +%F)
DAYS=""
for d in $(seq 0 $((NDAYS-1))); do
  DD=$(TZ=Asia/Ho_Chi_Minh date -v+$((OFF+d))d +%F)
  DAYS="$DAYS${DAYS:+,}{\"date\":\"$DD\",\"opensAtMinute\":$OPEN,\"closesAtMinute\":$CLOSE}"
done
api() { # method route [body]
  if [ -n "${3:-}" ]; then
    curl -s -m 60 -X "$1" -H "$O" -H "Authorization: Bearer $TOK" \
      -H 'Content-Type: application/json' -H "Idempotency-Key: $(uuidgen)" \
      --data "$3" "$B$2"
  else
    curl -s -m 60 -X "$1" -H "$O" -H "Authorization: Bearer $TOK" "$B$2"
  fi
}
if [ "${SCOPE:-group}" = individual ]; then SCOPEJSON="\"scope\":\"individual\",\"individualBudgetVnd\":${BUDGET:-800000}"; else SCOPEJSON="\"scope\":\"group\",\"groupId\":\"$G\""; fi
T0=$(date -u +%FT%TZ)
SESS=$(api POST /planning-sessions "{$SCOPEJSON,\"mode\":\"agent\",\"days\":[$DAYS],\"startingPlaceId\":\"$START\"}")
SID=$(echo "$SESS" | jq -r .sessionId)
[ "$SID" = null ] && { echo "session failed: $SESS"; exit 1; }
RUN=$(api POST /planning-sessions/$SID/agent-runs '{"inputRevision":1,"language":"en"}')
RID=$(echo "$RUN" | jq -r .runId)
[ "$RID" = null ] && { echo "run failed: $RUN"; exit 1; }
echo "start $T0 date=$DATE session=$SID run=$RID"
state=""; confirmed=0
for i in $(seq 1 100); do
  sleep 3
  snap=$(api GET /planning-sessions/$SID/agent-runs/$RID)
  state=$(echo "$snap" | jq -r .state)
  if [ "$(echo "$snap" | jq -r .actions.confirmSelection)" = true ] && [ $confirmed = 0 ]; then
    rev=$(echo "$snap" | jq -r '.selectionRevision // 1')
    api POST /planning-sessions/$SID/agent-runs/$RID/confirmation "{\"selectionRevision\":$rev}" >/dev/null
    confirmed=1; echo "  confirmed at $(date -u +%TZ)"
  fi
  case "$state" in completed|limited|failed|cancelled) break;; esac
done
echo "end $(date -u +%FT%TZ) state=$state outcome=$(echo "$snap" | jq -c .outcome)"; echo "$T0 $(date -u +%FT%TZ) run=$RID session=$SID state=$state date=$DATE start=$START hours=$OPEN-$CLOSE days=$NDAYS scope=${SCOPE:-group} account=${ACCOUNT:-leader}" >> $S/runs.log
echo "$snap" > $S/last-snap.json
if [ "${CANCEL:-0}" = 1 ]; then echo "  cancel session: $(api POST /planning-sessions/$SID/cancellation | jq -r .state)"; fi
