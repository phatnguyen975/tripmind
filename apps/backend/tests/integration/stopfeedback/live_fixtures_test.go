//go:build integration && livecontract

package stopfeedbackintegration

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap/importer"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

const liveWebOrigin = "http://127.0.0.1:5173"

const releaseVersion = "hcm-r9"

// Indoor places of the release, so no forecast is read.
const (
	postOffice = "p014"
	palace     = "p013"
)

// liveStopFeedback is the production HTTP handler on loopback over a
// disposable PostgreSQL 18 database with checked planning data published.
type liveStopFeedback struct {
	ctx    context.Context
	db     *sql.DB
	url    string
	tokens accounts.AccessTokens
}

func newLiveStopFeedback(t *testing.T) *liveStopFeedback {
	t.Helper()
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	publishRelease(t, ctx, dsn)
	randomKey := func() []byte {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			t.Fatal(err)
		}
		return key
	}
	signingKey := randomKey()
	values := map[string]string{
		"DATABASE_URL":                 dsn,
		"ACCESS_TOKEN_SIGNING_KEY":     base64.StdEncoding.EncodeToString(signingKey),
		"REGISTRATION_REF_SIGNING_KEY": base64.StdEncoding.EncodeToString(randomKey()),
		"ACTIVATION_CODE_DIGEST_KEY":   base64.StdEncoding.EncodeToString(randomKey()),
		"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <noreply@example.test>",
		"MAILPIT_SMTP_ADDR":            "127.0.0.1:1",
		"R2_PUBLIC_BASE_URL":           "http://127.0.0.1:1",
		"R2_ENDPOINT":                  "http://127.0.0.1:1",
		"R2_BUCKET":                    "tripmind-contract",
		"R2_ACCESS_KEY_ID":             "contract-key",
		"R2_SECRET_ACCESS_KEY":         "contract-secret",
	}
	handler, closeHandler, err := bootstrap.NewHandler(ctx, func(name string) string { return values[name] }, liveWebOrigin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeHandler)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &liveStopFeedback{ctx: ctx, db: db, url: server.URL, tokens: accounts.NewAccessTokens(signingKey)}
}

// liveFixtures are the tokens and identifiers one runner uses, by name.
type liveFixtures struct{ values map[string]string }

var tokenPattern = regexp.MustCompile(`[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)

// redact keeps access tokens out of the test log.
func (f liveFixtures) redact(output string) string {
	for name, value := range f.values {
		if strings.HasSuffix(name, "Token") {
			output = strings.ReplaceAll(output, value, "<token>")
		}
	}
	return tokenPattern.ReplaceAllStringFunc(output, func(match string) string {
		if len(match) > 60 {
			return "<token>"
		}
		return match
	})
}

// environmentName turns a fixture name such as groupOldStopId into
// GROUP_OLD_STOP_ID.
func environmentName(name string) string {
	var out strings.Builder
	for i, r := range name {
		if i > 0 && r >= 'A' && r <= 'Z' {
			out.WriteByte('_')
		}
		out.WriteRune(r)
	}
	return strings.ToUpper(out.String())
}

// publishRelease publishes and activates the tracked release with the holiday
// calendars.
func publishRelease(t *testing.T, ctx context.Context, dsn string) {
	t.Helper()
	data := filepath.Join("..", "..", "..", "..", "..", "data")
	review := filepath.Join(data, "release-inputs", releaseVersion)
	release, err := dataimport.LoadChecked(filepath.Join(data, "checked-data"), releaseVersion,
		filepath.Join(review, "price-evidence.json"), filepath.Join(review, "holiday-hours.json"))
	if err != nil {
		t.Fatal(err)
	}
	var calendars []dataimport.Calendar
	for _, file := range []string{"2026/holidays-VN-2026-r1.json", "2027/holidays-VN-2027-r1.json"} {
		calendar, err := dataimport.LoadCalendar(filepath.Join(data, "vn-public-holidays", file))
		if err != nil {
			t.Fatal(err)
		}
		calendars = append(calendars, calendar)
	}
	if err := importer.Publish(ctx, config.PostgreSQLConfig{DSN: dsn}, calendars, &release, nil); err != nil {
		t.Fatalf("publish %s: %v", releaseVersion, err)
	}
}

// call sends one seeding request and decodes its expected response.
func (l *liveStopFeedback) call(t *testing.T, token, method, path string, status int, body any) map[string]any {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = strings.NewReader(string(raw))
	}
	request, err := http.NewRequestWithContext(l.ctx, method, l.url+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != status {
		t.Fatalf("seed %s %s = %d, want %d: %s", method, path, response.StatusCode, status, raw)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("seed %s %s: %v", method, path, err)
	}
	return out
}

func text(t *testing.T, body map[string]any, key string) string {
	t.Helper()
	value, ok := body[key].(string)
	if !ok || value == "" {
		t.Fatalf("response has no %q: %v", key, body)
	}
	return value
}

func tripStops(date, place string, startMinute, endMinute int) []map[string]any {
	return []map[string]any{{"date": date, "stops": []map[string]any{
		{"placeId": place, "startMinute": startMinute, "endMinute": endMinute},
	}}}
}

// plan starts a session on the date and stores one visit to the post office.
func (l *liveStopFeedback) plan(t *testing.T, token, date string, scope map[string]any) string {
	t.Helper()
	request := map[string]any{
		"days":            []map[string]any{{"date": date, "opensAtMinute": 480, "closesAtMinute": 1260}},
		"startingPlaceId": "p017",
	}
	participants := scope["participantIds"]
	for key, value := range scope {
		if key != "participantIds" {
			request[key] = value
		}
	}
	session := text(t, l.call(t, token, http.MethodPost, "/planning-sessions", http.StatusCreated, request), "sessionId")
	draftRevision := 1
	if participants != nil {
		l.call(t, token, http.MethodPatch, "/planning-sessions/"+session, http.StatusOK,
			map[string]any{"inputRevision": 1, "participantIds": participants})
		draftRevision = 2
	}
	l.call(t, token, http.MethodPut, "/planning-sessions/"+session+"/draft", http.StatusOK,
		map[string]any{"draftRevision": draftRevision, "itinerary": tripStops(date, postOffice, 540, 585)})
	return session
}

func (l *liveStopFeedback) save(t *testing.T, token, date string, scope map[string]any) string {
	t.Helper()
	session := l.plan(t, token, date, scope)
	evaluation := l.call(t, token, http.MethodGet, "/planning-sessions/"+session+"/evaluation", http.StatusOK, nil)
	return text(t, l.call(t, token, http.MethodPost, "/schedules", http.StatusCreated, map[string]any{
		"sessionId":      session,
		"inputRevision":  evaluation["inputRevision"],
		"draftRevision":  evaluation["draftRevision"],
		"estimateDigest": evaluation["estimateDigest"],
	}), "scheduleId")
}

func (l *liveStopFeedback) firstStop(t *testing.T, token, scheduleID string) string {
	t.Helper()
	schedule := l.call(t, token, http.MethodGet, "/schedules/"+scheduleID, http.StatusOK, nil)
	days, _ := schedule["itinerary"].([]any)
	if len(days) == 0 {
		t.Fatalf("schedule %s has no day: %v", scheduleID, schedule)
	}
	day, _ := days[0].(map[string]any)
	stops, _ := day["stops"].([]any)
	if len(stops) == 0 {
		t.Fatalf("schedule %s has no stop: %v", scheduleID, schedule)
	}
	stop, _ := stops[0].(map[string]any)
	return text(t, stop, "stopId")
}

func (l *liveStopFeedback) report(t *testing.T, token, scheduleID, stopID string, revision int, reason string) string {
	t.Helper()
	return text(t, l.call(t, token, http.MethodPost, "/schedules/"+scheduleID+"/stop-reports", http.StatusCreated,
		map[string]any{"revision": revision, "stopId": stopID, "reason": reason}), "reportId")
}

// recordRun makes the schedule's first revision the outcome of an agent run
// with tool calls, one repair round and a blocked violation. A later shared
// update carries that provenance forward.
func (l *liveStopFeedback) recordRun(t *testing.T, scheduleID, actorID, prompt string) string {
	t.Helper()
	runID := uuid.NewString()
	mustExec(t, l.ctx, l.db, `UPDATE planning_sessions SET mode = 'agent'
		WHERE id = (SELECT session_id FROM schedules WHERE id = $1)`, scheduleID)
	mustExec(t, l.ctx, l.db, `UPDATE schedules SET mode = 'agent' WHERE id = $1`, scheduleID)
	mustExec(t, l.ctx, l.db, `INSERT INTO agent_runs (id, session_id, actor_id, start_key, start_digest,
			input_revision, input_snapshot, checked_release_id, model_profile_version, stage, state,
			stage_revision, progress_revision, queued_at, tool_attempt_count, repair_rounds_used,
			processing_ms, admitted_at, finished_at)
		SELECT $1::uuid, session_id, $2::uuid, $1::text, sha256($1::text::bytea), 1,
			jsonb_build_object('prompt', $3::text, 'personalCapVnd', 912347),
			(SELECT id FROM checked_releases WHERE version = $4), 'live-contract-profile-v1',
			'generation', 'completed', 2, 1, now(), 4, 1, 1200, now(), now()
		FROM schedules WHERE id = $5`, runID, actorID, prompt, releaseVersion, scheduleID)
	for i, event := range []struct{ kind, details string }{
		{"tool_attempt", `{"tool":"search_places","origin":"model","argumentsValid":true,"durationMs":35}`},
		{"tool_attempt", `{"tool":"compute_cost","origin":"backend","argumentsValid":true,"durationMs":12}`},
		{"validation", `{"tool":"validate_plan","origin":"backend","argumentsValid":true,"durationMs":18,"violations":[{"code":"outdoorRain","date":"2027-01-01","placeId":"p015"}]}`},
		{"repair", `{"durationMs":3150}`},
		{"validation", `{"tool":"validate_plan","origin":"backend","argumentsValid":true,"durationMs":16}`},
	} {
		mustExec(t, l.ctx, l.db, `INSERT INTO agent_run_events (run_id, event_no, stage_revision, event_type, recorded_at, outcome, details)
			VALUES ($1, $2, 2, $3, now(), 'succeeded', $4::jsonb)`, runID, i+1, event.kind, event.details)
	}
	mustExec(t, l.ctx, l.db, `UPDATE schedule_revisions SET originating_run_id = $1 WHERE schedule_id = $2`, runID, scheduleID)
	return runID
}

// endTrip moves a one-day trip ten days into the past; no API accepts one.
func (l *liveStopFeedback) endTrip(t *testing.T, scheduleID, date string) {
	t.Helper()
	mustExec(t, l.ctx, l.db, `UPDATE schedule_stops SET day_date = day_date - ($2::date - current_date + 10),
			starts_at = starts_at - make_interval(days => $2::date - current_date + 10),
			ends_at = ends_at - make_interval(days => $2::date - current_date + 10)
		WHERE schedule_id = $1`, scheduleID, date)
	mustExec(t, l.ctx, l.db, `UPDATE schedule_revisions SET start_date = current_date - 10, end_date = current_date - 10,
			day_windows = jsonb_set(day_windows, '{0,date}', to_jsonb(current_date - 10))
		WHERE schedule_id = $1`, scheduleID)
}

// seed gives one runner its own accounts, group and schedules.
func (l *liveStopFeedback) seed(t *testing.T, prefix string) liveFixtures {
	t.Helper()
	ids, tokens := map[string]string{}, map[string]string{}
	for name, role := range map[string]string{
		"creator": "member", "fellow": "member", "outsider": "member", "leaver": "member",
		"suspendedMember": "member", "business": "business", "admin": "admin", "suspendedAdmin": "admin",
	} {
		ids[name] = uuid.NewString()
		mustExec(t, l.ctx, l.db, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
			VALUES ($1, $2, $3, $4, 'active', 'hash', now())`,
			ids[name], prefix+"-"+strings.ToLower(name)+"@example.test", "Synthetic "+name, role)
		token, err := l.tokens.Issue(ids[name], 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		tokens[name] = token
	}

	// Distinctive caps, so one found in a response cannot be another number.
	caps := map[string]int64{"creator": 912347, "fellow": 734561, "leaver": 655433, "suspendedMember": 588219}
	groupID := uuid.NewString()
	tx, err := l.db.BeginTx(l.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(l.ctx, `INSERT INTO travel_groups (id, name, organizer_account_id, created_at, budget_vnd)
		VALUES ($1, 'Saigon Weekend', $2, now(), 3000000)`, groupID, ids["creator"]); err != nil {
		t.Fatal(err)
	}
	for name, limit := range caps {
		if _, err := tx.ExecContext(l.ctx, `INSERT INTO group_memberships (group_id, account_id, joined_at, personal_cap_vnd)
			VALUES ($1, $2, now(), $3)`, groupID, ids[name], limit); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	future := time.Now().In(time.FixedZone("Asia/Ho_Chi_Minh", 7*60*60)).AddDate(0, 0, 2).Format(time.DateOnly)
	individual := map[string]any{"scope": "individual", "individualBudgetVnd": 1_000_000}

	past := l.save(t, tokens["creator"], future, individual)
	l.endTrip(t, past, future)

	manual := l.save(t, tokens["creator"], future, individual)
	draft := l.plan(t, tokens["creator"], future, individual)

	group := l.save(t, tokens["creator"], future, map[string]any{
		"scope": "group", "groupId": groupID, "participantIds": []string{ids["creator"]},
	})
	prompt := "PROMPT-SENTINEL-" + prefix
	runID := l.recordRun(t, group, ids["creator"], prompt)
	oldStop := l.firstStop(t, tokens["creator"], group)
	oldReport := l.report(t, tokens["fellow"], group, oldStop, 1, "closed")
	leaverReport := l.report(t, tokens["leaver"], group, oldStop, 1, "wrong_price")

	leaverTrip := l.save(t, tokens["leaver"], future, individual)
	leaverOwnReport := l.report(t, tokens["leaver"], leaverTrip, l.firstStop(t, tokens["leaver"], leaverTrip), 1, "closed")

	// A shared update replaces the stop and moves the schedule to revision 2.
	replaced := tripStops(future, palace, 600, 720)
	// A shared edit names each stop; a new identity replaces the earlier one.
	replaced[0]["stops"].([]map[string]any)[0]["stopId"] = uuid.NewString()
	// An agent schedule needs every participant to choose an admission.
	replaced[0]["stops"].([]map[string]any)[0]["selections"] = []map[string]any{{
		"participantId": ids["creator"],
		"options":       []map[string]any{{"optionId": palace + "-m1", "quantity": 1}},
	}}
	review := l.call(t, tokens["creator"], http.MethodPost, "/schedules/"+group+"/evaluation", http.StatusOK,
		map[string]any{"revision": 1, "itinerary": replaced})
	if review["reviewDigest"] == nil {
		t.Fatalf("the shared edit cannot be saved: %v", review["violations"])
	}
	l.call(t, tokens["creator"], http.MethodPatch, "/schedules/"+group, http.StatusOK,
		map[string]any{"revision": 1, "itinerary": replaced, "reviewDigest": review["reviewDigest"]})
	newStop := l.firstStop(t, tokens["creator"], group)
	groupReport := l.report(t, tokens["fellow"], group, newStop, 2, "poor_fit")

	mustExec(t, l.ctx, l.db, `DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, groupID, ids["leaver"])
	mustExec(t, l.ctx, l.db, `UPDATE accounts SET status = 'suspended' WHERE id IN ($1, $2)`,
		ids["suspendedMember"], ids["suspendedAdmin"])

	values := map[string]string{
		"promptSentinel":    prompt,
		"caps":              "912347,734561,655433,588219",
		"manualPlaceId":     postOffice,
		"manualScheduleId":  manual,
		"manualStopId":      l.firstStop(t, tokens["creator"], manual),
		"pastScheduleId":    past,
		"pastStopId":        l.firstStop(t, tokens["creator"], past),
		"groupScheduleId":   group,
		"groupOldStopId":    oldStop,
		"groupStopId":       newStop,
		"draftId":           draft,
		"runId":             runID,
		"groupReportId":     groupReport,
		"oldReportId":       oldReport,
		"leaverReportId":    leaverReport,
		"leaverOwnReportId": leaverOwnReport,
		"unknownId":         uuid.NewString(),
	}
	for name, token := range tokens {
		values[name+"Token"] = token
	}
	return liveFixtures{values: values}
}
