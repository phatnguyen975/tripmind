package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestPlanningProviderDiagnosticsRequireDebugMode(t *testing.T) {
	const sentinel = "private-provider-body"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, sentinel, http.StatusBadGateway)
	}))
	defer provider.Close()
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	for _, mode := range []string{"release", "debug"} {
		t.Run(mode, func(t *testing.T) {
			var log bytes.Buffer
			slog.SetDefault(slog.New(slog.NewJSONHandler(&log, nil)))
			get := config.Settings(func(name string) string {
				return map[string]string{
					"GIN_MODE": mode, "AGENT_MODEL_ENDPOINT": provider.URL + "/v1/chat/completions",
					"AGENT_MODEL_ID": "fake-model", "AGENT_MODEL_API_KEY": "fake-key",
					"AGENT_MODEL_PROFILE_VERSION": "fake-profile",
				}[name]
			})
			settings, err := get.AgentModel()
			if err != nil {
				t.Fatal(err)
			}
			client, stages, err := PlanningAgentModel(settings, planning.AgentProposalPromptRevision)
			if err != nil {
				t.Fatal(err)
			}
			catalog, calendars := tripCandidates{}, newTripWorld(2)
			profile := func(context.Context, planning.AgentToolScope, json.RawMessage) (json.RawMessage, planning.AgentToolRejection, error) {
				return json.RawMessage(`{"profiles":[{"member":"m1","interests":["coffee"],"visitedPlaceIds":[]},{"member":"m2","interests":["coffee"],"visitedPlaceIds":[]}]}`), "", nil
			}
			ports := planning.AgentStagePorts{
				Model: client, Catalog: catalog, Profile: profile,
				Places: planning.AgentPlaces{Catalog: catalog, Calendars: calendars},
				Now:    func() time.Time { return tripNow },
			}
			if mode == "debug" {
				ports.Debug = slog.Default()
			}
			composed := planning.NewAgentPlanningStages(ports)
			store := &committedTripStore{tripStore: newTripWorld(2).store("proposal", 0)}
			store.claim.ProfileVersion = stages.ProfileVersion
			runner := planning.AgentStageRunner{
				Store: store, Now: func() time.Time { return tripNow },
				ResolveProfile: stages.ResolveProfile, Execute: composed.Execute,
			}
			if _, err := runner.RunOne(t.Context(), 1, time.Minute); err != nil {
				t.Fatal(err)
			}
			if store.progress.Outcome != "providerUnavailable" {
				t.Fatalf("outcome = %+v", store.progress)
			}
			if strings.Contains(log.String(), `"http_status":502`) != (mode == "debug") ||
				strings.Contains(log.String(), sentinel) || strings.Contains(log.String(), "fake-key") {
				t.Fatal("diagnostic content did not match the configured mode")
			}
		})
	}
}

// tripCandidates is a release with ten eligible places, open all day with one
// priced option. tripWorld's own release has a single place to sell.
type tripCandidates struct{}

func (tripCandidates) Places(context.Context, string) ([]planning.AgentPlace, error) {
	var week [7][]places.Period
	for day := range week {
		week[day] = []places.Period{{OpensAt: 6 * 60, ClosesAt: 22 * 60}}
	}
	release := make([]planning.AgentPlace, 10)
	for i := range release {
		id := fmt.Sprintf("p%d", i+1)
		release[i] = planning.AgentPlace{
			Facts: places.PlanningPlace{ID: id, NameVI: "Quan " + id, WeeklyHours: week},
			Type:  "cafe", District: "d1", Description: quietPlaceText, PriceLevel: 1,
			Options: []places.PlanningOption{{
				ID: id + "-t", PlaceID: id, Name: "Tea", PriceVND: tripPrice,
				VisitChargeRelation: places.CoversVisit,
			}},
		}
	}
	return release, nil
}

func (tripCandidates) TravelMinutes(context.Context, string, []string) (map[planning.Leg]int, error) {
	return nil, nil
}

type committedTripStore struct {
	*tripStore
	data     *planning.AgentStageData
	progress planning.AgentProgress
}

func (s *committedTripStore) CommitAgentStage(_ context.Context, _ planning.AgentClaim, data *planning.AgentStageData, progress planning.AgentProgress) (planning.AgentUsage, error) {
	s.data, s.progress = data, progress
	return planning.AgentUsage{}, nil
}

// tripProposal scores each of the ten places once for each traveler.
func tripProposal() string {
	var candidates []map[string]any
	var ids []string
	for i := range 10 {
		id := fmt.Sprintf("p%d", i+1)
		ids = append(ids, id)
		var scores []map[string]any
		for _, ref := range []string{"m1", "m2"} {
			scores = append(scores, map[string]any{
				"member": ref, "score": 8,
				"rationale": "It opens at 6:00 and tea costs 40,000 VND.",
			})
		}
		candidates = append(candidates, map[string]any{"place": id, "scores": scores})
	}
	// Maps of strings and numbers always marshal.
	body, _ := json.Marshal(map[string]any{
		"candidates": candidates,
		"dayFrame":   []any{map[string]any{"date": tripDate, "period": "morning", "placeIds": ids}},
	})
	return string(body)
}

func TestProposalStageRunsThroughTheModelAdapterAndGateway(t *testing.T) {
	trip := newRoundTrip(t, newTripWorld(2))
	evidence := planning.AgentPlaces{Catalog: tripCandidates{}, Calendars: trip.world}
	trip.gateway.Handlers["search_places"] = evidence.SearchPlaces
	trip.gateway.Handlers["get_menu"] = evidence.Menu
	trip.script = []string{textTurn(tripProposal())}
	store := &committedTripStore{tripStore: trip.world.store("proposal", 0)}
	store.input.Language = planning.English
	store.claim.ProfileVersion = trip.stages.ProfileVersion
	runner := trip.runner
	runner.Store = store
	runner.Execute = planning.AgentProposalStage{
		Model: trip.client, Tools: trip.gateway, Catalog: tripCandidates{}, Calendars: trip.world,
		ModelWindow: 30 * time.Second, Now: runner.Now,
	}.Execute

	if _, err := runner.RunOne(t.Context(), 1, time.Minute); err != nil {
		t.Fatal(err)
	}
	if store.progress.State != "awaiting_confirmation" || store.data == nil || store.data.Proposal == nil ||
		store.data.Proposal.Kind != planning.AgentProposalComplete || len(store.data.CheckedPlaceIDs) != 10 {
		t.Fatalf("outcome = %+v with %+v", store.progress, store.data)
	}
	if len(trip.requests) != 1 {
		t.Fatalf("provider requests = %d, want 1", len(trip.requests))
	}
	var first struct {
		Tools []struct {
			Function struct{ Name string }
		}
	}
	if err := json.Unmarshal(trip.requests[0].body, &first); err != nil {
		t.Fatal(err)
	}
	var tools []string
	for _, tool := range first.Tools {
		tools = append(tools, tool.Function.Name)
	}
	if len(tools) != 0 {
		t.Errorf("declared tools = %v", tools)
	}
	refs, _ := trip.requests[0].results(t)
	if !slices.Equal(refs, []string{"proposal-profile", "proposal-search", "proposal-menu"}) {
		t.Errorf("tool replies = %v", refs)
	}
	prompt := trip.requests[0].messages(t)
	if len(prompt) <= 2 || !strings.Contains(string(prompt[1].Content), tripDate) ||
		!strings.Contains(string(prompt[1].Content), "m2") {
		t.Errorf("prompt = %+v", prompt)
	}
	for _, secret := range trip.world.secrets() {
		for i, request := range trip.requests {
			if strings.Contains(string(request.body), secret) {
				t.Errorf("request %d holds %q", i, secret)
			}
		}
		if strings.Contains(trip.logs.String(), secret) {
			t.Errorf("logs hold %q", secret)
		}
	}
}

// The profile of a run records the prompt revision the stage sends.
func TestProposalPromptRevisionIsRecordedInTheProfile(t *testing.T) {
	values := map[string]string{
		"AGENT_MODEL_PROFILE_VERSION": "bundle-1", "AGENT_MODEL_ENDPOINT": "https://model.invalid/chat/completions",
		"AGENT_MODEL_ID": "fake-model", "AGENT_MODEL_API_KEY": tripKey,
	}
	settings, err := config.Settings(func(name string) string { return values[name] }).AgentModel()
	if err != nil {
		t.Fatal(err)
	}
	_, stages, err := PlanningAgentModel(settings, planning.AgentProposalPromptRevision)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := stages.ResolveProfile(t.Context(), stages.ProfileVersion)
	if err != nil || profile.PromptRevision != "proposal-22" {
		t.Errorf("profile = %+v, %v", profile, err)
	}
}

// FEAT-006-T13.5-AC-01: the JSON object request is pinned under new prompt
// revisions, so a run admitted under the schema-constrained bundle cannot
// resolve its profile on this server.
func TestTheJSONObjectRequestPinsANewProfileVersion(t *testing.T) {
	settings, err := settingsOf(modelValues).AgentModel()
	if err != nil {
		t.Fatal(err)
	}
	_, earlier, err := PlanningAgentModel(settings, "proposal-1+generation-2")
	if err != nil {
		t.Fatal(err)
	}
	_, current, err := PlanningAgentModel(settings, planning.AgentPromptRevision)
	if err != nil {
		t.Fatal(err)
	}
	if planning.AgentPromptRevision != "proposal-22+generation-14" || current.ProfileVersion == earlier.ProfileVersion {
		t.Fatalf("revision %q pins %q, the earlier bundle %q", planning.AgentPromptRevision, current.ProfileVersion, earlier.ProfileVersion)
	}
	if _, err := current.ResolveProfile(t.Context(), earlier.ProfileVersion); !errors.Is(err, planning.ErrAgentProfileUnavailable) {
		t.Errorf("the earlier bundle resolves: %v", err)
	}
}

// FEAT-006-T13.6-AC-01: the limited-search instructions are pinned under a new
// proposal revision, so a run admitted before them cannot resolve its profile.
func TestTheLimitedSearchPromptPinsANewProfileVersion(t *testing.T) {
	settings, err := settingsOf(modelValues).AgentModel()
	if err != nil {
		t.Fatal(err)
	}
	_, earlier, err := PlanningAgentModel(settings, "proposal-2+generation-3")
	if err != nil {
		t.Fatal(err)
	}
	_, current, err := PlanningAgentModel(settings, planning.AgentPromptRevision)
	if err != nil {
		t.Fatal(err)
	}
	if planning.AgentPromptRevision != "proposal-22+generation-14" || current.ProfileVersion == earlier.ProfileVersion {
		t.Fatalf("revision %q pins %q, the earlier bundle %q", planning.AgentPromptRevision, current.ProfileVersion, earlier.ProfileVersion)
	}
	if _, err := current.ResolveProfile(t.Context(), earlier.ProfileVersion); !errors.Is(err, planning.ErrAgentProfileUnavailable) {
		t.Errorf("the earlier bundle resolves: %v", err)
	}
}
