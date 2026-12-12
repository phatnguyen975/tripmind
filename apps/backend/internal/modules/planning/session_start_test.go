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
		Mode:      planning.ManualMode,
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

// choicesSource is a controlled group reader that records each read.
type choicesSource struct {
	choices planning.GroupChoices
	err     error
	reads   []readOf
}

func (c *choicesSource) Read(_ context.Context, actor planning.Actor, groupID string) (planning.GroupChoices, error) {
	c.reads = append(c.reads, readOf{actor, groupID})
	return c.choices, c.err
}

const saigonWeekend = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51"

// saigonChoices is "Saigon Weekend": Linh organizes it and Minh and An are
// active members, in join order.
func saigonChoices() planning.GroupChoices {
	return planning.GroupChoices{
		GroupID: saigonWeekend, Name: "Saigon Weekend",
		Eligible: []planning.GroupChoice{
			{AccountID: linh, DisplayName: "Linh", IsOrganizer: true},
			{AccountID: minh, DisplayName: "Minh"},
			{AccountID: "acct-an", DisplayName: "An"},
		},
	}
}

func newGroupStart(r *rig, store *sessionStore, choices *choicesSource) planning.SessionStart {
	return planning.SessionStart{Evaluator: r.evaluator(startNow), Store: store, Choices: choices}
}

// groupStart is Minh's start for "Saigon Weekend": no budget is sent, because
// the group's own applies.
func groupStart() planning.StartRequest {
	request := individualStart()
	request.Scope = "group"
	request.GroupID = ptr(saigonWeekend)
	request.IndividualBudgetVnd = nil
	return request
}

// FEAT-004-T04.6-AC-01: any eligible member starts a group session that
// selects every eligible member, the organizer first, under the group budget.
func TestStartStoresAGroupSessionWithEveryEligibleMember(t *testing.T) {
	r := newRig()
	store := newSessionStore()
	store.stored = planning.StoredSession{ID: sessionID, CreatorDisplayName: "Minh"}
	choices := &choicesSource{choices: saigonChoices()}
	request := groupStart()
	request.GroupID = ptr(strings.ToUpper(saigonWeekend)) // as sent, in capitals

	started, err := newGroupStart(r, store, choices).Start(context.Background(), minhActor, request)
	if err != nil {
		t.Fatal(err)
	}

	if len(store.started) != 1 {
		t.Fatalf("sessions stored = %d, want 1", len(store.started))
	}
	stored := store.started[0]
	if stored.CreatorID != minh || stored.GroupID == nil || *stored.GroupID != saigonWeekend {
		t.Fatalf("stored creator %q, group %v; want Minh and the canonical group ID", stored.CreatorID, stored.GroupID)
	}
	if want := []string{linh, minh, "acct-an"}; !reflect.DeepEqual(stored.Request.ParticipantIDs, want) || stored.Request.IndividualBudgetVnd != nil {
		t.Fatalf("stored participants %v, budget %v; want %v and no budget", stored.Request.ParticipantIDs, stored.Request.IndividualBudgetVnd, want)
	}
	if started.Scope != planning.GroupTrip || started.Group == nil || *started.Group != (planning.StartedGroup{ID: saigonWeekend, Name: "Saigon Weekend"}) {
		t.Fatalf("scope %q, group %+v; want the group of Saigon Weekend", started.Scope, started.Group)
	}
	if started.IndividualBudgetVnd != nil {
		t.Fatalf("individual budget = %v, want none", *started.IndividualBudgetVnd)
	}
	want := []planning.SessionParticipant{
		{ID: linh, DisplayName: "Linh"}, {ID: minh, DisplayName: "Minh", IsCreator: true}, {ID: "acct-an", DisplayName: "An"},
	}
	if !reflect.DeepEqual(started.Participants, want) {
		t.Fatalf("participants = %+v, want %+v", started.Participants, want)
	}
	if started.Choices == nil || len(started.Choices.Eligible) != 3 || len(started.Choices.Unavailable) != 0 {
		t.Fatalf("choices = %+v, want three eligible members and none unavailable", started.Choices)
	}
	if started.Evaluation == nil || started.Evaluation.Budget == nil || *started.Evaluation.Budget != (planning.Budget{Kind: planning.GroupBudget, AmountVnd: 3_000_000}) {
		t.Fatalf("evaluation = %+v, want the group budget of 3000000", started.Evaluation)
	}
	if len(choices.reads) != 1 || choices.reads[0].actor != minhActor || choices.reads[0].groupID != strings.ToUpper(saigonWeekend) {
		t.Fatalf("group reads = %+v, want one for Minh", choices.reads)
	}
}

// FEAT-004-T04.6-AC-04: a member whose account is not active is listed apart
// and not selected.
func TestStartGroupSessionLeavesOutUnavailableMembers(t *testing.T) {
	r := newRig()
	store := newSessionStore()
	choices := &choicesSource{choices: saigonChoices()}
	choices.choices.Eligible = choices.choices.Eligible[:2]
	choices.choices.Unavailable = []planning.GroupChoice{{AccountID: "acct-an", DisplayName: "An"}}

	started, err := newGroupStart(r, store, choices).Start(context.Background(), linhActor, groupStart())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{linh, minh}; !reflect.DeepEqual(store.started[0].Request.ParticipantIDs, want) {
		t.Fatalf("stored participants = %v, want %v", store.started[0].Request.ParticipantIDs, want)
	}
	if len(started.Participants) != 2 || len(started.Choices.Unavailable) != 1 || started.Choices.Unavailable[0].DisplayName != "An" {
		t.Fatalf("participants %+v, unavailable %+v; want Linh and Minh, and An apart", started.Participants, started.Choices.Unavailable)
	}
}

// FEAT-004-T04.6-AC-02: the group is looked up right after the access check,
// before the release, and a group the actor cannot see is one error.
func TestStartGroupSessionReportsAnUnknownGroupBeforeTheRelease(t *testing.T) {
	for name, release := range map[string]error{"release active": nil, "no release": places.ErrUnavailable} {
		t.Run(name, func(t *testing.T) {
			r := newRig()
			r.releases.err = release
			store := newSessionStore()
			choices := &choicesSource{err: planning.ErrGroupNotFound}
			request := groupStart()
			request.IndividualBudgetVnd = ptr(int64(999)) // an invalid field is not reported first
			_, err := newGroupStart(r, store, choices).Start(context.Background(), minhActor, request)
			if !errors.Is(err, planning.ErrGroupNotFound) {
				t.Fatalf("err = %v, want ErrGroupNotFound", err)
			}
			if len(r.releases.requests) != 0 || len(store.started) != 0 {
				t.Fatalf("release reads %d, sessions stored %d; want none", len(r.releases.requests), len(store.started))
			}
		})
	}
}

// FEAT-004-T04.6-AC-02: a group ID that is missing or malformed is a field
// issue that reads no group, and an account that is not an active member reads
// none either.
func TestStartGroupSessionReadsNoGroupForAMissingOrMalformedID(t *testing.T) {
	for name, groupID := range map[string]*string{
		"missing": nil, "malformed": ptr("not-a-group"), "unhyphenated": ptr("0b9c3c1e6f2a4d5e9a872f1c7d3e4b51"),
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig()
			store := newSessionStore()
			choices := &choicesSource{choices: saigonChoices()}
			request := groupStart()
			request.GroupID = groupID
			_, err := newGroupStart(r, store, choices).Start(context.Background(), minhActor, request)
			var invalid *planning.InvalidInputError
			code := "invalid"
			if groupID == nil {
				code = "required"
			}
			if !errors.As(err, &invalid) || !reflect.DeepEqual(invalid.Issues, []planning.FieldIssue{{Pointer: "/groupId", Code: code}}) {
				t.Fatalf("err = %v, want only a /groupId %s issue", err, code)
			}
			if len(choices.reads) != 0 || len(store.started) != 0 {
				t.Fatalf("group reads %d, sessions stored %d; want none", len(choices.reads), len(store.started))
			}
		})
	}
	t.Run("not an active member", func(t *testing.T) {
		choices := &choicesSource{choices: saigonChoices()}
		suspended := planning.Actor{AccountID: minh, Role: "member", Status: "suspended"}
		_, err := newGroupStart(newRig(), newSessionStore(), choices).Start(context.Background(), suspended, groupStart())
		if !errors.Is(err, planning.ErrAccessDenied) || len(choices.reads) != 0 {
			t.Fatalf("err = %v, group reads %d; want ErrAccessDenied and no read", err, len(choices.reads))
		}
	})
}

// FEAT-004-T04.6-AC-03: after the release, a group start that sends a budget
// is a field issue.
func TestStartGroupSessionRejectsABudgetInTheRequest(t *testing.T) {
	r := newRig()
	store := newSessionStore()
	request := groupStart()
	request.IndividualBudgetVnd = ptr(int64(1_000_000))
	_, err := newGroupStart(r, store, &choicesSource{choices: saigonChoices()}).Start(context.Background(), minhActor, request)
	var invalid *planning.InvalidInputError
	if !errors.As(err, &invalid) || !reflect.DeepEqual(invalid.Issues, []planning.FieldIssue{{Pointer: "/individualBudgetVnd", Code: "invalid"}}) {
		t.Fatalf("err = %v, want an /individualBudgetVnd issue", err)
	}
	if len(store.started) != 0 {
		t.Fatalf("sessions stored = %d, want 0", len(store.started))
	}
	// With no release the start is unavailable first, as for an individual start.
	r.releases.err = places.ErrUnavailable
	if _, err := newGroupStart(r, store, &choicesSource{choices: saigonChoices()}).Start(context.Background(), minhActor, request); !errors.Is(err, planning.ErrReleaseUnavailable) {
		t.Fatalf("err = %v, want ErrReleaseUnavailable", err)
	}
}

// FEAT-004-T04.6-AC-03: a group without a budget cannot start, and that is
// reported before the open-session limit.
func TestStartGroupSessionNeedsAGroupBudgetBeforeTheLimit(t *testing.T) {
	r := newRig()
	r.groups.inputs.GroupBudgetVnd = nil
	store := newSessionStore()
	store.err = planning.ErrOpenSessionLimit
	_, err := newGroupStart(r, store, &choicesSource{choices: saigonChoices()}).Start(context.Background(), minhActor, groupStart())
	if !errors.Is(err, planning.ErrGroupBudgetRequired) {
		t.Fatalf("err = %v, want ErrGroupBudgetRequired", err)
	}
	if len(store.started) != 0 {
		t.Fatalf("sessions stored = %d, want 0", len(store.started))
	}
}

// FEAT-004-T04.6-AC-03: the group's budget is read from the group source, not
// the request, and the limit still applies to a group session.
func TestStartGroupSessionReportsTheOpenSessionLimit(t *testing.T) {
	store := newSessionStore()
	store.err = planning.ErrOpenSessionLimit
	_, err := newGroupStart(newRig(), store, &choicesSource{choices: saigonChoices()}).Start(context.Background(), minhActor, groupStart())
	if !errors.Is(err, planning.ErrOpenSessionLimit) {
		t.Fatalf("err = %v, want ErrOpenSessionLimit", err)
	}
}

// FEAT-004-T04.6-AC-01: without a group reader a group start cannot run, and
// an individual start still can.
func TestStartGroupSessionNeedsAGroupReader(t *testing.T) {
	start := planning.SessionStart{Evaluator: newRig().evaluator(startNow), Store: newSessionStore()}
	if _, err := start.Start(context.Background(), minhActor, groupStart()); err == nil || errors.Is(err, planning.ErrGroupNotFound) {
		t.Fatalf("err = %v, want a configuration error", err)
	}
	if _, err := start.Start(context.Background(), linhActor, individualStart()); err != nil {
		t.Fatalf("individual start: %v", err)
	}
}
