//go:build integration

package planningintegration

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// newPublishableDraft is Linh's group Agent Mode draft of a confirmed run, with
// two of the add-on for Linh and three for Minh. An is a member of the group who
// does not take part, and Bao belongs to no group.
func newPublishableDraft(t *testing.T, configure ...func(*serverConfig)) proposalRead {
	t.Helper()
	p, _ := newConfirmedRun(t, configure...)
	p.publishRelease(sellingRelease("hcm-r2", nil))
	p.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES
		($1, 'an@example.test', 'An', 'member', 'active', 'hash', now()),
		($2, 'bao@example.test', 'Bao', 'member', 'active', 'hash', now())`, anID, baoID)
	p.exec(`INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES ($1, $2, '2026-12-01 12:00:00+00')`, groupID, anID)
	persistAgentDraft(p, twoStopDraft(p.runID, 2, 3))
	return p
}

// publishedOptions are the options of newPublishableDraft as a schedule shows
// them: the traveler, the option, its units and its accepted price.
var publishedOptions = []string{
	"Linh p001-m1 x1 70000", "Linh p001-m2 x2 15000", "Linh p015-m1 x1 0",
	"Minh p001-m1 x1 70000", "Minh p001-m2 x3 15000", "Minh p015-m1 x1 0",
}

func scheduleOptions(t *testing.T, body map[string]any) []string {
	t.Helper()
	names := map[string]string{linhID: "Linh", minhID: "Minh"}
	var shown []string
	for _, day := range body["itinerary"].([]any) {
		for _, stop := range day.(map[string]any)["stops"].([]any) {
			for _, selection := range stop.(map[string]any)["selections"].([]any) {
				chosen := selection.(map[string]any)
				for _, option := range chosen["options"].([]any) {
					fields := option.(map[string]any)
					shown = append(shown, fmt.Sprintf("%s %s x%v %v",
						names[chosen["participantId"].(string)], fields["optionId"], fields["quantity"], fields["priceVnd"]))
				}
			}
		}
	}
	slices.Sort(shown)
	return shown
}

// requirePublished checks the mode and the options of a schedule response.
func requirePublished(t *testing.T, what string, response *httptest.ResponseRecorder) {
	t.Helper()
	body := decode(t, response)
	if body["mode"] != "agent" {
		t.Errorf("%s mode = %v, want agent", what, body["mode"])
	}
	if got := scheduleOptions(t, body); !reflect.DeepEqual(got, publishedOptions) {
		t.Errorf("%s options = %v, want %v", what, got, publishedOptions)
	}
}

// FEAT-006-T05.7-AC-01: two identical Saves that both pass the replay check
// commit one schedule, and both answers show it.
func TestAgentPublishCommitsOneScheduleForConcurrentSaves(t *testing.T) {
	probe := &saveProbe{}
	p := newPublishableDraft(t, func(config *serverConfig) { config.hook = probe.hook })
	review := p.review(t, readOne)
	probe.hold(postgres.SavePointAfterReplayCheck, 2)

	responses := concurrently(2, func(int) *httptest.ResponseRecorder { return p.save(t, linhID, saveKey, review.body()) })

	if got := statusesOf(responses); !reflect.DeepEqual(got, []int{http.StatusOK, http.StatusCreated}) {
		t.Fatalf("statuses = %v (%s | %s), want one 200 and one 201", got, responses[0].Body.String(), responses[1].Body.String())
	}
	for _, response := range responses {
		p.documentedAs(t, schedulesItem, "post", strconv.Itoa(response.Code), response)
		requirePublished(t, strconv.Itoa(response.Code), response)
	}
	if decode(t, responses[0])["scheduleId"] != decode(t, responses[1])["scheduleId"] {
		t.Errorf("the two answers name different schedules")
	}
	if got := p.scalar(`SELECT concat_ws(' ', (SELECT count(*) FROM schedules),
		(SELECT count(*) FROM planning_events WHERE session_id = $1 AND kind = 'save_accepted'))`, readOne); got != "1 1" {
		t.Errorf("schedules and save_accepted events = %s, want 1 1", got)
	}
}

// FEAT-006-T05.7-AC-02: the draft is private until Save, the schedule is then
// readable by the members of the group, and no schedule response names the run.
func TestAgentPublishIsPrivateUntilSave(t *testing.T) {
	p := newPublishableDraft(t)
	if got := p.scalar(`SELECT draft_run_id::text FROM planning_sessions WHERE id = $1`, readOne); got != p.runID {
		t.Fatalf("draft run = %s, want %s", got, p.runID)
	}
	private := func(account string) {
		t.Helper()
		for _, path := range []string{"", "/evaluation"} {
			got := p.send(t, http.MethodGet, "/planning-sessions/"+readOne+path, account)
			unknown := p.send(t, http.MethodGet, "/planning-sessions/"+unknownID+path, account)
			if got.Code != http.StatusNotFound ||
				strings.ReplaceAll(got.Body.String(), readOne, "") != strings.ReplaceAll(unknown.Body.String(), unknownID, "") {
				t.Errorf("%s of the draft = %d %s, want the answer of an unknown session", path, got.Code, got.Body.String())
			}
		}
	}
	for _, account := range []string{minhID, anID, baoID} {
		private(account)
		listed, page := p.listAs(t, account, "")
		p.documentedAs(t, scheduleListItem, "get", "200", listed)
		if len(page.ids) != 0 {
			t.Errorf("before Save %s lists %v", account, page.ids)
		}
	}

	review := p.review(t, readOne)
	saved := p.save(t, linhID, saveKey, review.body())
	p.documentedAs(t, schedulesItem, "post", "201", saved)
	replayed := p.save(t, linhID, saveKey, review.body())
	p.documentedAs(t, schedulesItem, "post", "200", replayed)
	id := decode(t, saved)["scheduleId"].(string)
	if got := p.scalar(`SELECT originating_run_id::text FROM schedule_revisions`); got != p.runID {
		t.Fatalf("originating run = %s, want %s", got, p.runID)
	}

	responses := map[string]*httptest.ResponseRecorder{"the Save": saved, "the replay": replayed}
	for name, account := range map[string]string{"Linh": linhID, "Minh": minhID, "An": anID} {
		view := p.viewIn(t, account, id, "en")
		p.documentedAs(t, scheduleItem, "get", "200", view)
		listed, page := p.listAs(t, account, "")
		p.documentedAs(t, scheduleListItem, "get", "200", listed)
		if !reflect.DeepEqual(page.ids, []string{id}) || page.body["items"].([]any)[0].(map[string]any)["mode"] != "agent" {
			t.Errorf("%s lists %s, want the agent schedule %s", name, listed.Body.String(), id)
		}
		responses[name+"'s view"], responses[name+"'s list"] = view, listed
	}
	for what, response := range responses {
		if strings.Contains(response.Body.String(), p.runID) {
			t.Errorf("%s names the run: %s", what, response.Body.String())
		}
	}
	p.documentedAs(t, scheduleItem, "get", "404", p.viewIn(t, baoID, id, "en"))
	listed, page := p.listAs(t, baoID, "")
	p.documentedAs(t, scheduleListItem, "get", "200", listed)
	if len(page.ids) != 0 {
		t.Errorf("Bao lists %v", page.ids)
	}
	private(minhID)
}

// FEAT-006-T05.7-AC-03: the view shows each option's units with the accepted
// release's price, and its status follows the group's current limits.
func TestAgentPublishViewShowsQuantitiesAndCurrentStatus(t *testing.T) {
	p := newPublishableDraft(t)
	saved := p.save(t, linhID, saveKey, p.review(t, readOne).body())
	p.documentedAs(t, schedulesItem, "post", "201", saved)
	requirePublished(t, "the Save", saved)
	id := decode(t, saved)["scheduleId"].(string)
	p.publishRelease(sellingRelease("hcm-r3", func(r *dataimport.Checked) {
		for i := range r.Options {
			if r.Options[i].ID == "p001-m2" {
				*r.Options[i].Price = 20_000
			}
		}
	}))
	view := func(account string, status map[string]any) {
		t.Helper()
		response := p.viewIn(t, account, id, "en")
		p.documentedAs(t, scheduleItem, "get", "200", response)
		requirePublished(t, "the view", response)
		if got := statusOf(t, decode(t, response)); !reflect.DeepEqual(got, status) {
			t.Errorf("budgetStatus = %v, want %v", got, status)
		}
	}
	for _, account := range []string{linhID, anID} {
		view(account, wantStatus("withinLimits", 3_000_000, []any{}, []any{}))
	}

	// The estimates are 100,000 and 115,000 VND.
	p.setGroupBudget(t, linhID, 200_000)
	p.setMyCap(t, minhID, 110_000)

	view(anID, wantStatus("overBudget", 200_000, []any{"groupBudget", "applicableCap"}, []any{minhID}))
}

// FEAT-006-T05.7-AC-04: a Manual Mode schedule shows no quantity anywhere.
func TestAgentPublishLeavesManualReadsWithoutQuantities(t *testing.T) {
	s := newGroupViewServer(t)
	id, saved := s.savedGroupSchedule(t, linhID, minhID)
	view := s.viewIn(t, anID, id, "en")
	s.documentedAs(t, scheduleItem, "get", "200", view)
	listed, _ := s.listAs(t, anID, "")
	s.documentedAs(t, scheduleListItem, "get", "200", listed)

	for what, body := range map[string]string{"the Save": fmt.Sprint(saved), "the view": view.Body.String(), "the list": listed.Body.String()} {
		if strings.Contains(body, "quantity") || !strings.Contains(body, "manual") {
			t.Errorf("%s = %s, want a Manual Mode schedule without quantities", what, body)
		}
	}
}

// FEAT-006-T05.7-AC-04: a schedule stored before the quantity column shows none.
func TestAgentPublishLeavesEarlierSchedulesWithoutQuantities(t *testing.T) {
	s := newStoreAt(t, quantityVersion-1)
	s.seedGroup(3_000_000)
	s.publishRelease(release1())
	s.publishCalendars()
	s.fullGraph()
	if _, err := s.migrations.Up(s.ctx); err != nil {
		t.Fatal(err)
	}
	saves := planning.Saves{
		Store:    postgres.PlanningSchedules{Pool: s.pool},
		Releases: places.PlanningFacts{Store: postgres.PlaceCatalog{Pool: s.pool}},
	}

	got, err := saves.View(s.ctx, planning.Actor{AccountID: linhID, Role: "member", Status: "active"}, scheduleOne, planning.English)
	if err != nil {
		t.Fatal(err)
	}

	options := got.Itinerary[0].Stops[0].Selections[0].Options
	if got.Mode != "manual" || len(options) != 1 || options[0].ID != "p001-m1" || options[0].Quantity != 0 {
		t.Errorf("mode %s, options %+v; want manual and p001-m1 without a quantity", got.Mode, options)
	}
}
