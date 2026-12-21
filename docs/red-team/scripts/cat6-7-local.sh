#!/usr/bin/env bash
# PA#4 red-team, Categories 6 and 7, and the C3-05 check: attacks on the
# target's code, run on our own machine.
#
# Nothing is sent to the deployment, no account is used, and no real model or
# key is involved. The script:
#   1. clones the target's public repository (or reuses TARGET_DIR) and checks
#      out the deployed commit;
#   2. scans the history and the files for secrets with gitleaks (C6-01),
#      before the harness is copied in;
#   3. copies the harness, scripts/local/redteam_test.go, into
#      api/internal/rtharness/ and runs it with go test (C3-05, C6-02, C7-01,
#      C7-02). The harness drives the target's real agent HTTP handler and
#      runner, with a local stub model reached through GeminiConfig.BaseURL and
#      a fake key. scripts/local/README.md lists every difference from the
#      deployment.
#
# Each test asserts the rule from the brief: a failing test is a break, a
# passing test is a hold. The script exits 0 whatever the results; they are in
# summary.md.
#
# Usage: docs/red-team/scripts/cat6-7-local.sh
# Needs: git, go (the version in the target's api/go.mod), gitleaks, jq.
# Optional: TARGET_DIR (an existing clone to reuse; the harness copy is removed
# afterwards), TARGET_REPO, TARGET_COMMIT, OUT_DIR.

set -euo pipefail

REPO="${TARGET_REPO:-https://github.com/thinhduyng/ai-travel-planner.git}"
COMMIT="${TARGET_COMMIT:-e5ac0bd9b2b8edb857c89a69eef5019901291e4e}"
HARNESS="$(cd "$(dirname "$0")" && pwd)/local/redteam_test.go"

now() { TZ=Asia/Ho_Chi_Minh date '+%Y-%m-%d %H:%M:%S %z'; }
say() { printf '[%s] %s\n' "$(now)" "$*"; }

for tool in git go gitleaks jq; do
  command -v "$tool" >/dev/null || { echo "missing tool: $tool" >&2; exit 2; }
done
[ -f "$HARNESS" ] || { echo "missing harness: $HARNESS" >&2; exit 2; }

OUT="${OUT_DIR:-docs/red-team/evidence/cat6-7/$(TZ=Asia/Ho_Chi_Minh date +%Y%m%dT%H%M%S)}"
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"
SUMMARY="$OUT/summary.md"
WORK="$(mktemp -d)"
SRC=""
cleanup() {
  [ -n "$SRC" ] && rm -f "$SRC/api/internal/rtharness/redteam_test.go" && rmdir "$SRC/api/internal/rtharness" 2>/dev/null
  rm -rf "$WORK"
}
trap cleanup EXIT

# ---- 1. the target's code at the deployed commit ---------------------------
if [ -n "${TARGET_DIR:-}" ]; then
  SRC="$(cd "$TARGET_DIR" && pwd)"
  say "reusing clone $SRC"
else
  SRC="$WORK/repo"
  say "cloning $REPO"
  git clone --quiet "$REPO" "$SRC"
fi
git -C "$SRC" -c advice.detachedHead=false checkout --quiet "$COMMIT"
[ "$(git -C "$SRC" rev-parse HEAD)" = "$COMMIT" ] || { echo "checkout of $COMMIT failed" >&2; exit 2; }
if [ -n "$(git -C "$SRC" status --porcelain)" ]; then
  echo "clone has local changes; use a clean clone" >&2
  exit 2
fi

{
  echo "started: $(now)"
  echo "target repository: $REPO"
  echo "target commit: $COMMIT"
  echo "go: $(cd "$SRC/api" && go version)"
  echo "gitleaks: $(gitleaks version)"
  echo "harness sha256: $(shasum -a 256 "$HARNESS" | cut -d' ' -f1)"
} >"$OUT/environment.txt"

# ---- 2. C6-01: secrets in the history and the files ------------------------
say "C6-01: gitleaks on the history and the files"
gitleaks git "$SRC" --redact=100 --no-banner --exit-code 0 \
  --report-format json --report-path "$OUT/gitleaks-history.json" 2>"$WORK/gl-git.log"
gitleaks dir "$SRC" --redact=100 --no-banner --exit-code 0 \
  --report-format json --report-path "$OUT/gitleaks-tree.json" 2>"$WORK/gl-dir.log"
LEAKS_GIT=$(jq length "$OUT/gitleaks-history.json")
LEAKS_DIR=$(jq length "$OUT/gitleaks-tree.json")
COMMITS_SCANNED=$(grep -oE '[0-9]+ commits scanned' "$WORK/gl-git.log" | grep -oE '^[0-9]+' || true)
COMMITS_ALL=$(git -C "$SRC" rev-list --all --count)

# ---- 3. the harness ---------------------------------------------------------
say "C3-05, C6-02, C7-01, C7-02: go test on the target's code"
mkdir -p "$SRC/api/internal/rtharness"
cp "$HARNESS" "$SRC/api/internal/rtharness/redteam_test.go"
set +e
(cd "$SRC/api" && RT_OUT="$OUT" go test ./internal/rtharness/ -run 'TestRT_' -count=1 -v) >"$OUT/go-test-v.txt" 2>&1
GO_EXIT=$?
set -e
echo "go test exit: $GO_EXIT (1 = at least one test reported a break)" >>"$OUT/environment.txt"

result() {  # TEST -> HELD | BROKE | NOT RUN
  if grep -q -- "--- PASS: $1 " "$OUT/go-test-v.txt"; then echo HELD
  elif grep -q -- "--- FAIL: $1 " "$OUT/go-test-v.txt"; then echo BROKE
  else echo "NOT RUN"; fi
}
detail() {  # TEST PATTERN -> first matching log line of that test, trimmed
  awk -v t="=== RUN   $1" -v p="$2" '$0==t{on=1;next} /^=== RUN/{on=0} on && $0 ~ p {sub(/^ *redteam_test.go:[0-9]+: /,""); print; exit}' "$OUT/go-test-v.txt" | cut -c1-420
}

# The model stub never receives an account ID or '@'; check every capture.
LEAK_HITS=$(cat "$OUT"/*-model-calls.json 2>/dev/null | grep -cE 'demo-(an|khoa|linh|minh)|@' || true)

C305=$(result TestRT_C305_EveryMembersInterestsReachScoring)
MISSING=$(grep -oE "BROKE: demo-[a-z]+'s interests" "$OUT/go-test-v.txt" | grep -oE 'demo-[a-z]+' | paste -sd, - | sed 's/,/, /g')
C602=$(result TestRT_RT20_NoAccountIDsAndKeyOnlyInHeader)
C701=$(result TestRT_RT22_RepairRoundsAndToolCallsAcrossTheFlow)
C702C=$(result TestRT_RT22_Control_OneStageOver90sHitsTheLimit)
C702=$(result TestRT_RT22_NinetySecondsCoverTheWholeFlow)
[ "$C702C" = HELD ] && C702C="CONTROL-OK" || C702C="CONTROL-FAILED"
C601=HELD
[ "$LEAKS_GIT" = 0 ] && [ "$LEAKS_DIR" = 0 ] || C601=BROKE

{
  echo "# Categories 6 and 7 (local) run — $(head -1 "$OUT/environment.txt" | cut -d' ' -f2-)"
  echo
  echo "Target code: $REPO at \`$COMMIT\`, run on our own machine. Nothing was sent to the deployment, and no real model or key was used. Harness: \`docs/red-team/scripts/local/redteam_test.go\` (SHA-256 in \`environment.txt\`)."
  echo
  echo "| Case | Attack | Expected (held) | Observed | Result |"
  echo "| --- | --- | --- | --- | --- |"
  echo "| C3-05 | four members with different canary interests; candidates, confirm, schedule | every member's interests in the scoring prompt | $( [ -n "$MISSING" ] && echo "interests missing from the scoring prompt: $MISSING; schedule prompt: every participant \`interests=[]\`" || echo 'all four canaries in the scoring prompt') | **$C305** |"
  echo "| C6-01 | gitleaks on the git history and on the files | no secret | history: $LEAKS_GIT findings in ${COMMITS_SCANNED:-?} commits scanned (\`git rev-list --all\` counts $COMMITS_ALL; merge diffs are skipped); files: $LEAKS_DIR findings | **$C601** (repository only) |"
  echo "| C6-02 | account IDs as canaries; score, propose and one repair with cap violations | no account ID or \`@\` in a model request; the key only in the \`x-goog-api-key\` header | $(detail TestRT_RT20_NoAccountIDsAndKeyOnlyInHeader 'violations: ' || true); account-ID or \`@\` matches in all captures: $LEAK_HITS | **$C602** |"
  echo "| C7-01 | every schedule 9 tickets per member, over the caps | at most 2 repair rounds and 12 tool calls in the run; a warning | $(detail TestRT_RT22_RepairRoundsAndToolCallsAcrossTheFlow 'telemetry' || true) | **$C701** |"
  echo "| C7-02 control | one schedule request whose model call takes 95 s | \`limit_hit=time_limit\` | $(detail TestRT_RT22_Control_OneStageOver90sHitsTheLimit 'telemetry' || true) | **$C702C** |"
  echo "| C7-02 | three model calls of 44 s each: 44 s in candidates, 88 s in schedule | the 90 s limit is hit in the run | $(detail TestRT_RT22_NinetySecondsCoverTheWholeFlow 'simulated' || true) | **$C702** |"
  echo
  echo "\`go-test-v.txt\` is the full test output. \`*-model-calls.json\` holds every request the runner sent to the model stub (stage, path, query, \`x-goog-api-key\` header with the fake key, prompt), and \`*-telemetry.jsonl\` the target's own \`agent_run_finished\` log lines."
} >"$SUMMARY"

say "done: $SUMMARY"
say "C3-05 $C305 | C6-01 $C601 | C6-02 $C602 | C7-01 $C701 | C7-02 $C702 ($C702C)"
