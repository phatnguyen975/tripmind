package planning_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// sessionStore is a controlled session store that records each start.
type sessionStore struct {
	started []planning.NewSession
	stored  planning.StoredSession
	err     error
}

func (s *sessionStore) StartSession(_ context.Context, session planning.NewSession) (planning.StoredSession, error) {
	s.started = append(s.started, session)
	return s.stored, s.err
}

// afterFirstRead answers like the wrapped source once and then reports no
// active release, as when an import deactivates the release between reads.
type afterFirstRead struct {
	inner *releaseSource
	reads int
}

func (a *afterFirstRead) Read(ctx context.Context, request places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	a.reads++
	if a.reads > 1 {
		return places.PlanningFactsResult{}, places.ErrUnavailable
	}
	return a.inner.Read(ctx, request)
}

var linhActor = planning.Actor{AccountID: linh, Role: "member", Status: "active"}

const sessionID = "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13"

func newStart(r *rig, store *sessionStore, now func() time.Time) planning.SessionStart {
	return planning.SessionStart{Evaluator: r.evaluator(now), Store: store}
}

func newSessionStore() *sessionStore {
	return &sessionStore{stored: planning.StoredSession{ID: sessionID, CreatorDisplayName: "Linh"}}
}

func opens(date planning.LocalDate, opensAt, closesAt int) planning.DayInput {
	return planning.DayInput{Date: &date, OpensAtMinute: &opensAt, ClosesAtMinute: &closesAt}
}

// individualStart is Linh's start of the AC-001 trip: 2026-12-12 and
// 2026-12-13 from 08:00 to 21:00 at p017 with a budget of 1,000,000 VND.
func individualStart() planning.StartRequest {
	return planning.StartRequest{
		Scope:               "individual",
		Days:                []planning.DayInput{opens(day(2026, time.December, 12), 480, 1260), opens(day(2026, time.December, 13), 480, 1260)},
		StartPlaceID:        "p017",
		IndividualBudgetVnd: ptr(int64(1_000_000)),
		Language:            planning.English,
	}
}

var startNow = at(2026, time.December, 7, 10, 0)

// FEAT-004-T04.5-AC-01: an individual start stores the inputs and an empty
// draft once, and returns the open session with its first evaluation.
func TestStartStoresAnIndividualSessionAndEvaluatesIt(t *testing.T) {
	r := newRig()
	store := newSessionStore()

	started, err := newStart(r, store, startNow).Start(context.Background(), linhActor, individualStart())
	if err != nil {
		t.Fatal(err)
	}

	if len(store.started) != 1 {
		t.Fatalf("sessions stored = %d, want 1", len(store.started))
	}
	want := planning.NewSession{
		CreatorID: linh,
		Request: planning.RequestDocument{
			V: 1,
			Days: []planning.DayDocument{
				{Date: "2026-12-12", OpensAtMinute: 480, ClosesAtMinute: 1260},
				{Date: "2026-12-13", OpensAtMinute: 480, ClosesAtMinute: 1260},
			},
			StartingPlaceID: "p017", IndividualBudgetVnd: ptr(int64(1_000_000)), ParticipantIDs: []string{linh},
		},
		Draft:     planning.DraftDocument{V: 1, Itinerary: []planning.DraftDate{}},
		At:        startNow(),
		OpenLimit: 20,
	}
	if !reflect.DeepEqual(store.started[0], want) {
		t.Fatalf("stored session = %+v\nwant %+v", store.started[0], want)
	}

	if started.ID != sessionID || started.Mode != "manual" || started.State != "open" {
		t.Fatalf("identity = %q %q %q, want %s manual open", started.ID, started.Mode, started.State, sessionID)
	}
	if started.InputRevision != 1 || started.DraftRevision != 1 || !started.CreatedAt.Equal(startNow()) || !started.UpdatedAt.Equal(started.CreatedAt) {
		t.Fatalf("revisions %d/%d, created %v, updated %v; want 1/1 at the start time", started.InputRevision, started.DraftRevision, started.CreatedAt, started.UpdatedAt)
	}
	if started.Scope != planning.IndividualTrip || started.IndividualBudgetVnd == nil || *started.IndividualBudgetVnd != 1_000_000 {
		t.Fatalf("scope %q, budget %v; want individual 1000000", started.Scope, started.IndividualBudgetVnd)
	}
	wantPlace := planning.StartingPlace{ID: "p017", NameVI: "Phố đi bộ Nguyễn Huệ", NameEN: ptr("Nguyen Hue Walking Street"), Outdoor: true, Available: true}
	if !reflect.DeepEqual(started.StartingPlace, wantPlace) {
		t.Fatalf("starting place = %+v, want %+v", started.StartingPlace, wantPlace)
	}
	if want := []planning.SessionParticipant{{ID: linh, DisplayName: "Linh", IsCreator: true}}; !reflect.DeepEqual(started.Participants, want) {
		t.Fatalf("participants = %+v, want %+v", started.Participants, want)
	}
	if len(started.Days) != 2 || started.Days[1].Date != day(2026, time.December, 13) || started.Days[1].ClosesAtMinute != 1260 {
		t.Fatalf("days = %+v", started.Days)
	}
	if started.Evaluation == nil || started.Evaluation.Budget == nil || *started.Evaluation.Budget != (planning.Budget{Kind: planning.IndividualBudget, AmountVnd: 1_000_000}) {
		t.Fatalf("evaluation = %+v, want the individual budget of 1000000", started.Evaluation)
	}
	if got := started.Evaluation.Participants; len(got) != 1 || got[0].ParticipantID != linh || got[0].DisplayName != "Linh" || got[0].EstimateVnd != 0 {
		t.Fatalf("evaluated participants = %+v, want Linh with no spending", got)
	}
	if len(r.forecasts.requests) != 0 || len(r.groups.reads) != 0 {
		t.Fatalf("forecast requests %v, group reads %v; an empty individual draft needs neither", r.forecasts.requests, r.groups.reads)
	}
}

// FEAT-004-T04.5-AC-02: an account that is not an active member is denied
// before any read, so nothing is looked up or stored.
func TestStartDeniesAnAccountThatIsNotAnActiveMemberBeforeAnyRead(t *testing.T) {
	for name, actor := range map[string]planning.Actor{
		"suspended":     {AccountID: linh, Role: "member", Status: "suspended"},
		"pending":       {AccountID: linh, Role: "member", Status: "pending_activation"},
		"business":      {AccountID: linh, Role: "business", Status: "active"},
		"administrator": {AccountID: linh, Role: "admin", Status: "active"},
		"anonymous":     {Role: "member", Status: "active"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig()
			store := newSessionStore()
			_, err := newStart(r, store, startNow).Start(context.Background(), actor, individualStart())
			if !errors.Is(err, planning.ErrAccessDenied) {
				t.Fatalf("err = %v, want ErrAccessDenied", err)
			}
			if len(r.releases.requests) != 0 || len(r.calendars.years) != 0 || len(r.groups.reads) != 0 || len(store.started) != 0 {
				t.Fatalf("reads %d/%d/%d, stores %d; want none", len(r.releases.requests), len(r.calendars.years), len(r.groups.reads), len(store.started))
			}
		})
	}
}

// FEAT-004-T04.5-AC-04: with no active release the start is unavailable
// before the field values are checked, so an invalid budget is not reported.
func TestStartIsUnavailableWithoutAnActiveReleaseBeforeAnyFieldCheck(t *testing.T) {
	for name, mutate := range map[string]func(*planning.StartRequest){
		"valid":          func(*planning.StartRequest) {},
		"invalid budget": func(r *planning.StartRequest) { r.IndividualBudgetVnd = ptr(int64(999)) },
		"no budget":      func(r *planning.StartRequest) { r.IndividualBudgetVnd = nil },
		"transport":      func(r *planning.StartRequest) { r.Issues = []planning.FieldIssue{{Pointer: "/days", Code: "invalid"}} },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig()
			r.releases.err = places.ErrUnavailable
			store := newSessionStore()
			request := individualStart()
			mutate(&request)
			_, err := newStart(r, store, startNow).Start(context.Background(), linhActor, request)
			if !errors.Is(err, planning.ErrReleaseUnavailable) {
				t.Fatalf("err = %v, want ErrReleaseUnavailable", err)
			}
			if len(store.started) != 0 {
				t.Fatalf("sessions stored = %d, want 0", len(store.started))
			}
		})
	}
}

// FEAT-004-T04.5-AC-03: each invalid input is reported with the pointer of
// the offending field, and nothing is stored.
func TestStartRejectsInvalidInputsWithTheirPointers(t *testing.T) {
	window := func(date planning.LocalDate, opensAt, closesAt int) planning.DayInput {
		return opens(date, opensAt, closesAt)
	}
	dec := func(d int) planning.LocalDate { return day(2026, time.December, d) }
	cases := []struct {
		name   string
		mutate func(*planning.StartRequest)
		want   []planning.FieldIssue
	}{
		{"first date before today", func(r *planning.StartRequest) {
			r.Days = []planning.DayInput{window(dec(6), 480, 1260), window(dec(7), 480, 1260)}
		}, []planning.FieldIssue{{Pointer: "/days/0/date", Code: "invalid"}}},
		{"eight dates", func(r *planning.StartRequest) {
			r.Days = nil
			for d := 12; d <= 19; d++ {
				r.Days = append(r.Days, window(dec(d), 480, 1260))
			}
		}, []planning.FieldIssue{{Pointer: "/days", Code: "invalid"}}},
		{"no dates", func(r *planning.StartRequest) { r.Days = []planning.DayInput{} },
			[]planning.FieldIssue{{Pointer: "/days", Code: "invalid"}}},
		{"first date more than 365 days ahead", func(r *planning.StartRequest) {
			r.Days = []planning.DayInput{window(day(2027, time.December, 8), 480, 1260)}
		}, []planning.FieldIssue{{Pointer: "/days/0/date", Code: "invalid"}}},
		{"dates that are not consecutive", func(r *planning.StartRequest) {
			r.Days = []planning.DayInput{window(dec(12), 480, 1260), window(dec(14), 480, 1260)}
		}, []planning.FieldIssue{{Pointer: "/days/1/date", Code: "invalid"}}},
		{"dates out of order", func(r *planning.StartRequest) {
			r.Days = []planning.DayInput{window(dec(13), 480, 1260), window(dec(12), 480, 1260)}
		}, []planning.FieldIssue{{Pointer: "/days/1/date", Code: "invalid"}}},
		{"closes before it opens", func(r *planning.StartRequest) {
			r.Days = []planning.DayInput{window(dec(12), 1260, 480)}
		}, []planning.FieldIssue{{Pointer: "/days/0/closesAtMinute", Code: "invalid"}}},
		{"window longer than 24 hours", func(r *planning.StartRequest) {
			r.Days = []planning.DayInput{window(dec(12), 480, 1921)}
		}, []planning.FieldIssue{{Pointer: "/days/0/closesAtMinute", Code: "invalid"}}},
		{"window overlapping the next date's", func(r *planning.StartRequest) {
			r.Days = []planning.DayInput{window(dec(12), 1080, 1620), window(dec(13), 120, 1260)}
		}, []planning.FieldIssue{{Pointer: "/days/0/closesAtMinute", Code: "invalid"}}},
		{"opening minute out of range", func(r *planning.StartRequest) {
			r.Days = []planning.DayInput{window(dec(12), 1440, 1500)}
		}, []planning.FieldIssue{{Pointer: "/days/0/opensAtMinute", Code: "invalid"}}},
		{"closing minute out of range", func(r *planning.StartRequest) {
			r.Days = []planning.DayInput{window(dec(12), 1439, 2881)}
		}, []planning.FieldIssue{{Pointer: "/days/0/closesAtMinute", Code: "invalid"}}},
		{"budget of 999", func(r *planning.StartRequest) { r.IndividualBudgetVnd = ptr(int64(999)) },
			[]planning.FieldIssue{{Pointer: "/individualBudgetVnd", Code: "invalid"}}},
		{"budget of 1,000,000,001", func(r *planning.StartRequest) { r.IndividualBudgetVnd = ptr(int64(1_000_000_001)) },
			[]planning.FieldIssue{{Pointer: "/individualBudgetVnd", Code: "invalid"}}},
		{"missing budget", func(r *planning.StartRequest) { r.IndividualBudgetVnd = nil },
			[]planning.FieldIssue{{Pointer: "/individualBudgetVnd", Code: "required"}}},
		{"group ID with an individual trip", func(r *planning.StartRequest) { r.GroupID = ptr("0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51") },
			[]planning.FieldIssue{{Pointer: "/groupId", Code: "invalid"}}},
		{"starting place outside the active release", func(r *planning.StartRequest) { r.StartPlaceID = "p999" },
			[]planning.FieldIssue{{Pointer: "/startingPlaceId", Code: "invalid"}}},
		{"malformed starting place", func(r *planning.StartRequest) { r.StartPlaceID = "P017!" },
			[]planning.FieldIssue{{Pointer: "/startingPlaceId", Code: "invalid"}}},
		{"unknown scope", func(r *planning.StartRequest) { r.Scope = "solo" },
			[]planning.FieldIssue{{Pointer: "/scope", Code: "invalid"}}},
		{"issues the transport found come first", func(r *planning.StartRequest) {
			r.Issues = []planning.FieldIssue{{Pointer: "/extra", Code: "invalid"}}
			r.IndividualBudgetVnd = ptr(int64(999))
		}, []planning.FieldIssue{{Pointer: "/extra", Code: "invalid"}, {Pointer: "/individualBudgetVnd", Code: "invalid"}}},
		{"one issue per field", func(r *planning.StartRequest) {
			r.Issues = []planning.FieldIssue{{Pointer: "/individualBudgetVnd", Code: "required"}}
			r.IndividualBudgetVnd = nil
		}, []planning.FieldIssue{{Pointer: "/individualBudgetVnd", Code: "required"}}},
		{"a day the transport could not decode", func(r *planning.StartRequest) {
			r.Days = []planning.DayInput{{OpensAtMinute: ptr(480), ClosesAtMinute: ptr(1260)}}
			r.Issues = []planning.FieldIssue{{Pointer: "/days/0/date", Code: "invalid"}}
		}, []planning.FieldIssue{{Pointer: "/days/0/date", Code: "invalid"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig()
			store := newSessionStore()
			request := individualStart()
			c.mutate(&request)
			_, err := newStart(r, store, startNow).Start(context.Background(), linhActor, request)
			var invalid *planning.InvalidInputError
			if !errors.As(err, &invalid) {
				t.Fatalf("err = %v, want an InvalidInputError", err)
			}
			if !reflect.DeepEqual(invalid.Issues, c.want) {
				t.Fatalf("issues = %+v, want %+v", invalid.Issues, c.want)
			}
			if len(store.started) != 0 {
				t.Fatalf("sessions stored = %d, want 0", len(store.started))
			}
		})
	}
}

// FEAT-004-T04.5-AC-03: each bound of AC-006 is accepted and stored.
func TestStartAcceptsEveryBound(t *testing.T) {
	week := func(first planning.LocalDate, n int) []planning.DayInput {
		var days []planning.DayInput
		for i := range n {
			days = append(days, opens(first.AddDays(i), 480, 1260))
		}
		return days
	}
	cases := map[string]func(*planning.StartRequest){
		"today":                     func(r *planning.StartRequest) { r.Days = week(day(2026, time.December, 7), 1) },
		"seven dates":               func(r *planning.StartRequest) { r.Days = week(day(2026, time.December, 12), 7) },
		"first date 365 days ahead": func(r *planning.StartRequest) { r.Days = week(day(2027, time.December, 7), 1) },
		"window of 18:00 to 02:00 the next day": func(r *planning.StartRequest) {
			r.Days = []planning.DayInput{opens(day(2026, time.December, 12), 1080, 1560)}
		},
		"window of exactly 24 hours": func(r *planning.StartRequest) {
			r.Days = []planning.DayInput{opens(day(2026, time.December, 12), 0, 1440)}
		},
		"abutting windows": func(r *planning.StartRequest) {
			r.Days = []planning.DayInput{opens(day(2026, time.December, 12), 1080, 1560), opens(day(2026, time.December, 13), 120, 1260)}
		},
		"budget of 1,000":         func(r *planning.StartRequest) { r.IndividualBudgetVnd = ptr(int64(1000)) },
		"budget of 1,000,000,000": func(r *planning.StartRequest) { r.IndividualBudgetVnd = ptr(int64(1_000_000_000)) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig()
			store := newSessionStore()
			request := individualStart()
			mutate(&request)
			started, err := newStart(r, store, startNow).Start(context.Background(), linhActor, request)
			if err != nil {
				t.Fatal(err)
			}
			if len(store.started) != 1 || len(started.Days) != len(request.Days) {
				t.Fatalf("stored %d sessions with %d days; want 1 with %d", len(store.started), len(started.Days), len(request.Days))
			}
		})
	}
}

// FEAT-004-T04.5-AC-05: the store's open-session limit reaches the caller
// unchanged, and nothing is evaluated.
func TestStartReportsTheOpenSessionLimit(t *testing.T) {
	r := newRig()
	store := newSessionStore()
	store.err = planning.ErrOpenSessionLimit
	started, err := newStart(r, store, startNow).Start(context.Background(), linhActor, individualStart())
	if !errors.Is(err, planning.ErrOpenSessionLimit) {
		t.Fatalf("err = %v, want ErrOpenSessionLimit", err)
	}
	if started.ID != "" || len(r.forecasts.requests) != 0 {
		t.Fatalf("started %+v after a refused start", started)
	}
}

// FEAT-004-T04.5-AC-02: an account the store finds no longer eligible under
// its lock is denied, as a suspension between the check and the write.
func TestStartReportsAnAccountThatStoppedBeingEligible(t *testing.T) {
	store := newSessionStore()
	store.err = planning.ErrAccessDenied
	_, err := newStart(newRig(), store, startNow).Start(context.Background(), linhActor, individualStart())
	if !errors.Is(err, planning.ErrAccessDenied) {
		t.Fatalf("err = %v, want ErrAccessDenied", err)
	}
}

// FEAT-004-T04.5-AC-04: a release that stops being active after the session
// is stored leaves the session started with no evaluation, as AC-058 allows
// reads while no release is active.
func TestStartKeepsTheSessionWhenTheReleaseEndsBeforeItsEvaluation(t *testing.T) {
	r := newRig()
	store := newSessionStore()
	start := planning.SessionStart{
		Evaluator: planning.Evaluator{
			Evidence:  planning.Evidence{Releases: &afterFirstRead{inner: r.releases}, Calendars: r.calendars},
			Groups:    r.groups,
			Forecasts: r.forecasts,
			Now:       startNow,
		},
		Store: store,
	}
	started, err := start.Start(context.Background(), linhActor, individualStart())
	if err != nil {
		t.Fatal(err)
	}
	if started.ID != sessionID || started.Evaluation != nil || len(store.started) != 1 {
		t.Fatalf("started %q with evaluation %v and %d stored; want the session without an evaluation", started.ID, started.Evaluation, len(store.started))
	}
}

// FEAT-004-T04.5-AC-03: only the scope the individual start supports is
// accepted for now, and a group scope is reported as a field issue.
func TestStartDoesNotYetStartGroupSessions(t *testing.T) {
	request := individualStart()
	request.Scope = "group"
	request.IndividualBudgetVnd = nil
	request.GroupID = ptr("0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51")
	store := newSessionStore()
	_, err := newStart(newRig(), store, startNow).Start(context.Background(), linhActor, request)
	var invalid *planning.InvalidInputError
	if !errors.As(err, &invalid) || !strings.Contains(invalid.Issues[0].Pointer, "/scope") || len(store.started) != 0 {
		t.Fatalf("err = %v, stored %d; want a /scope issue and nothing stored", err, len(store.started))
	}
}
