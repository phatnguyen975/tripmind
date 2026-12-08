package planning

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

const (
	listGroupA = "00000000-0000-0000-0000-0000000000c1"
	listGroupB = "00000000-0000-0000-0000-0000000000c2"
	listGroupC = "00000000-0000-0000-0000-0000000000c3"
)

var listSavedAt = time.Date(2026, time.December, 7, 3, 10, 0, 0, time.UTC)

// listSources are the doubles behind one List: the store, the member groups,
// the group-name read and the limits read. Each records what it was asked.
type listSources struct {
	rows      []ScheduleListRow
	storeErr  error
	requests  []ScheduleListRequest
	memberIDs []string
	memberErr error
	memberN   int
	// nameRefused and limitsRefused name the groups each read refuses.
	nameRefused   map[string]error
	limitsRefused map[string]error
	names         []string
	limits        []string
	budgets       map[string]int64
}

type listStoreStub struct {
	ScheduleStore
	sources *listSources
}

func (s listStoreStub) ListSchedules(_ context.Context, request ScheduleListRequest) ([]ScheduleListRow, error) {
	s.sources.requests = append(s.sources.requests, request)
	return s.sources.rows, s.sources.storeErr
}

type listMemberGroupsStub struct{ sources *listSources }

func (m listMemberGroupsStub) EligibleGroupIDs(context.Context, Actor) ([]string, error) {
	m.sources.memberN++
	return m.sources.memberIDs, m.sources.memberErr
}

type listChoicesStub struct{ sources *listSources }

func (c listChoicesStub) Read(_ context.Context, _ Actor, groupID string) (GroupChoices, error) {
	c.sources.names = append(c.sources.names, groupID)
	if err := c.sources.nameRefused[groupID]; err != nil {
		return GroupChoices{}, err
	}
	return GroupChoices{GroupID: groupID, Name: "Group " + groupID[len(groupID)-1:]}, nil
}

type listLimitsStub struct{ sources *listSources }

func (l listLimitsStub) Read(_ context.Context, _ Actor, groupID string) (GroupInputs, error) {
	l.sources.limits = append(l.sources.limits, groupID)
	if err := l.sources.limitsRefused[groupID]; err != nil {
		return GroupInputs{}, err
	}
	budget := int64(3_000_000)
	if b, ok := l.sources.budgets[groupID]; ok {
		budget = b
	}
	return GroupInputs{GroupBudgetVnd: &budget, Members: []GroupMember{{AccountID: viewCreatorID, Eligible: true}, {AccountID: viewOtherID, Eligible: true}}}, nil
}

func (l *listSources) saves() Saves {
	return Saves{
		Store: listStoreStub{sources: l}, MemberGroups: listMemberGroupsStub{sources: l}, Choices: listChoicesStub{sources: l},
		Evaluator: Evaluator{Groups: listLimitsStub{sources: l}},
	}
}

func individualRow(id string, saved time.Time) ScheduleListRow {
	return ScheduleListRow{
		ID: id, Mode: "manual", SavedAt: saved, CreatorDisplayName: "Linh", StartDate: "2026-12-12", EndDate: "2026-12-13",
		Participants: []StoredParticipant{{AccountID: viewCreatorID, DisplayName: "Linh", EstimateVnd: 90_000}},
	}
}

func groupRow(id, group string, saved time.Time) ScheduleListRow {
	row := individualRow(id, saved)
	row.GroupID, row.CreatorDisplayName = &group, "Minh"
	row.Participants = []StoredParticipant{
		{AccountID: viewCreatorID, DisplayName: "Linh", EstimateVnd: 900_000},
		{AccountID: viewOtherID, DisplayName: "Minh", EstimateVnd: 900_000},
	}
	return row
}

// firstRequest returns the one request the store received, and fails the test
// when it received none.
func firstRequest(t *testing.T, sources *listSources) ScheduleListRequest {
	t.Helper()
	if len(sources.requests) == 0 {
		t.Fatal("the store was never asked for a page")
	}
	return sources.requests[0]
}

func listID(n int) string {
	return "6a1f0c52-8d3b-4e7a-9c14-2b5d7e9f3a" + string(rune('0'+n/10)) + string(rune('0'+n%10))
}

func TestListDeniesAnActorWhoIsNotEligibleBeforeAnyRead(t *testing.T) {
	for _, actor := range []Actor{
		{},
		{AccountID: viewCreatorID, Role: "member", Status: "suspended"},
		{AccountID: viewCreatorID, Role: "business", Status: "active"},
		{AccountID: viewCreatorID, Role: "admin", Status: "active"},
	} {
		sources := &listSources{}
		page, err := sources.saves().List(context.Background(), actor, ScheduleListQuery{})
		if !errors.Is(err, ErrAccessDenied) || len(page.Items) != 0 || len(sources.requests) != 0 || sources.memberN != 0 {
			t.Errorf("%+v: (%+v, %v), reads %d and %d; want ErrAccessDenied and no read", actor, page, err, len(sources.requests), sources.memberN)
		}
	}
}

// The store is asked for one row more than a page holds, with the groups the
// actor belongs to, and the page keeps the order the store returned.
func TestListAsksForOneRowMoreAndKeepsTheStoreOrder(t *testing.T) {
	sources := &listSources{memberIDs: []string{listGroupA}, rows: []ScheduleListRow{
		individualRow(listID(1), listSavedAt.Add(3*time.Minute)),
		groupRow(listID(2), listGroupA, listSavedAt.Add(2*time.Minute)),
		individualRow(listID(3), listSavedAt.Add(time.Minute)),
	}}

	page, err := sources.saves().List(context.Background(), viewActor(viewCreatorID), ScheduleListQuery{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	want := ScheduleListRequest{AccountID: viewCreatorID, GroupIDs: []string{listGroupA}, IncludeIndividual: true, Limit: 3}
	if len(sources.requests) != 1 || !sameRequest(sources.requests[0], want) {
		t.Fatalf("store requests = %+v, want one request %+v", sources.requests, want)
	}
	if len(page.Items) != 2 || page.Items[0].ID != listID(1) || page.Items[1].ID != listID(2) {
		t.Fatalf("items = %+v, want the first two rows in order", page.Items)
	}
	position, err := DecodeListCursor(page.NextCursor)
	if err != nil || position.ID != listID(2) || !position.UpdatedAt.Equal(listSavedAt.Add(2*time.Minute)) {
		t.Fatalf("cursor = %q (%+v, %v), want the position of the last item on the page", page.NextCursor, position, err)
	}
}

func sameRequest(a, b ScheduleListRequest) bool {
	return a.AccountID == b.AccountID && slices.Equal(a.GroupIDs, b.GroupIDs) && a.IncludeIndividual == b.IncludeIndividual &&
		a.Limit == b.Limit && (a.After == nil) == (b.After == nil)
}

func TestListUsesTheDefaultLimitAndEndsWithoutACursor(t *testing.T) {
	sources := &listSources{memberIDs: []string{}, rows: []ScheduleListRow{individualRow(listID(1), listSavedAt)}}

	page, err := sources.saves().List(context.Background(), viewActor(viewCreatorID), ScheduleListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if firstRequest(t, sources).Limit != DefaultListLimit+1 || len(page.Items) != 1 || page.NextCursor != "" {
		t.Fatalf("limit %d, items %d, cursor %q; want %d, 1 and no cursor", firstRequest(t, sources).Limit, len(page.Items), page.NextCursor, DefaultListLimit+1)
	}
	got := page.Items[0]
	if got.Scope != IndividualTrip || got.Group != nil || got.BudgetStatus != nil || got.CreatorDisplayName != "Linh" ||
		got.StartDate.String() != "2026-12-12" || got.EndDate.String() != "2026-12-13" || !got.SavedAt.Equal(listSavedAt) || got.Mode != "manual" {
		t.Fatalf("item = %+v, want an individual summary without a group or a status", got)
	}
	if len(sources.names) != 0 || len(sources.limits) != 0 {
		t.Fatalf("group reads = %v and %v, want none for individual schedules", sources.names, sources.limits)
	}
}

func TestListPassesTheCursorPositionToTheStore(t *testing.T) {
	sources := &listSources{memberIDs: []string{}}
	after := &ListPosition{UpdatedAt: listSavedAt, ID: listID(7)}

	if _, err := sources.saves().List(context.Background(), viewActor(viewCreatorID), ScheduleListQuery{Limit: 5, After: after}); err != nil {
		t.Fatal(err)
	}
	if got := firstRequest(t, sources).After; got == nil || *got != *after {
		t.Fatalf("after = %+v, want %+v", got, after)
	}
}

// A filter on a group the actor belongs to reads only that group's schedules; a
// filter on any other group, existing or not, is an empty page without a read.
func TestListFiltersByAGroupTheActorBelongsToAndHidesOthers(t *testing.T) {
	sources := &listSources{memberIDs: []string{listGroupA, listGroupB}, rows: []ScheduleListRow{groupRow(listID(1), listGroupB, listSavedAt)}}
	page, err := sources.saves().List(context.Background(), viewActor(viewCreatorID), ScheduleListQuery{GroupID: listGroupB})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("List = (%+v, %v), want the group's schedule", page, err)
	}
	if want := (ScheduleListRequest{AccountID: viewCreatorID, GroupIDs: []string{listGroupB}, IncludeIndividual: false, Limit: DefaultListLimit + 1}); !sameRequest(firstRequest(t, sources), want) {
		t.Fatalf("store request = %+v, want %+v", firstRequest(t, sources), want)
	}

	other := &listSources{memberIDs: []string{listGroupA}, rows: []ScheduleListRow{groupRow(listID(1), listGroupC, listSavedAt)}}
	page, err = other.saves().List(context.Background(), viewActor(viewCreatorID), ScheduleListQuery{GroupID: listGroupC})
	if err != nil || page.Items == nil || len(page.Items) != 0 || page.NextCursor != "" || len(other.requests) != 0 || len(other.names) != 0 {
		t.Fatalf("List = (%+v, %v), store requests %d; want an empty non-nil page and no store read", page, err, len(other.requests))
	}
}

// FEAT-004-T06.4-AC-07: a page of three schedules of one group and one of
// another reads each group once, and a group the requester is refused is left
// out while the other entries stay.
func TestListReadsEachGroupOncePerPageAndLeavesOutARefusedGroup(t *testing.T) {
	rows := []ScheduleListRow{
		groupRow(listID(1), listGroupA, listSavedAt.Add(4*time.Minute)),
		groupRow(listID(2), listGroupB, listSavedAt.Add(3*time.Minute)),
		groupRow(listID(3), listGroupA, listSavedAt.Add(2*time.Minute)),
		groupRow(listID(4), listGroupA, listSavedAt.Add(time.Minute)),
	}
	sources := &listSources{memberIDs: []string{listGroupA, listGroupB}, rows: rows}

	page, err := sources.saves().List(context.Background(), viewActor(viewCreatorID), ScheduleListQuery{})
	if err != nil || len(page.Items) != 4 {
		t.Fatalf("List = (%d items, %v), want all four", len(page.Items), err)
	}
	slices.Sort(sources.names)
	slices.Sort(sources.limits)
	if !slices.Equal(sources.names, []string{listGroupA, listGroupB}) || !slices.Equal(sources.limits, []string{listGroupA, listGroupB}) || sources.memberN != 1 {
		t.Fatalf("name reads %v, limits reads %v, member reads %d; want one of each per group", sources.names, sources.limits, sources.memberN)
	}
	if got := page.Items[0].Group; got == nil || *got != (StartedGroup{ID: listGroupA, Name: "Group 1"}) || page.Items[0].BudgetStatus == nil {
		t.Fatalf("first item group %+v, status %+v; want group A with a status", got, page.Items[0].BudgetStatus)
	}

	refused := &listSources{memberIDs: []string{listGroupA, listGroupB}, rows: rows, nameRefused: map[string]error{listGroupB: ErrGroupNotFound}}
	page, err = refused.saves().List(context.Background(), viewActor(viewCreatorID), ScheduleListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, item := range page.Items {
		ids = append(ids, item.ID)
	}
	if !slices.Equal(ids, []string{listID(1), listID(3), listID(4)}) {
		t.Fatalf("items = %v, want group A's three and none of group B's", ids)
	}
	if n := countOf(refused.names, listGroupB); n != 1 {
		t.Fatalf("group B name reads = %d, want 1", n)
	}
}

func countOf(items []string, want string) int {
	n := 0
	for _, item := range items {
		if item == want {
			n++
		}
	}
	return n
}

// Dropping a refused group's entries does not move the cursor: it names the
// last schedule the store returned, so the next page neither repeats nor skips.
func TestListKeepsTheCursorOfTheStoredPageWhenAGroupIsLeftOut(t *testing.T) {
	rows := []ScheduleListRow{
		groupRow(listID(1), listGroupA, listSavedAt.Add(3*time.Minute)),
		groupRow(listID(2), listGroupB, listSavedAt.Add(2*time.Minute)),
		groupRow(listID(3), listGroupA, listSavedAt.Add(time.Minute)),
	}
	sources := &listSources{memberIDs: []string{listGroupA, listGroupB}, rows: rows, limitsRefused: map[string]error{listGroupB: ErrGroupNotFound}}

	page, err := sources.saves().List(context.Background(), viewActor(viewCreatorID), ScheduleListQuery{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != listID(1) {
		t.Fatalf("items = %+v, want only group A's schedule of the stored page", page.Items)
	}
	if position, err := DecodeListCursor(page.NextCursor); err != nil || position.ID != listID(2) {
		t.Fatalf("cursor = %q (%+v, %v), want the last stored row of the page", page.NextCursor, position, err)
	}
}

func TestListComputesTheStatusFromTheCurrentLimits(t *testing.T) {
	sources := &listSources{
		memberIDs: []string{listGroupA, listGroupB}, budgets: map[string]int64{listGroupB: 1_000_000},
		rows: []ScheduleListRow{groupRow(listID(1), listGroupA, listSavedAt.Add(time.Minute)), groupRow(listID(2), listGroupB, listSavedAt)},
	}

	page, err := sources.saves().List(context.Background(), viewActor(viewCreatorID), ScheduleListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(page.Items))
	}
	within, over := page.Items[0].BudgetStatus, page.Items[1].BudgetStatus
	if within == nil || within.State != WithinLimits || within.CurrentGroupBudgetVnd != 3_000_000 {
		t.Errorf("group A status = %+v, want withinLimits under 3000000", within)
	}
	if over == nil || over.State != OverBudget || over.CurrentGroupBudgetVnd != 1_000_000 || !slices.Equal(over.ExceededLimits, []LimitKind{GroupBudgetLimit}) {
		t.Errorf("group B status = %+v, want overBudget with groupBudget under 1000000", over)
	}
}

func TestListPassesFailuresThroughAndNeedsItsSources(t *testing.T) {
	failure := errors.New("connection refused")
	rows := []ScheduleListRow{groupRow(listID(1), listGroupA, listSavedAt)}
	for name, sources := range map[string]*listSources{
		"member groups": {memberErr: failure},
		"store":         {memberIDs: []string{listGroupA}, storeErr: failure},
		"name read":     {memberIDs: []string{listGroupA}, rows: rows, nameRefused: map[string]error{listGroupA: failure}},
		"limits read":   {memberIDs: []string{listGroupA}, rows: rows, limitsRefused: map[string]error{listGroupA: failure}},
	} {
		if page, err := sources.saves().List(context.Background(), viewActor(viewCreatorID), ScheduleListQuery{}); !errors.Is(err, failure) || len(page.Items) != 0 {
			t.Errorf("%s: (%+v, %v), want the failure and no data", name, page, err)
		}
	}
	if _, err := (Saves{}).List(context.Background(), viewActor(viewCreatorID), ScheduleListQuery{}); err == nil {
		t.Fatal("missing sources must fail")
	}
}
