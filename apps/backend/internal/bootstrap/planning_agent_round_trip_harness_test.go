package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// The synthetic secrets a round trip must keep. They use no character a JSON
// encoder escapes, so a search for them cannot miss an encoded copy.
const (
	tripKey     = "secret-credential-5d1e9a"
	tripGroupID = "9f0c1d2e-0000-4000-8000-0000000000aa"
	tripBudget  = 9876543
	// tripLowCap is under the price of one visit, so it is broken.
	tripLowCap = 37373
)

const (
	tripDate       = "2026-12-20"
	tripPrice      = 40000
	quietPlaceText = "A quiet lakeside cafe."
	promoPost      = "promo-post-half-price-in-district-d1"
)

// Friday 18 December 2026, 10:00 local, two days before the trip.
var tripNow = time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC)

// tripWorld holds what the narrow ports read: a group, its accounts, one
// checked release and its calendar. It counts the reads.
type tripWorld struct {
	// selected travel; the group has one more member who does not.
	selected    int
	description string
	// publishedPosts stands for content no planning port leads to.
	publishedPosts []string
	interestErr    error

	partyReads, groupReads, interestReads, visitReads, catalogReads int
	groupsAsked                                                     []string
	interestAccounts, visitAccounts                                 []string
}

func newTripWorld(selected int) *tripWorld {
	return &tripWorld{selected: selected, description: quietPlaceText, publishedPosts: []string{promoPost}}
}

func tripAccount(i int) string { return fmt.Sprintf("a1b2c3d4-0000-4000-8000-%012d", i+1) }
func tripName(i int) string    { return fmt.Sprintf("secret-name-%02d", i+1) }
func tripEmail(i int) string   { return fmt.Sprintf("secret.%02d@example.test", i+1) }
func tripRef(i int) string     { return fmt.Sprintf("m%d", i+1) }

func tripCap(i int) int64 {
	if i == 0 {
		return tripLowCap
	}
	return int64(7654000 + i)
}

func (w *tripWorld) refs() []string {
	refs := make([]string, w.selected)
	for i := range refs {
		refs[i] = tripRef(i)
	}
	return refs
}

// secrets lists every value that must reach neither the model nor telemetry.
func (w *tripWorld) secrets() []string {
	secrets := []string{tripKey, tripGroupID, fmt.Sprint(tripBudget)}
	for i := range w.selected + 1 {
		secrets = append(secrets, tripAccount(i), tripName(i), tripEmail(i), fmt.Sprint(tripCap(i)))
	}
	return secrets
}

func (w *tripWorld) FindAgentRunParty(context.Context, string) (planning.AgentRunParty, error) {
	w.partyReads++
	groupID := tripGroupID
	party := planning.AgentRunParty{
		Creator: planning.Actor{AccountID: tripAccount(0), Role: "member", Status: "active"},
		GroupID: &groupID, Accounts: map[string]string{},
	}
	for i := range w.selected {
		party.Accounts[tripRef(i)] = tripAccount(i)
	}
	return party, nil
}

func (w *tripWorld) PlanningInputsForMember(_ context.Context, groupID, _ string) (groups.PlanningInputs, error) {
	w.groupReads++
	w.groupsAsked = append(w.groupsAsked, groupID)
	budget := int64(tripBudget)
	inputs := groups.PlanningInputs{GroupBudgetVnd: &budget}
	for i := range w.selected + 1 {
		limit := tripCap(i)
		inputs.Members = append(inputs.Members, groups.PlanningMember{
			AccountID: tripAccount(i), DisplayName: tripName(i) + " " + tripEmail(i), Eligible: true, PersonalCapVnd: &limit,
		})
	}
	return inputs, nil
}

func (w *tripWorld) MemberGroupIDs(context.Context, string) ([]string, error) { return nil, nil }

func (w *tripWorld) ListMemberInterestsByAccounts(_ context.Context, ids []string) (map[string][]string, error) {
	w.interestReads++
	w.interestAccounts = append(w.interestAccounts, ids...)
	if w.interestErr != nil {
		return nil, w.interestErr
	}
	interests := map[string][]string{}
	for _, id := range ids {
		interests[id] = []string{"coffee"}
	}
	return interests, nil
}

func (w *tripWorld) ListVisitedPlaceIDsByAccounts(_ context.Context, ids []string) (map[string][]string, error) {
	w.visitReads++
	w.visitAccounts = append(w.visitAccounts, ids...)
	visits := map[string][]string{}
	for _, id := range ids {
		visits[id] = []string{"p1"}
	}
	return visits, nil
}

func (w *tripWorld) CatalogPlaces(context.Context, string) ([]places.CatalogRecord, error) {
	w.catalogReads++
	// p9 is where the trip starts. It sells nothing, so no search offers it.
	return []places.CatalogRecord{
		{PlaceID: "p1", TypeCode: "cafe", District: "d1", Description: w.description, PriceLevel: 1},
		{PlaceID: "p9", TypeCode: "hotel", District: "d1", Description: "The starting point.", PriceLevel: 1},
	}, nil
}

func (w *tripWorld) PlanningPlaces(context.Context, string, []string) ([]places.PlanningPlaceRecord, error) {
	var periods []places.OpeningPeriod
	for weekday := 1; weekday <= 7; weekday++ {
		periods = append(periods, places.OpeningPeriod{Weekday: weekday, OpensAt: 6 * 60, ClosesAt: 22 * 60})
	}
	var records []places.PlanningPlaceRecord
	for _, id := range []string{"p1", "p9"} {
		records = append(records, places.PlanningPlaceRecord{
			Place:   places.PlanningPlace{ID: id, NameVI: "Quan " + id, Latitude: 21.05, Longitude: 105.82, TypicalDurationMin: 60},
			Periods: periods,
		})
	}
	return records, nil
}

func (w *tripWorld) ReleaseOptions(context.Context, string) ([]places.PlanningOption, error) {
	return []places.PlanningOption{{ID: "p1-t", PlaceID: "p1", Name: "Tea", PriceVND: tripPrice, VisitChargeRelation: places.CoversVisit}}, nil
}

func (w *tripWorld) TravelLegs(context.Context, string, []string) ([]places.TravelRecord, error) {
	return []places.TravelRecord{{From: "p9", To: "p1", Minutes: 10}}, nil
}

func (w *tripWorld) PinnedCalendars(context.Context, []string) ([]planning.AgentHolidayCalendar, error) {
	return []planning.AgentHolidayCalendar{{
		ReleaseID: "calendar-1", Version: "v1",
		CoversFrom: planning.NewLocalDate(2026, time.January, 1), CoversTo: planning.NewLocalDate(2026, time.December, 31),
	}}, nil
}

func (w *tripWorld) Forecast(context.Context, float64, float64) (planning.CellForecast, error) {
	return planning.CellForecast{Provider: "fake", RetrievedAt: tripNow}, nil
}

// limits is what a stage owner supplies to the checks: the budget and caps of
// the group under run-local references.
func (w *tripWorld) limits(ctx context.Context, scope planning.AgentToolScope) (planning.AgentSpendingLimits, error) {
	budget := planning.Vnd(tripBudget)
	limits := planning.AgentSpendingLimits{Mode: planning.GroupTrip, BudgetVnd: &budget}
	for i, ref := range scope.ParticipantRefs {
		limit := planning.Vnd(tripCap(i))
		limits.Members = append(limits.Members, planning.AgentMemberLimit{Ref: ref, Eligible: true, CapVnd: &limit})
	}
	return limits, nil
}

type sentRequest struct {
	url    string
	header http.Header
	body   []byte
}

type sentMessage struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content"`
	ToolCallID string          `json:"tool_call_id"`
}

func (r sentRequest) messages(t *testing.T) []sentMessage {
	t.Helper()
	var payload struct {
		Messages []sentMessage `json:"messages"`
	}
	if err := json.Unmarshal(r.body, &payload); err != nil {
		t.Fatalf("request body %q: %v", r.body, err)
	}
	return payload.Messages
}

// results are the tool messages of a request: their call references and the
// JSON the model was given.
func (r sentRequest) results(t *testing.T) (refs, contents []string) {
	t.Helper()
	for _, message := range r.messages(t) {
		if message.Role != "tool" {
			continue
		}
		var content string
		if err := json.Unmarshal(message.Content, &content); err != nil {
			t.Fatalf("tool content %q: %v", message.Content, err)
		}
		refs, contents = append(refs, message.ToolCallID), append(contents, content)
	}
	return refs, contents
}

type scriptedCall struct{ ref, name, arguments string }

func toolTurn(calls ...scriptedCall) string {
	var list []any
	for _, call := range calls {
		list = append(list, map[string]any{"id": call.ref, "type": "function",
			"function": map[string]string{"name": call.name, "arguments": call.arguments}})
	}
	return scriptedResponse("tool_calls", map[string]any{"role": "assistant", "tool_calls": list})
}

func textTurn(content string) string {
	return scriptedResponse("stop", map[string]any{"role": "assistant", "content": content})
}

func scriptedResponse(finish string, message map[string]any) string {
	// Maps of strings always marshal.
	body, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"finish_reason": finish, "message": message}},
		"usage":   map[string]int{"prompt_tokens": 11, "completion_tokens": 7},
	})
	return string(body)
}

const emptyProposal = `{"candidates":[],"dayFrame":[]}`

// roundTrip composes the adapter from deployment settings, the gateway with
// the real handlers over the real peer operations, and the stage runner with
// the product's telemetry. Only the provider and the stores are fakes.
type roundTrip struct {
	t       *testing.T
	world   *tripWorld
	client  *model.Client
	stages  AgentStages
	gateway planning.AgentToolGateway
	logs    bytes.Buffer
	spans   *tracetest.InMemoryExporter
	runner  planning.AgentStageRunner

	script   []string
	requests []sentRequest
	handled  map[string]int
}

func newRoundTrip(t *testing.T, world *tripWorld) *roundTrip {
	t.Helper()
	trip := &roundTrip{t: t, world: world, handled: map[string]int{}, spans: tracetest.NewInMemoryExporter()}

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		trip.requests = append(trip.requests, sentRequest{url: r.URL.String(), header: r.Header.Clone(), body: body})
		if len(trip.script) == 0 {
			t.Error("the provider received a request beyond its script")
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, trip.script[0])
		trip.script = trip.script[1:]
	}))
	t.Cleanup(provider.Close)

	values := map[string]string{
		"AGENT_MODEL_PROFILE_VERSION": "bundle-1", "AGENT_MODEL_ENDPOINT": provider.URL + "/chat/completions",
		"AGENT_MODEL_ID": "fake-model", "AGENT_MODEL_API_KEY": tripKey,
	}
	settings, err := config.Settings(func(name string) string { return values[name] }).AgentModel()
	if err != nil {
		t.Fatal(err)
	}
	if trip.client, trip.stages, err = PlanningAgentModel(settings, "prompts-1"); err != nil {
		t.Fatal(err)
	}

	catalog := planningAgentCatalog{source: places.PlanningCatalog{Store: world}}
	evidence := planning.AgentPlaces{Catalog: catalog, Calendars: world}
	profiles := planning.AgentProfiles{
		Parties: world, Groups: PlanningGroups(groups.GroupPlanning{Store: world}),
		Interests: accounts.ParticipantInterests{Store: world}, Visits: places.VisitHistoryReader{Store: world},
	}
	checks := planning.AgentChecks{Catalog: catalog, Calendars: world, Limits: world.limits, Forecasts: world,
		Now: func() time.Time { return tripNow }}
	trip.gateway = planning.AgentToolGateway{Window: 30 * time.Second, Handlers: map[string]planning.AgentToolHandler{}}
	for name, handler := range map[string]planning.AgentToolHandler{
		"get_profile": profiles.Handle, "search_places": evidence.SearchPlaces, "get_menu": evidence.Menu,
		"get_travel_time": evidence.TravelTime, "compute_cost": checks.ComputeCost, "validate_plan": checks.ValidatePlan,
	} {
		trip.gateway.Handlers[name] = func(ctx context.Context, scope planning.AgentToolScope, arguments json.RawMessage) (json.RawMessage, planning.AgentToolRejection, error) {
			trip.handled[name]++
			return handler(ctx, scope, arguments)
		}
	}

	exporter := sdktrace.NewTracerProvider(sdktrace.WithSyncer(trip.spans))
	t.Cleanup(func() { _ = exporter.Shutdown(context.Background()) })
	trip.runner = planning.AgentStageRunner{
		Now:            func() time.Time { return tripNow },
		ResolveProfile: trip.stages.ResolveProfile,
		Evidence:       planningRunEvidence(slog.New(slog.NewJSONHandler(&trip.logs, nil)), exporter.Tracer("planning"), nil),
	}
	return trip
}

// tripStore accounts for one run with the real allowance rules.
type tripStore struct {
	claim        planning.AgentClaim
	input        planning.AgentStageInput
	reservations []planning.AgentDispatchRequest
	settlements  []planning.AgentDispatchSettlement
	held         int
	events       int64
}

func (w *tripWorld) store(stage string, used int) *tripStore {
	return &tripStore{
		claim: planning.AgentClaim{RunID: "run-1", SessionID: "session-1", ActorID: tripAccount(0), Stage: stage,
			StageRevision: 1, ExpiresAt: tripNow.Add(time.Hour)},
		input: planning.AgentStageInput{
			Usage: planning.AgentUsage{ToolAttempts: used}, CheckedReleaseID: "release-1",
			CalendarPins:    []planning.AgentCalendarPin{{Year: 2026, ReleaseID: "calendar-1"}},
			ParticipantRefs: w.refs(), StartingPlaceID: "p9",
			Days: []planning.DayDocument{{Date: tripDate, OpensAtMinute: 8 * 60, ClosesAtMinute: 20 * 60}},
		},
	}
}

func (s *tripStore) Claim(context.Context, int, time.Duration) (planning.AgentClaim, bool, error) {
	return s.claim, true, nil
}

func (s *tripStore) BeginAgentStage(context.Context, planning.AgentClaim) error { return nil }

func (s *tripStore) LoadAgentStage(context.Context, planning.AgentClaim) (planning.AgentStageInput, error) {
	return s.input, nil
}

func (s *tripStore) CommitAgentStage(context.Context, planning.AgentClaim, *planning.AgentStageData, planning.AgentProgress) (planning.AgentUsage, error) {
	return s.input.Usage, nil
}

func (s *tripStore) ReserveDispatch(_ context.Context, _ planning.AgentClaim, request planning.AgentDispatchRequest) (planning.AgentDispatchReservation, error) {
	allowance, err := s.input.Usage.Allow(request.Operation, request.BatchSize)
	if err != nil {
		return planning.AgentDispatchReservation{}, err
	}
	s.reservations = append(s.reservations, request)
	s.input.Usage.ToolAttempts += allowance.ToolAttempts
	s.held = max(1, allowance.ToolAttempts)
	first := s.events + 1
	s.events += int64(s.held)
	return planning.AgentDispatchReservation{RunID: s.claim.RunID, FirstEventNo: first, AttemptCount: s.held,
		Deadline: tripNow.Add(request.Window)}, nil
}

func (s *tripStore) SettleDispatch(_ context.Context, _ planning.AgentClaim, _ planning.AgentDispatchReservation, settlement planning.AgentDispatchSettlement) error {
	if len(settlement.Outcomes) != s.held || len(settlement.Evidence) != s.held {
		return errors.New("a settlement does not cover its reservation")
	}
	s.settlements = append(s.settlements, settlement)
	return nil
}

// toolOutcomes are the settled outcomes of the tool attempts, in order.
func (s *tripStore) toolOutcomes() []planning.AgentAttemptOutcome {
	var outcomes []planning.AgentAttemptOutcome
	for _, settlement := range s.settlements {
		for i, evidence := range settlement.Evidence {
			if evidence.Tool != "" {
				outcomes = append(outcomes, settlement.Outcomes[i])
			}
		}
	}
	return outcomes
}

func (s *tripStore) reserved(operation planning.AgentOperation) int {
	return len(slices.DeleteFunc(slices.Clone(s.reservations), func(r planning.AgentDispatchRequest) bool {
		return r.Operation != operation
	}))
}

// stage runs body as the claimed stage of the store's run.
func (trip *roundTrip) stage(store *tripStore, body func(context.Context, planning.AgentStage)) {
	trip.t.Helper()
	runner := trip.runner
	// Admission records the version that the deployed stages resolve.
	store.claim.ProfileVersion = trip.stages.ProfileVersion
	runner.Store = store
	runner.Execute = func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
		body(ctx, stage)
		return planning.AgentStageOutput{Progress: planning.AgentProgress{Milestone: "finished", State: "failed", Outcome: "invalidModelOutput"}}, nil
	}
	if _, err := runner.RunOne(trip.t.Context(), 1, time.Minute); err != nil {
		trip.t.Fatalf("run the stage: %v", err)
	}
}

// converse is the loop a stage owner runs: a model turn, the tool round it asks
// for, and the next turn, until the model answers. Every attempt is reserved
// and reported through the runner.
func (trip *roundTrip) converse(ctx context.Context, stage planning.AgentStage, advertisesChecks bool) (planning.AgentModelTurn, error) {
	travelers, _ := json.Marshal(map[string][]string{"travelers": stage.Input.ParticipantRefs})
	request := planning.AgentModelRequest{
		Profile: stage.Profile, Stage: stage.Claim.Stage, AdvertisesChecks: advertisesChecks,
		Instructions: "Plan only from tool results.", Input: string(travelers),
	}
	for {
		var turn planning.AgentModelTurn
		err := stage.DispatchObserved(ctx, planning.AgentDispatchRequest{Operation: planning.AgentModelAttempt, Window: 30 * time.Second},
			func(ctx context.Context) ([]planning.AgentAttemptReport, error) {
				var err error
				turn, err = trip.client.Turn(ctx, request)
				report := planning.AgentAttemptReport{Outcome: planning.AgentAttemptSucceeded, Evidence: turn.Usage}
				if err != nil {
					report.Outcome = planning.AgentAttemptFailed
				}
				return []planning.AgentAttemptReport{report}, err
			})
		if err != nil || len(turn.Calls) == 0 {
			return turn, err
		}
		replies, err := trip.gateway.RunRound(ctx, stage, advertisesChecks, turn.Calls)
		if err != nil {
			return turn, err
		}
		request.Rounds = append(request.Rounds, planning.AgentModelRound{Turn: turn, Replies: replies})
	}
}
