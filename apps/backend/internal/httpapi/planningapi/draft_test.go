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

const draftPath = "/planning-sessions/" + sessionID + "/draft"

// put sends PUT .../draft as the account with the content type and body.
func (r *readRig) put(t *testing.T, account, contentType, body string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPut, draftPath, strings.NewReader(body))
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

const draftBody = `{"draftRevision":4,"itinerary":[{"date":"2026-12-12","stops":[` +
	`{"stopId":"6B8D0F2A-4C6E-4A8B-9D1F-3E5A7C9B1D24","placeId":"p001","startMinute":488,"endMinute":570,` +
	`"selections":[{"participantId":"` + linhID + `","optionIds":["p001-d1","p001-d2"]}]},` +
	`{"placeId":"p002","startMinute":578,"endMinute":660}]}]}`

// FEAT-004-T04.8-AC-01: a draft is decoded into the edit request, with the
// language of the header, and the stored session is returned.
func TestPutDraftStoresTheDecodedEditAndReturnsTheSession(t *testing.T) {
	r := newReadRig(member("active", "member"))

	body := requireOK(t, r.put(t, linhID, "application/json", draftBody, "Accept-Language: en"))

	if body["sessionId"] != sessionID || body["evaluationStatus"] != "available" {
		t.Errorf("session = %#v", body)
	}
	want := planning.DraftEditRequest{
		DraftRevision: 4, Language: planning.English,
		Itinerary: []planning.DraftEditDate{{Date: planning.NewLocalDate(2026, time.December, 12), Stops: []planning.DraftEditStop{
			{
				StopID: "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24", PlaceID: "p001", StartMinute: 488, EndMinute: 570,
				Selections: []planning.DraftEditSelection{{ParticipantID: linhID, OptionIDs: []string{"p001-d1", "p001-d2"}}},
			},
			{PlaceID: "p002", StartMinute: 578, EndMinute: 660},
		}}},
	}
	if len(r.reader.calls) != 1 || r.reader.calls[0].operation != "replaceDraft" || r.reader.calls[0].actor != linhActor || r.reader.calls[0].id != sessionID {
		t.Fatalf("calls = %+v, want one replaceDraft for Linh's session", r.reader.calls)
	}
	if got := *r.reader.calls[0].edit; !reflect.DeepEqual(got, want) {
		t.Errorf("edit = %+v\nwant %+v", got, want)
	}
}

// The body decodes the same with a Vietnamese preference and with no header.
func TestPutDraftTakesItsMessageLanguageFromTheHeader(t *testing.T) {
	for header, want := range map[string]planning.Language{"Accept-Language: vi": planning.Vietnamese, "Accept-Language: fr": planning.Vietnamese, "Accept-Language: en-US": planning.English} {
		r := newReadRig(member("active", "member"))
		requireOK(t, r.put(t, linhID, "application/json", draftBody, header))
		if got := r.reader.calls[0].language; got != want {
			t.Errorf("%s: language = %q, want %q", header, got, want)
		}
	}
	r := newReadRig(member("active", "member"))
	requireOK(t, r.put(t, linhID, "application/json", draftBody))
	if got := r.reader.calls[0].language; got != planning.Vietnamese {
		t.Errorf("no header: language = %q, want vi", got)
	}
}

// FEAT-004-T04.8-AC-06: the body is checked after access and before the
// session is looked up.
func TestPutDraftChecksAccessAndTheBodyBeforeAnyLookup(t *testing.T) {
	for name, tc := range map[string]struct {
		account, contentType, body string
		status                     int
		kind                       string
	}{
		"signed out":     {"", "application/json", draftBody, http.StatusUnauthorized, "invalid-access-token"},
		"wrong media":    {linhID, "text/plain", draftBody, http.StatusUnsupportedMediaType, "unsupported-media-type"},
		"no media":       {linhID, "", draftBody, http.StatusUnsupportedMediaType, "unsupported-media-type"},
		"malformed json": {linhID, "application/json", `{"draftRevision":`, http.StatusBadRequest, "invalid-json"},
		"trailing json":  {linhID, "application/json", draftBody + `{}`, http.StatusBadRequest, "invalid-json"},
		"empty body":     {linhID, "application/json", ``, http.StatusBadRequest, "invalid-json"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReadRig(member("active", "member"))

			response := r.put(t, tc.account, tc.contentType, tc.body)

			if p := requireProblem(t, response, tc.status); p.Type != tc.kind {
				t.Fatalf("type = %q, want %q", p.Type, tc.kind)
			}
			if len(r.reader.calls) != 0 {
				t.Fatalf("calls = %+v, want none", r.reader.calls)
			}
		})
	}
	for name, authority := range map[string]struct{ role, status string }{"administrator": {"admin", "active"}, "business": {"business", "active"}, "suspended": {"member", "suspended"}} {
		r := newReadRig(member(authority.status, authority.role))
		if p := requireProblem(t, r.put(t, linhID, "application/json", draftBody), http.StatusForbidden); p.Type != "access-denied" || len(r.reader.calls) != 0 {
			t.Errorf("%s: type %q, calls %+v; want access-denied and no lookup", name, p.Type, r.reader.calls)
		}
	}
}

// FEAT-004-T04.8-AC-05: a body that is not a draft is reported with the pointer
// of each part that could not be read, after the session checks.
func TestPutDraftReportsWhatCannotBeRead(t *testing.T) {
	stop := func(fields string) string {
		return `{"draftRevision":4,"itinerary":[{"date":"2026-12-12","stops":[{` + fields + `}]}]}`
	}
	good := `"placeId":"p001","startMinute":480,"endMinute":540`
	cases := []struct {
		name, body string
		want       []planning.FieldIssue
	}{
		{"not an object", `[]`, []planning.FieldIssue{{Pointer: "", Code: "invalid"}}},
		{"no revision", `{"itinerary":[]}`, []planning.FieldIssue{{Pointer: "/draftRevision", Code: "required"}}},
		{"revision zero", `{"draftRevision":0,"itinerary":[]}`, []planning.FieldIssue{{Pointer: "/draftRevision", Code: "invalid"}}},
		{"revision a fraction", `{"draftRevision":1.5,"itinerary":[]}`, []planning.FieldIssue{{Pointer: "/draftRevision", Code: "invalid"}}},
		{"revision a string", `{"draftRevision":"4","itinerary":[]}`, []planning.FieldIssue{{Pointer: "/draftRevision", Code: "invalid"}}},
		{"no itinerary", `{"draftRevision":4}`, []planning.FieldIssue{{Pointer: "/itinerary", Code: "required"}}},
		{"itinerary null", `{"draftRevision":4,"itinerary":null}`, []planning.FieldIssue{{Pointer: "/itinerary", Code: "invalid"}}},
		{"itinerary an object", `{"draftRevision":4,"itinerary":{}}`, []planning.FieldIssue{{Pointer: "/itinerary", Code: "invalid"}}},
		{"unknown field", `{"draftRevision":4,"itinerary":[],"scope":"group"}`, []planning.FieldIssue{{Pointer: "/scope", Code: "invalid"}}},
		{"date entry not an object", `{"draftRevision":4,"itinerary":["2026-12-12"]}`, []planning.FieldIssue{{Pointer: "/itinerary/0", Code: "invalid"}}},
		{"no date", `{"draftRevision":4,"itinerary":[{"stops":[]}]}`, []planning.FieldIssue{{Pointer: "/itinerary/0/date", Code: "required"}}},
		{"malformed date", `{"draftRevision":4,"itinerary":[{"date":"2026-13-01","stops":[]}]}`, []planning.FieldIssue{{Pointer: "/itinerary/0/date", Code: "invalid"}}},
		{"no stops", `{"draftRevision":4,"itinerary":[{"date":"2026-12-12"}]}`, []planning.FieldIssue{{Pointer: "/itinerary/0/stops", Code: "required"}}},
		{"stops not a list", `{"draftRevision":4,"itinerary":[{"date":"2026-12-12","stops":{}}]}`, []planning.FieldIssue{{Pointer: "/itinerary/0/stops", Code: "invalid"}}},
		{"unknown date field", `{"draftRevision":4,"itinerary":[{"date":"2026-12-12","stops":[],"note":"x"}]}`, []planning.FieldIssue{{Pointer: "/itinerary/0/note", Code: "invalid"}}},
		{"stop not an object", `{"draftRevision":4,"itinerary":[{"date":"2026-12-12","stops":[1]}]}`, []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0", Code: "invalid"}}},
		{"unknown stop field", stop(good + `,"name":"x"`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/name", Code: "invalid"}}},
		{"stop identity not a UUID", stop(good + `,"stopId":"s1"`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/stopId", Code: "invalid"}}},
		{"stop identity null", stop(good + `,"stopId":null`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/stopId", Code: "invalid"}}},
		{"no place", stop(`"startMinute":480,"endMinute":540`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/placeId", Code: "required"}}},
		{"malformed place", stop(`"placeId":"P1!","startMinute":480,"endMinute":540`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/placeId", Code: "invalid"}}},
		{"no start", stop(`"placeId":"p001","endMinute":540`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/startMinute", Code: "required"}}},
		{"start below range", stop(`"placeId":"p001","startMinute":-1,"endMinute":540`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/startMinute", Code: "invalid"}}},
		{"start above range", stop(`"placeId":"p001","startMinute":2880,"endMinute":2880`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/startMinute", Code: "invalid"}}},
		{"end a string", stop(`"placeId":"p001","startMinute":480,"endMinute":"540"`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/endMinute", Code: "invalid"}}},
		{"end zero", stop(`"placeId":"p001","startMinute":0,"endMinute":0`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/endMinute", Code: "invalid"}}},
		{"end above range", stop(`"placeId":"p001","startMinute":480,"endMinute":2881`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/endMinute", Code: "invalid"}}},
		{"selections not a list", stop(good + `,"selections":{}`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections", Code: "invalid"}}},
		{"selection not an object", stop(good + `,"selections":[1]`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections/0", Code: "invalid"}}},
		{"no participant", stop(good + `,"selections":[{"optionIds":["a"]}]`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections/0/participantId", Code: "required"}}},
		{"participant not a UUID", stop(good + `,"selections":[{"participantId":"linh","optionIds":["a"]}]`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections/0/participantId", Code: "invalid"}}},
		{"no options", stop(good + `,"selections":[{"participantId":"` + linhID + `"}]`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections/0/optionIds", Code: "required"}}},
		{"empty options", stop(good + `,"selections":[{"participantId":"` + linhID + `","optionIds":[]}]`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections/0/optionIds", Code: "invalid"}}},
		{"empty option", stop(good + `,"selections":[{"participantId":"` + linhID + `","optionIds":[""]}]`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections/0/optionIds/0", Code: "invalid"}}},
		{"long option", stop(good + `,"selections":[{"participantId":"` + linhID + `","optionIds":["` + strings.Repeat("a", 65) + `"]}]`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections/0/optionIds/0", Code: "invalid"}}},
		{"unknown selection field", stop(good + `,"selections":[{"participantId":"` + linhID + `","optionIds":["a"],"x":1}]`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections/0/x", Code: "invalid"}}},
		{"21 selections", stop(good + `,"selections":[` + strings.TrimSuffix(strings.Repeat(`{"participantId":"`+linhID+`","optionIds":["a"]},`, 21), ",") + `]`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections", Code: "invalid"}}},
		{"21 options", stop(good + `,"selections":[{"participantId":"` + linhID + `","optionIds":[` + strings.TrimSuffix(strings.Repeat(`"a",`, 21), ",") + `]}]`), []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections/0/optionIds", Code: "invalid"}}},
		{"several", `{"itinerary":[{"date":"x","stops":[{"startMinute":1,"endMinute":-5}]}]}`, []planning.FieldIssue{
			{Pointer: "/draftRevision", Code: "required"}, {Pointer: "/itinerary/0/date", Code: "invalid"},
			{Pointer: "/itinerary/0/stops/0/placeId", Code: "required"}, {Pointer: "/itinerary/0/stops/0/endMinute", Code: "invalid"},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newReadRig(member("active", "member"))

			response := r.put(t, linhID, "application/json", c.body)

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
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("issues = %+v, want %+v", got, c.want)
			}
		})
	}
}

// FEAT-004-T04.8-AC-02: a stale revision is a 409 with the current inputs
// revision and the current draft, in the shape of the draft schema.
func TestPutDraftAnswersAStaleRevisionWithTheCurrentDraft(t *testing.T) {
	r := newReadRig(member("active", "member"))
	price, relation := planning.Vnd(5000), "addOn"
	r.reader.err = &planning.StaleRevisionError{
		InputRevision: 3, DraftRevision: 5,
		Itinerary: []planning.ItineraryDayView{{Date: planning.NewLocalDate(2026, time.December, 12), Stops: []planning.StopView{{
			ID: stopOneID, Place: planning.PlaceView{ID: "p015", NameVI: "Nhà thờ Đức Bà Sài Gòn", Outdoor: true, Available: true}, StartMinute: 540, EndMinute: 630,
			Selections: []planning.SelectionView{{ParticipantID: linhID, Options: []planning.SelectedOptionView{{ID: "p015-m2", Name: "Gửi xe máy", PriceVnd: &price, VisitChargeRelation: &relation, Available: true}}}},
		}}}},
	}

	response := r.put(t, linhID, "application/json", draftBody)

	p := requireProblem(t, response, http.StatusConflict)
	if p.Type != "planning-revision-stale" {
		t.Fatalf("type = %q, want planning-revision-stale", p.Type)
	}
	body := jsonOf(t, response)
	if body["title"] != "This plan changed elsewhere" || body["currentInputRevision"] != float64(3) {
		t.Errorf("problem = %#v", body)
	}
	draft, _ := body["currentDraft"].(map[string]any)
	days, _ := draft["itinerary"].([]any)
	if draft["draftRevision"] != float64(5) || len(days) != 1 {
		t.Fatalf("currentDraft = %#v", draft)
	}
	stop := days[0].(map[string]any)["stops"].([]any)[0].(map[string]any)
	if stop["stopId"] != stopOneID || stop["place"].(map[string]any)["nameVi"] != "Nhà thờ Đức Bà Sài Gòn" || len(stop["selections"].([]any)) != 1 {
		t.Errorf("stop = %#v", stop)
	}
}

// FEAT-004-T04.8-AC-05, AC-06: the module's refusals are their documented
// problems.
func TestPutDraftAnswersTheModulesRefusals(t *testing.T) {
	schedule := savedID
	for name, tc := range map[string]struct {
		err    error
		status int
		kind   string
	}{
		"not found":  {planning.ErrSessionNotFound, http.StatusNotFound, "planning-session-not-found"},
		"closed":     {&planning.SessionClosedError{State: planning.StateSaved, ScheduleID: &schedule}, http.StatusConflict, "planning-session-closed"},
		"no release": {planning.ErrReleaseUnavailable, http.StatusServiceUnavailable, "places-unavailable"},
		"invalid": {&planning.InvalidInputError{Issues: []planning.FieldIssue{{Pointer: "/itinerary/0/stops", Code: "invalid"}, {Pointer: "/itinerary/1/date", Code: "invalid"}}},
			http.StatusUnprocessableEntity, "invalid-input"},
		"failure": {unexpectedFailure{}, http.StatusInternalServerError, "internal-error"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReadRig(member("active", "member"))
			r.reader.err = tc.err

			response := r.put(t, linhID, "application/json", draftBody)

			p := requireProblem(t, response, tc.status)
			if p.Type != tc.kind {
				t.Fatalf("type = %q, want %q", p.Type, tc.kind)
			}
			if tc.kind == "invalid-input" {
				if len(p.Errors) != 2 || p.Errors[0].Pointer != "/itinerary/0/stops" || p.Errors[0].Message != "A day can have at most 12 stops." || p.Errors[1].Message != "Choose a date within your trip." {
					t.Errorf("errors = %+v, want both pointers with their messages", p.Errors)
				}
			}
		})
	}
}

// unexpectedFailure is an unexpected failure that must not reach the client.
type unexpectedFailure struct{}

func (unexpectedFailure) Error() string { return "database is down" }
