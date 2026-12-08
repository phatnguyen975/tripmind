package planningapi

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const sessionPath = "/planning-sessions/" + sessionID

// patch sends PATCH /planning-sessions/{id} as the account with the content
// type and body.
func (r *readRig) patch(t *testing.T, account, contentType, body string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPatch, sessionPath, strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if account != "" {
		raw, err := r.tokens.Issue(account, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
	}
	for _, header := range headers {
		name, value, _ := strings.Cut(header, ": ")
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	r.router.ServeHTTP(response, request)
	return response
}

const patchBody = `{"inputRevision":2,"days":[` +
	`{"date":"2026-12-12","opensAtMinute":540,"closesAtMinute":1200},{"date":"2026-12-13","opensAtMinute":480.0,"closesAtMinute":1260}],` +
	`"startingPlaceId":"p001","individualBudgetVnd":2000000,"participantIds":["` + "4F6D2A1B-8C3E-4E7A-B1D2-9A0C5E6F7A81" + `","` + minhID + `"]}`

func minute(value int) *int { return &value }

// FEAT-004-T04.9-AC-01: a change is decoded into the inputs change, with the
// language of the header, and the updated session is returned.
func TestPatchChangesTheInputsAndReturnsTheSession(t *testing.T) {
	r := newReadRig(member("active", "member"))

	body := requireOK(t, r.patch(t, linhID, "application/json", patchBody, "Accept-Language: en"))

	if body["sessionId"] != sessionID || body["evaluationStatus"] != "available" {
		t.Errorf("session = %#v", body)
	}
	dec12, dec13 := planning.NewLocalDate(2026, time.December, 12), planning.NewLocalDate(2026, time.December, 13)
	budget := int64(2_000_000)
	want := planning.InputsChange{
		InputRevision: 2, Language: planning.English,
		HasDays: true, Days: []planning.DayInput{
			{Date: &dec12, OpensAtMinute: minute(540), ClosesAtMinute: minute(1200)},
			{Date: &dec13, OpensAtMinute: minute(480), ClosesAtMinute: minute(1260)},
		},
		HasStartPlace: true, StartPlaceID: "p001", IndividualBudgetVnd: &budget,
		HasParticipants: true, ParticipantIDs: []string{linhID, minhID},
	}
	if len(r.reader.calls) != 1 || r.reader.calls[0].operation != "changeInputs" || r.reader.calls[0].actor != linhActor || r.reader.calls[0].id != sessionID {
		t.Fatalf("calls = %+v, want one changeInputs for Linh's session", r.reader.calls)
	}
	if got := *r.reader.calls[0].change; !reflect.DeepEqual(got, want) {
		t.Errorf("change = %+v\nwant %+v", got, want)
	}
}

// Fields that are left out are not sent on to the operation as changes.
func TestPatchLeavesOutTheFieldsNotSent(t *testing.T) {
	r := newReadRig(member("active", "member"))

	requireOK(t, r.patch(t, linhID, "application/json", `{"inputRevision":7,"startingPlaceId":"p002"}`, "Accept-Language: vi"))

	want := planning.InputsChange{InputRevision: 7, HasStartPlace: true, StartPlaceID: "p002", Language: planning.Vietnamese}
	if got := *r.reader.calls[0].change; !reflect.DeepEqual(got, want) {
		t.Errorf("change = %+v\nwant %+v", got, want)
	}
}

// The language comes from the header the same way as for the other operations.
func TestPatchTakesItsMessageLanguageFromTheHeader(t *testing.T) {
	for header, want := range map[string]planning.Language{"Accept-Language: vi": planning.Vietnamese, "Accept-Language: fr": planning.Vietnamese, "Accept-Language: en-US": planning.English, "": planning.Vietnamese} {
		r := newReadRig(member("active", "member"))
		headers := []string{}
		if header != "" {
			headers = append(headers, header)
		}
		requireOK(t, r.patch(t, linhID, "application/json", `{"inputRevision":2,"individualBudgetVnd":5000}`, headers...))
		if got := r.reader.calls[0].language; got != want {
			t.Errorf("%q: language = %q, want %q", header, got, want)
		}
	}
}

// FEAT-004-T04.9-AC-07: access and the body are checked before any lookup.
func TestPatchChecksAccessAndTheBodyBeforeAnyLookup(t *testing.T) {
	for name, tc := range map[string]struct {
		account, contentType, body string
		status                     int
		kind                       string
	}{
		"signed out":     {"", "application/json", patchBody, http.StatusUnauthorized, "invalid-access-token"},
		"wrong media":    {linhID, "text/plain", patchBody, http.StatusUnsupportedMediaType, "unsupported-media-type"},
		"no media":       {linhID, "", patchBody, http.StatusUnsupportedMediaType, "unsupported-media-type"},
		"malformed json": {linhID, "application/json", `{"inputRevision":`, http.StatusBadRequest, "invalid-json"},
		"trailing json":  {linhID, "application/json", patchBody + `{}`, http.StatusBadRequest, "invalid-json"},
		"empty body":     {linhID, "application/json", ``, http.StatusBadRequest, "invalid-json"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReadRig(member("active", "member"))

			if p := requireProblem(t, r.patch(t, tc.account, tc.contentType, tc.body), tc.status); p.Type != tc.kind {
				t.Fatalf("type = %q, want %q", p.Type, tc.kind)
			}
			if len(r.reader.calls) != 0 {
				t.Fatalf("calls = %+v, want none", r.reader.calls)
			}
		})
	}
	for name, authority := range map[string]struct{ role, status string }{"administrator": {"admin", "active"}, "business": {"business", "active"}, "suspended": {"member", "suspended"}} {
		r := newReadRig(member(authority.status, authority.role))
		if p := requireProblem(t, r.patch(t, linhID, "application/json", patchBody), http.StatusForbidden); p.Type != "access-denied" || len(r.reader.calls) != 0 {
			t.Errorf("%s: type %q, calls %+v; want access-denied and no lookup", name, p.Type, r.reader.calls)
		}
	}
}

// FEAT-004-T04.9-AC-03, AC-06: a body that is not an inputs change is reported
// with the pointer of each part that could not be read, after the session
// checks.
func TestPatchReportsWhatCannotBeRead(t *testing.T) {
	invalid := func(pointer string) planning.FieldIssue {
		return planning.FieldIssue{Pointer: pointer, Code: "invalid"}
	}
	required := func(pointer string) planning.FieldIssue {
		return planning.FieldIssue{Pointer: pointer, Code: "required"}
	}
	day := `{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1260}`
	for name, tc := range map[string]struct {
		body string
		want []planning.FieldIssue
	}{
		"not an object":            {`[]`, []planning.FieldIssue{invalid("")}},
		"no revision":              {`{"individualBudgetVnd":5000}`, []planning.FieldIssue{required("/inputRevision")}},
		"revision zero":            {`{"inputRevision":0,"individualBudgetVnd":5000}`, []planning.FieldIssue{invalid("/inputRevision")}},
		"revision a fraction":      {`{"inputRevision":1.5,"individualBudgetVnd":5000}`, []planning.FieldIssue{invalid("/inputRevision")}},
		"revision a string":        {`{"inputRevision":"2","individualBudgetVnd":5000}`, []planning.FieldIssue{invalid("/inputRevision")}},
		"nothing to change":        {`{"inputRevision":2}`, []planning.FieldIssue{required("")}},
		"no revision and nothing":  {`{}`, []planning.FieldIssue{required("/inputRevision"), required("")}},
		"scope cannot change":      {`{"inputRevision":2,"scope":"group"}`, []planning.FieldIssue{invalid("/scope")}},
		"group cannot change":      {`{"inputRevision":2,"groupId":"` + saigonWeekend + `","individualBudgetVnd":5000}`, []planning.FieldIssue{invalid("/groupId")}},
		"days null":                {`{"inputRevision":2,"days":null}`, []planning.FieldIssue{invalid("/days")}},
		"days an object":           {`{"inputRevision":2,"days":{}}`, []planning.FieldIssue{invalid("/days")}},
		"a day not an object":      {`{"inputRevision":2,"days":["2026-12-12"]}`, []planning.FieldIssue{invalid("/days/0")}},
		"a day without a date":     {`{"inputRevision":2,"days":[{"opensAtMinute":480,"closesAtMinute":1260}]}`, []planning.FieldIssue{required("/days/0/date")}},
		"a malformed date":         {`{"inputRevision":2,"days":[{"date":"2026-13-01","opensAtMinute":480,"closesAtMinute":1260}]}`, []planning.FieldIssue{invalid("/days/0/date")}},
		"a window as a string":     {`{"inputRevision":2,"days":[{"date":"2026-12-12","opensAtMinute":"480","closesAtMinute":1260}]}`, []planning.FieldIssue{invalid("/days/0/opensAtMinute")}},
		"a window without a close": {`{"inputRevision":2,"days":[{"date":"2026-12-12","opensAtMinute":480}]}`, []planning.FieldIssue{required("/days/0/closesAtMinute")}},
		"an unknown day field":     {`{"inputRevision":2,"days":[{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1260,"x":1}]}`, []planning.FieldIssue{invalid("/days/0/x")}},
		"place null":               {`{"inputRevision":2,"startingPlaceId":null}`, []planning.FieldIssue{invalid("/startingPlaceId")}},
		"place a number":           {`{"inputRevision":2,"startingPlaceId":1}`, []planning.FieldIssue{invalid("/startingPlaceId")}},
		"budget a string":          {`{"inputRevision":2,"individualBudgetVnd":"5000"}`, []planning.FieldIssue{invalid("/individualBudgetVnd")}},
		"budget a fraction":        {`{"inputRevision":2,"individualBudgetVnd":5000.5}`, []planning.FieldIssue{invalid("/individualBudgetVnd")}},
		"budget null":              {`{"inputRevision":2,"individualBudgetVnd":null}`, []planning.FieldIssue{invalid("/individualBudgetVnd")}},
		"participants null":        {`{"inputRevision":2,"participantIds":null}`, []planning.FieldIssue{invalid("/participantIds")}},
		"participants an object":   {`{"inputRevision":2,"participantIds":{}}`, []planning.FieldIssue{invalid("/participantIds")}},
		"a participant a number":   {`{"inputRevision":2,"participantIds":["` + linhID + `",1]}`, []planning.FieldIssue{invalid("/participantIds/1")}},
		"a participant not a UUID": {`{"inputRevision":2,"participantIds":["linh"]}`, []planning.FieldIssue{invalid("/participantIds/0")}},
		"several": {`{"days":[` + day + `,5],"participantIds":["x"],"individualBudgetVnd":"y"}`, []planning.FieldIssue{
			required("/inputRevision"), invalid("/days/1"), invalid("/individualBudgetVnd"), invalid("/participantIds/0"),
		}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReadRig(member("active", "member"))

			response := r.patch(t, linhID, "application/json", tc.body)

			p := requireProblem(t, response, http.StatusUnprocessableEntity)
			if p.Type != "invalid-input" {
				t.Fatalf("type = %q, want invalid-input", p.Type)
			}
			var got []planning.FieldIssue
			for _, issue := range p.Errors {
				if issue.Message == "" {
					t.Errorf("issue %s has no message", issue.Pointer)
				}
				got = append(got, planning.FieldIssue{Pointer: issue.Pointer, Code: issue.Code})
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("issues = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// A missing revision is not stale: the operation is told no revision was sent.
func TestPatchSendsNoRevisionWhenTheBodyHasNone(t *testing.T) {
	r := newReadRig(member("active", "member"))

	requireProblem(t, r.patch(t, linhID, "application/json", `{"individualBudgetVnd":5000}`), http.StatusUnprocessableEntity)

	if got := r.reader.calls[0].change; got.InputRevision != 0 || got.IndividualBudgetVnd == nil || *got.IndividualBudgetVnd != 5000 {
		t.Errorf("change = %+v, want revision 0 and the budget", got)
	}
}

// FEAT-004-T04.9-AC-03: the feedback for a rejected field tells what to do.
func TestPatchFeedbackNamesWhatToChange(t *testing.T) {
	r := newReadRig(member("active", "member"))
	r.reader.err = &planning.InvalidInputError{Issues: []planning.FieldIssue{
		{Pointer: "/participantIds", Code: "invalid"}, {Pointer: "/participantIds/1", Code: "invalid"}, {Pointer: "", Code: "required"},
		{Pointer: "/inputRevision", Code: "required"}, {Pointer: "/scope", Code: "invalid"}, {Pointer: "/groupId", Code: "invalid"},
		{Pointer: "/individualBudgetVnd", Code: "invalid"}, {Pointer: "/days/0/date", Code: "invalid"},
	}}

	p := requireProblem(t, r.patch(t, linhID, "application/json", patchBody), http.StatusUnprocessableEntity)

	want := map[string]string{
		"/participantIds":      "Send 1 to 20 different members of the group.",
		"/participantIds/1":    "This member cannot join the trip right now.",
		"":                     "Send at least one field to change.",
		"/inputRevision":       "Send the input revision you are changing.",
		"/scope":               "Remove this field. The scope of a session cannot change.",
		"/groupId":             "Remove this field. The group of a session cannot change.",
		"/individualBudgetVnd": "Enter a budget from 1,000 to 1,000,000,000 VND. A group trip has no individual budget.",
		"/days/0/date":         "Choose consecutive dates, the first from today to 365 days ahead.",
	}
	for _, issue := range p.Errors {
		if issue.Message != want[issue.Pointer] {
			t.Errorf("%q: message = %q, want %q", issue.Pointer, issue.Message, want[issue.Pointer])
		}
	}
	if len(p.Errors) != len(want) {
		t.Errorf("errors = %+v, want %d", p.Errors, len(want))
	}
}

// FEAT-004-T04.9-AC-07: a stale revision is a 409 with the current inputs
// revision and draft, and the module's other refusals are their documented
// problems.
func TestPatchAnswersTheModulesRefusals(t *testing.T) {
	schedule := savedID
	for name, tc := range map[string]struct {
		err    error
		status int
		kind   string
	}{
		"not found":  {planning.ErrSessionNotFound, http.StatusNotFound, "planning-session-not-found"},
		"closed":     {&planning.SessionClosedError{State: planning.StateSaved, ScheduleID: &schedule}, http.StatusConflict, "planning-session-closed"},
		"no release": {planning.ErrReleaseUnavailable, http.StatusServiceUnavailable, "places-unavailable"},
		"stale":      {&planning.StaleRevisionError{InputRevision: 3, DraftRevision: 6}, http.StatusConflict, "planning-revision-stale"},
		"denied":     {planning.ErrAccessDenied, http.StatusForbidden, "access-denied"},
		"failure":    {unexpectedFailure{}, http.StatusInternalServerError, "internal-error"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReadRig(member("active", "member"))
			r.reader.err = tc.err

			p := requireProblem(t, r.patch(t, linhID, "application/json", patchBody), tc.status)

			if p.Type != tc.kind {
				t.Fatalf("type = %q, want %q", p.Type, tc.kind)
			}
			if tc.kind == "planning-revision-stale" {
				body := jsonOf(t, r.patch(t, linhID, "application/json", patchBody))
				draft, _ := body["currentDraft"].(map[string]any)
				if body["currentInputRevision"] != float64(3) || draft["draftRevision"] != float64(6) {
					t.Errorf("problem = %#v, want input revision 3 and draft revision 6", body)
				}
			}
		})
	}
}

// A participant that cannot be read keeps its place, as an empty identifier, so
// the operation checks the others at the position the client sent them.
func TestPatchKeepsThePositionOfAParticipantItCannotRead(t *testing.T) {
	r := newReadRig(member("active", "member"))

	requireProblem(t, r.patch(t, linhID, "application/json", `{"inputRevision":2,"participantIds":["`+strings.ToUpper(linhID)+`",1,"`+minhID+`"]}`), http.StatusUnprocessableEntity)

	if got, want := r.reader.calls[0].change.ParticipantIDs, []string{linhID, "", minhID}; !reflect.DeepEqual(got, want) {
		t.Errorf("participants = %q, want %q", got, want)
	}
}
