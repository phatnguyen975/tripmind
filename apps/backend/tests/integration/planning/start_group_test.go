//go:build integration

package planningintegration

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Synthetic members of the group suite. Linh and Minh come from seedGroup.
const (
	anID        = "00000000-0000-0000-0000-0000000000a7"
	baoID       = "00000000-0000-0000-0000-0000000000a8"
	noBudgetID  = "00000000-0000-0000-0000-0000000000c2"
	unknownGrp  = "00000000-0000-0000-0000-0000000000c9"
	capVnd      = 500000
	linhEmail   = "linh@example.test"
	minhEmail   = "minh@example.test"
	groupSource = `"scope":"group"`
)

// seedSaigonWeekend completes "Saigon Weekend": An joins after Linh and Minh,
// Linh has a personal cap, Bao belongs to no group, and Minh organizes the
// group "No Budget", which has no group budget.
func (s *startServer) seedSaigonWeekend() {
	s.t.Helper()
	s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES
		($1, 'an@example.test', 'An', 'member', 'active', 'hash', now()),
		($2, 'bao@example.test', 'Bao', 'member', 'active', 'hash', now())`, anID, baoID)
	s.exec(`INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES ($1, $2, '2026-12-01 12:00:00+00')`, groupID, anID)
	s.exec(`UPDATE group_memberships SET personal_cap_vnd = $2 WHERE group_id = $1 AND account_id = $3`, groupID, capVnd, linhID)
	// The organizer key is deferred, so the group and its membership commit together.
	err := pgx.BeginFunc(s.ctx, s.conn, func(tx pgx.Tx) error {
		for _, statement := range []string{
			`INSERT INTO travel_groups (id, name, organizer_account_id, created_at) VALUES ($1, 'No Budget', $2, '2026-12-02 10:00:00+00')`,
			`INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES ($1, $2, '2026-12-02 10:00:00+00')`,
		} {
			if _, err := tx.Exec(s.ctx, statement, noBudgetID, minhID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		s.t.Fatal(err)
	}
}

func groupStartBody(group, extra string) string {
	return `{` + groupSource + `,"groupId":"` + group + `","days":` + week("2026-12-12", 1) + `,"startingPlaceId":"p017"` + extra + `}`
}

// FEAT-004-T04.6-AC-01, AC-05: Minh, who does not organize the group, starts a
// group session that selects Linh, Minh and An in that order under the group
// budget. The response and the stored session carry no cap and no email.
func TestStartGroupSessionSelectsEveryEligibleMember(t *testing.T) {
	s := newStartServer(t)
	s.seedSaigonWeekend()
	response := s.post(t, minhID, "application/json", groupStartBody(groupID, ""))
	s.documented(t, "201", response)

	var body struct {
		ID     string `json:"sessionId"`
		Inputs struct {
			Scope               string `json:"scope"`
			Group               map[string]any
			IndividualBudgetVnd *int64 `json:"individualBudgetVnd"`
			Participants        []struct {
				ID        string `json:"participantId"`
				Name      string `json:"displayName"`
				IsCreator bool   `json:"isCreator"`
			} `json:"participants"`
		} `json:"inputs"`
		Choices struct {
			Eligible []struct {
				ID          string `json:"memberId"`
				IsOrganizer bool   `json:"isOrganizer"`
			} `json:"eligibleMembers"`
			Unavailable []any `json:"unavailableMembers"`
		} `json:"participantChoices"`
		Status     string `json:"evaluationStatus"`
		Evaluation struct {
			Budget struct {
				Kind   string `json:"kind"`
				Amount int64  `json:"amountVnd"`
			} `json:"budget"`
		} `json:"evaluation"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	var raw map[string]map[string]any
	_ = json.Unmarshal(response.Body.Bytes(), &raw)
	if !reflect.DeepEqual(raw["inputs"]["group"], map[string]any{"groupId": groupID, "name": "Saigon Weekend"}) {
		t.Errorf("inputs.group = %#v", raw["inputs"]["group"])
	}
	var order []string
	for _, p := range body.Inputs.Participants {
		order = append(order, p.Name)
		if p.IsCreator != (p.ID == minhID) {
			t.Errorf("participant %s isCreator = %t", p.Name, p.IsCreator)
		}
	}
	if !reflect.DeepEqual(order, []string{"Linh", "Minh", "An"}) {
		t.Errorf("participants = %v, want Linh, Minh and An in that order", order)
	}
	if len(body.Choices.Eligible) != 3 || !body.Choices.Eligible[0].IsOrganizer || body.Choices.Eligible[0].ID != linhID || len(body.Choices.Unavailable) != 0 {
		t.Errorf("participantChoices = %+v, want three eligible members, the organizer first, and none unavailable", body.Choices)
	}
	if body.Inputs.Scope != "group" || body.Inputs.IndividualBudgetVnd != nil || body.Status != "available" ||
		body.Evaluation.Budget.Kind != "group" || body.Evaluation.Budget.Amount != 3_000_000 {
		t.Errorf("scope %q, individual budget %v, status %q, budget %+v; want a group trip under 3000000", body.Inputs.Scope, body.Inputs.IndividualBudgetVnd, body.Status, body.Evaluation.Budget)
	}
	for _, leak := range []string{"500000", linhEmail, minhEmail, "an@example.test", "@"} {
		if strings.Contains(response.Body.String(), leak) {
			t.Errorf("the response contains %q", leak)
		}
	}

	var group, creator, request string
	if err := s.conn.QueryRow(s.ctx, `SELECT group_id::text, creator_id::text, request::text FROM planning_sessions WHERE id = $1`, body.ID).Scan(&group, &creator, &request); err != nil {
		t.Fatal(err)
	}
	if group != groupID || creator != minhID {
		t.Fatalf("stored group %s, creator %s; want the group and Minh", group, creator)
	}
	for _, personal := range []string{"500000", linhEmail, "Linh", "Saigon"} {
		if strings.Contains(request, personal) {
			t.Errorf("stored request %s holds %q", request, personal)
		}
	}
	var document struct {
		ParticipantIDs      []string `json:"participantIds"`
		IndividualBudgetVnd *int64   `json:"individualBudgetVnd"`
	}
	if err := json.Unmarshal([]byte(request), &document); err != nil || !reflect.DeepEqual(document.ParticipantIDs, []string{linhID, minhID, anID}) || document.IndividualBudgetVnd != nil {
		t.Fatalf("stored request = %s, err %v; want Linh, Minh and An and no budget", request, err)
	}
	var detail string
	if err := s.conn.QueryRow(s.ctx, `SELECT detail::text FROM planning_events`).Scan(&detail); err != nil || detail != "{}" || s.count("planning_events") != 1 {
		t.Fatalf("event detail %q (err %v), events %d; want one event with no detail", detail, err, s.count("planning_events"))
	}
}

// FEAT-004-T04.6-AC-02: a requester outside the group and an unknown group get
// byte-identical 404 responses, a malformed ID is a 422, and an account that
// is not an active member is denied. Nothing is created in any case.
func TestStartGroupSessionRefusals(t *testing.T) {
	s := newStartServer(t)
	s.seedSaigonWeekend()

	outsider := s.post(t, baoID, "application/json", groupStartBody(groupID, ""))
	s.documented(t, "404", outsider)
	unknown := s.post(t, baoID, "application/json", groupStartBody(unknownGrp, ""))
	s.documented(t, "404", unknown)
	if outsider.Body.String() != unknown.Body.String() {
		t.Fatalf("an outsider's response differs from an unknown group's:\n%s\n%s", outsider.Body.String(), unknown.Body.String())
	}
	if got := problemType(t, outsider); got != "group-not-found" {
		t.Fatalf("problem = %q, want group-not-found", got)
	}
	// A member who does not belong to this group is an outsider too.
	if member := s.post(t, minhID, "application/json", groupStartBody(unknownGrp, "")); member.Body.String() != unknown.Body.String() {
		t.Fatalf("an unknown group for a member differs: %s", member.Body.String())
	}

	malformed := s.post(t, minhID, "application/json", groupStartBody("not-a-group", ""))
	s.documented(t, "422", malformed)
	if got := pointers(t, malformed); !reflect.DeepEqual(got, []string{"/groupId"}) {
		t.Fatalf("pointers = %v, want /groupId", got)
	}

	for name, account := range map[string]string{"suspended": suspendedID, "administrator": adminID, "business": businessID} {
		s.documented(t, "403", s.post(t, account, "application/json", groupStartBody(groupID, "")))
		_ = name
	}
	s.nothingStored(t)
}

// FEAT-004-T04.6-AC-03: a group without a budget cannot start, and a budget
// sent with a group start is rejected. Nothing is created.
func TestStartGroupSessionBudgetRules(t *testing.T) {
	s := newStartServer(t)
	s.seedSaigonWeekend()

	response := s.post(t, minhID, "application/json", groupStartBody(noBudgetID, ""))
	s.documented(t, "409", response)
	if got := problemType(t, response); got != "group-budget-required" {
		t.Fatalf("problem = %q, want group-budget-required", got)
	}
	extra := s.post(t, minhID, "application/json", groupStartBody(groupID, `,"individualBudgetVnd":1000000`))
	s.documented(t, "422", extra)
	if got := pointers(t, extra); !reflect.DeepEqual(got, []string{"/individualBudgetVnd"}) {
		t.Fatalf("pointers = %v, want /individualBudgetVnd", got)
	}
	s.nothingStored(t)

	// The group budget is the live one: lowering it changes the evaluation.
	s.exec(`UPDATE travel_groups SET budget_vnd = 2500000 WHERE id = $1`, groupID)
	var body struct {
		Evaluation struct {
			Budget struct {
				Amount int64 `json:"amountVnd"`
			} `json:"budget"`
		} `json:"evaluation"`
	}
	lowered := s.post(t, minhID, "application/json", groupStartBody(groupID, ""))
	s.documented(t, "201", lowered)
	if err := json.Unmarshal(lowered.Body.Bytes(), &body); err != nil || body.Evaluation.Budget.Amount != 2_500_000 {
		t.Fatalf("budget = %+v, err %v; want the group's current 2500000", body.Evaluation.Budget, err)
	}
}

// FEAT-004-T04.6-AC-04: with An suspended before the start, Linh's group
// session selects Linh and Minh, and An is listed apart.
func TestStartGroupSessionLeavesOutASuspendedMember(t *testing.T) {
	s := newStartServer(t)
	s.seedSaigonWeekend()
	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, anID)

	response := s.post(t, linhID, "application/json", groupStartBody(groupID, ""))
	s.documented(t, "201", response)
	var body struct {
		Inputs struct {
			Participants []struct {
				Name string `json:"displayName"`
			} `json:"participants"`
		} `json:"inputs"`
		Choices struct {
			Eligible []struct {
				Name string `json:"displayName"`
			} `json:"eligibleMembers"`
			Unavailable []struct {
				Name string `json:"displayName"`
			} `json:"unavailableMembers"`
		} `json:"participantChoices"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Inputs.Participants) != 2 || body.Inputs.Participants[0].Name != "Linh" || body.Inputs.Participants[1].Name != "Minh" ||
		len(body.Choices.Eligible) != 2 || len(body.Choices.Unavailable) != 1 || body.Choices.Unavailable[0].Name != "An" {
		t.Fatalf("participants %+v, choices %+v; want Linh and Minh selected and An unavailable", body.Inputs.Participants, body.Choices)
	}
	var stored []string
	rows, err := s.conn.Query(s.ctx, `SELECT jsonb_array_elements_text(request -> 'participantIds') FROM planning_sessions`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		stored = append(stored, id)
	}
	rows.Close()
	if !reflect.DeepEqual(stored, []string{linhID, minhID}) {
		t.Fatalf("stored participants = %v, want Linh and Minh", stored)
	}
}

// FEAT-004-T04.6-AC-01: the open-session limit counts group sessions too.
func TestStartGroupSessionIsRefusedAtTheOpenSessionLimit(t *testing.T) {
	s := newStartServer(t)
	s.seedSaigonWeekend()
	s.exec(`INSERT INTO planning_sessions (id, creator_id, mode, state, input_revision, draft_revision, request, draft, created_at, updated_at)
		SELECT gen_random_uuid(), $1, 'manual', 'open', 1, 1, '{"v": 1}', '{"v": 1, "itinerary": []}', now(), now() FROM generate_series(1, 20)`, minhID)
	response := s.post(t, minhID, "application/json", groupStartBody(groupID, ""))
	s.documented(t, "409", response)
	if got := problemType(t, response); got != "open-session-limit" {
		t.Fatalf("problem = %q, want open-session-limit", got)
	}
	if http.StatusConflict != response.Code || s.count("planning_events") != 0 {
		t.Fatalf("status %d, events %d", response.Code, s.count("planning_events"))
	}
}
