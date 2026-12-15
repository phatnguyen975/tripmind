package evaluation_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const requestsFile = "requests.jsonl"

// Lines of the valid requests file.
const (
	individual = 0
	group      = 1
)

// lines returns the valid requests.
func (w *workspace) lines() []string {
	w.t.Helper()
	return strings.Split(strings.TrimSpace(string(w.read(requestsFile))), "\n")
}

// changeRequest rewrites one request of the valid file.
func (w *workspace) changeRequest(index int, change func(request map[string]any)) {
	w.t.Helper()
	lines := w.lines()
	var request map[string]any
	if err := json.Unmarshal([]byte(lines[index]), &request); err != nil {
		w.t.Fatal(err)
	}
	change(request)
	raw, err := json.Marshal(request)
	if err != nil {
		w.t.Fatal(err)
	}
	lines[index] = string(raw)
	w.write(requestsFile, strings.Join(lines, "\n")+"\n")
}

func inside(request map[string]any, key string) map[string]any { return request[key].(map[string]any) }

func member(request map[string]any, index int) map[string]any {
	return inside(request, "budget")["members"].([]any)[index].(map[string]any)
}

func TestLoadBatchReadsRequestsInOrder(t *testing.T) {
	requests := newWorkspace(t).accepted().Requests
	if len(requests) != 2 {
		t.Fatalf("got %d requests", len(requests))
	}
	day := func(d int) planning.LocalDate { return planning.NewLocalDate(2026, time.December, d) }
	amount := func(v planning.Vnd) *planning.Vnd { return &v }
	want := []evaluation.Request{
		{
			Line: 1, ID: "r01", AsOf: day(14), Dates: []planning.LocalDate{day(14)},
			FromMinute: 8 * 60, ToMinute: 18 * 60, StartingPoint: "p001",
			Budget: evaluation.Budget{Kind: evaluation.IndividualBudget, LimitVnd: 300000,
				Members: []evaluation.Member{{ID: evaluation.IndividualMemberID}}},
			Interests: map[string][]string{"me": {"history"}},
		},
		{
			Line: 2, ID: "r02", AsOf: day(14), Dates: []planning.LocalDate{day(20), day(21)},
			FromMinute: 17*60 + 30, ToMinute: 24 * 60, StartingPoint: "p002",
			Budget: evaluation.Budget{Kind: evaluation.GroupBudget, LimitVnd: 900000,
				Members: []evaluation.Member{{ID: "m1", CapVnd: amount(200000)}, {ID: "m2"}, {ID: "m3"}}},
			Interests: map[string][]string{"m1": {"food"}, "m2": {}, "m3": {"nature", "markets"}},
		},
	}
	if !reflect.DeepEqual(requests, want) {
		t.Errorf("requests = %+v", requests)
	}
}

// The scorer takes these forms, so the runner takes them too.
func TestLoadBatchAcceptsTheScorersForms(t *testing.T) {
	w := newWorkspace(t)
	lines := w.lines()
	lines[individual] = strings.Replace(lines[individual], `"amount":300000`, `"amount":3e5`, 1)
	w.write(requestsFile, "\ufeff"+lines[individual]+"\r\n\n   \n"+lines[group]+"\n\n")
	requests := w.accepted().Requests
	if len(requests) != 2 || requests[0].Budget.LimitVnd != 300000 || requests[1].Line != 4 {
		t.Errorf("requests = %+v", requests)
	}
}

func TestLoadBatchRejectsAnInvalidRequest(t *testing.T) {
	type request = map[string]any
	cases := map[string]struct {
		line   int
		rule   string
		change func(r request)
	}{
		"missing id":     {individual, `"id"`, func(r request) { delete(r, "id") }},
		"empty id":       {individual, `"id"`, func(r request) { r["id"] = "" }},
		"wrong case key": {individual, `"id"`, func(r request) { r["ID"] = r["id"]; delete(r, "id") }},
		"duplicate id":   {group, "unique", func(r request) { r["id"] = "r01" }},
		"asOf":           {individual, `"asOf"`, func(r request) { r["asOf"] = "2026-02-30" }},
		"no dates":       {individual, `"dates"`, func(r request) { r["dates"] = []any{} }},
		"bad date":       {individual, `"dates"`, func(r request) { r["dates"] = []any{"2026-13-01"} }},
		"repeated date":  {group, `"dates"`, func(r request) { r["dates"] = []any{"2026-12-20", "2026-12-20"} }},
		"date too early": {individual, "before", func(r request) { r["dates"] = []any{"2026-12-13"} }},
		"no hours":       {individual, `"hours"`, func(r request) { delete(r, "hours") }},
		"bad time":       {individual, `"hours"`, func(r request) { inside(r, "hours")["from"] = "8:00" }},
		"past 24:00":     {individual, `"hours"`, func(r request) { inside(r, "hours")["to"] = "25:00" }},
		"empty window":   {individual, `"hours"`, func(r request) { inside(r, "hours")["to"] = "08:00" }},
		"unknown start":  {individual, `"startingPoint"`, func(r request) { r["startingPoint"] = "p999" }},
		"no budget":      {individual, `"budget"`, func(r request) { delete(r, "budget") }},
		"budget kind":    {individual, `"budget.kind"`, func(r request) { inside(r, "budget")["kind"] = "family" }},
		"amount":         {individual, `"budget.amount"`, func(r request) { inside(r, "budget")["amount"] = 1.5 }},
		"huge amount":    {individual, `"budget.amount"`, func(r request) { inside(r, "budget")["amount"] = 1e16 }},
		"total":          {group, `"budget.total"`, func(r request) { inside(r, "budget")["total"] = -1 }},
		"no members":     {group, `"budget.members"`, func(r request) { inside(r, "budget")["members"] = []any{} }},
		"member id":      {group, `"budget.members"`, func(r request) { delete(member(r, 1), "id") }},
		"member twice":   {group, "unique", func(r request) { member(r, 1)["id"] = "m1" }},
		"member cap":     {group, `"cap"`, func(r request) { member(r, 0)["cap"] = "200000" }},
		"no interests":   {individual, `"interests"`, func(r request) { delete(r, "interests") }},
		"me missing":     {individual, "me", func(r request) { r["interests"] = map[string]any{} }},
		"member missing": {group, "member 3", func(r request) { delete(inside(r, "interests"), "m3") }},
		"not strings":    {group, "member 1", func(r request) { inside(r, "interests")["m1"] = []any{1} }},
		"empty interest": {group, "member 1", func(r request) { inside(r, "interests")["m1"] = []any{""} }},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			w.changeRequest(tc.line, tc.change)
			find(t, w.rejected(), requestsFile, tc.line+1, tc.rule)
		})
	}
}

func TestLoadBatchRejectsLinesThatAreNotRequests(t *testing.T) {
	for name, line := range map[string]string{
		"not JSON":       `{"id": `,
		"two values":     `{} {}`,
		"not an object":  `["r03"]`,
		"a null request": `null`,
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			w.write(requestsFile, strings.Join(w.lines(), "\n")+"\n"+line+"\n")
			find(t, w.rejected(), requestsFile, 3, "JSON object")
		})
	}
}

func TestLoadBatchRequiresARequest(t *testing.T) {
	for name, damage := range map[string]func(w *workspace){
		"empty":   func(w *workspace) { w.write(requestsFile, "\n  \n") },
		"missing": func(w *workspace) { w.remove(requestsFile) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkspace(t)
			damage(w)
			find(t, w.rejected(), requestsFile, 0)
		})
	}
}

func TestLoadBatchReportsEveryViolation(t *testing.T) {
	w := newWorkspace(t)
	w.changeRequest(individual, func(r map[string]any) { r["asOf"] = "today"; delete(r, "budget") })
	w.changeRequest(group, func(r map[string]any) { r["startingPoint"] = "p999" })
	w.edit("data/places.json", func(d any) { record(d, 0)["price_level"] = 9 })
	violations := w.rejected()
	find(t, violations, requestsFile, 1, `"asOf"`)
	find(t, violations, requestsFile, 1, `"budget"`)
	find(t, violations, requestsFile, 2, `"startingPoint"`)
	find(t, violations, "places.json", 0, "price_level")
}
