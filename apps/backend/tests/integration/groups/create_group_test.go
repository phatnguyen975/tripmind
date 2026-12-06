//go:build integration

package groupintegration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/groupsapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/contractschema"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

const groupsPathItem = "paths/groups/groups.yaml"

// Synthetic accounts for the create-group suite.
const (
	creator   = "00000000-0000-0000-0000-0000000000e1"
	pending   = "00000000-0000-0000-0000-0000000000e2"
	suspended = "00000000-0000-0000-0000-0000000000e3"
	business  = "00000000-0000-0000-0000-0000000000e4"
	admin     = "00000000-0000-0000-0000-0000000000e5"
)

type groupsServer struct {
	ctx       context.Context
	db        *sql.DB
	pool      *pgxpool.Pool
	router    *gin.Engine
	tokens    accounts.AccessTokens
	contracts *contractschema.Contracts
	// clock is the controlled time of invitation issue and revocation.
	clock *testClock
	// logs collects the slog default handler and the Gin access log.
	logs *logCapture
}

// roomyAttempts are invitation limits no ordinary test reaches.
var roomyAttempts = groups.InvitationAttemptPolicy{Window: 15 * time.Minute, PreviewMax: 10000, JoinMax: 10000}

func newGroupsServer(t *testing.T) *groupsServer { return newLimitedGroupsServer(t, roomyAttempts) }

// newLimitedGroupsServer is newGroupsServer with the given invitation attempt
// limits.
func newLimitedGroupsServer(t *testing.T, attempts groups.InvitationAttemptPolicy) *groupsServer {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x6b}, 32))
	clock, logs := newTestClock(), captureLogs(t)
	limiter := groups.InvitationAttemptLimit{Store: postgres.TravelGroups{Pool: pool}, Policy: attempts}
	router := httpapi.NewRouter("")
	groupsapi.RegisterRoutes(router, groupsapi.Services{
		Authorization:     accounts.Authorization{Tokens: tokens, Store: postgres.AccountSessions{Pool: pool}},
		Create:            groups.GroupCreation{Store: postgres.TravelGroups{Pool: pool}},
		View:              groups.GroupView{Store: postgres.TravelGroups{Pool: pool}},
		TripParticipants:  groups.GroupTripParticipants{Store: postgres.TravelGroups{Pool: pool}},
		List:              groups.GroupList{Store: postgres.TravelGroups{Pool: pool}},
		Update:            groups.GroupUpdate{Store: postgres.TravelGroups{Pool: pool}},
		MyCap:             groups.GroupMyCap{Store: postgres.TravelGroups{Pool: pool}},
		IssueInvitation:   groups.InvitationIssue{Store: postgres.TravelGroups{Pool: pool}, Now: clock.Now},
		InvitationStatus:  groups.InvitationStatusRead{Store: postgres.TravelGroups{Pool: pool}, Now: clock.Now},
		RevokeInvitation:  groups.InvitationRevoke{Store: postgres.TravelGroups{Pool: pool}, Now: clock.Now},
		PreviewInvitation: groups.InvitationPreview{Store: postgres.TravelGroups{Pool: pool}, Now: clock.Now, Attempts: limiter},
		AcceptInvitation:  groups.InvitationJoin{Store: postgres.TravelGroups{Pool: pool}, Now: clock.Now, Attempts: limiter},
	})
	server := &groupsServer{ctx: ctx, db: db, pool: pool, router: router, tokens: tokens, contracts: contractschema.New(t), clock: clock, logs: logs}
	mustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES
		($1, 'creator@example.test', 'Linh', 'member', 'active', 'hash', now()),
		($2, 'suspended@example.test', 'Suspended', 'member', 'suspended', 'hash', now()),
		($3, 'business@example.test', 'Business', 'business', 'active', 'hash', now()),
		($4, 'admin@example.test', 'Admin', 'admin', 'active', 'hash', now())`,
		creator, suspended, business, admin)
	mustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, registration_started_at)
		VALUES ($1, 'pending@example.test', 'Pending', 'member', 'pending_activation', now())`, pending)
	return server
}

// post sends POST /groups as the account, or signed out when it is empty.
func (s *groupsServer) post(t *testing.T, account, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/groups", strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if account != "" {
		raw, err := s.tokens.Issue(account, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
	}
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	return response
}

// documented checks the status, media type, Cache-Control header and schema
// the pinned contract gives POST /groups for the status.
func (s *groupsServer) documented(t *testing.T, status string, response *httptest.ResponseRecorder) {
	t.Helper()
	s.documentedFor(t, groupsPathItem, "post", status, response)
}

// documentedFor is documented for any operation of the pinned contract.
func (s *groupsServer) documentedFor(t *testing.T, pathItem, method, status string, response *httptest.ResponseRecorder) {
	t.Helper()
	want := s.contracts.ResponseOf(t, pathItem, method, status)
	if strconv.Itoa(response.Code) != status {
		t.Fatalf("status = %d, want %s; body %s", response.Code, status, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, want.MediaType) {
		t.Fatalf("media type = %q, want %q", got, want.MediaType)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" || got != want.CacheControl {
		t.Fatalf("Cache-Control = %q, want no-store (documented %q)", got, want.CacheControl)
	}
	if err := s.contracts.Validate(t, want, response.Body.Bytes()); err != nil {
		t.Fatalf("response does not match the contract: %v\n%s", err, response.Body.String())
	}
}

func (s *groupsServer) rows(t *testing.T) (groupRows, membershipRows, invitationRows int) {
	t.Helper()
	return count(t, s.ctx, s.db, "travel_groups"), count(t, s.ctx, s.db, "group_memberships"), count(t, s.ctx, s.db, "group_invitations")
}

// TestCreateGroupPersistsTheOrganizerGroup covers T01.2-AC-01.
func TestCreateGroupPersistsTheOrganizerGroup(t *testing.T) {
	s := newGroupsServer(t)
	response := s.post(t, creator, "application/json", `{"name":"  Saigon Weekend  "}`)
	s.documented(t, "201", response)

	var body struct {
		GroupID     string `json:"groupId"`
		Name        string `json:"name"`
		IsOrganizer bool   `json:"isOrganizer"`
		MemberCount int    `json:"memberCount"`
		Members     []struct {
			MemberID          string `json:"memberId"`
			DisplayName       string `json:"displayName"`
			IsOrganizer       bool   `json:"isOrganizer"`
			AvailableForTrips bool   `json:"availableForTrips"`
		} `json:"members"`
		Limits map[string]any `json:"limits"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if got := response.Header().Get("Location"); got != "/groups/"+body.GroupID || body.GroupID == "" {
		t.Fatalf("Location = %q for group %q", got, body.GroupID)
	}
	if body.Name != "Saigon Weekend" || !body.IsOrganizer || body.MemberCount != 1 || len(body.Members) != 1 {
		t.Fatalf("body = %+v", body)
	}
	member := body.Members[0]
	if member.MemberID != creator || member.DisplayName != "Linh" || !member.IsOrganizer || !member.AvailableForTrips {
		t.Fatalf("member = %+v", member)
	}
	for _, limit := range []string{"groupBudgetVnd", "myCapVnd", "effectiveCapVnd"} {
		if value, present := body.Limits[limit]; !present || value != nil {
			t.Fatalf("limits.%s = %v (present %t), want null", limit, value, present)
		}
	}

	var name, organizer string
	var budget sql.NullInt64
	var createdAt time.Time
	err := s.db.QueryRowContext(s.ctx, `SELECT name, organizer_account_id::text, budget_vnd, created_at FROM travel_groups WHERE id = $1`,
		body.GroupID).Scan(&name, &organizer, &budget, &createdAt)
	if err != nil || name != "Saigon Weekend" || organizer != creator || budget.Valid || time.Since(createdAt) > time.Minute {
		t.Fatalf("group row = (%q, %q, %v, %v), err %v", name, organizer, budget, createdAt, err)
	}
	var cap sql.NullInt64
	var joinedAt time.Time
	err = s.db.QueryRowContext(s.ctx, `SELECT personal_cap_vnd, joined_at FROM group_memberships WHERE group_id = $1 AND account_id = $2`,
		body.GroupID, creator).Scan(&cap, &joinedAt)
	if err != nil || cap.Valid || !joinedAt.Equal(createdAt) {
		t.Fatalf("membership = (cap %v, joined %v), created %v, err %v", cap, joinedAt, createdAt, err)
	}
	if g, m, i := s.rows(t); g != 1 || m != 1 || i != 0 {
		t.Fatalf("rows = groups %d, memberships %d, invitations %d; want 1, 1, 0", g, m, i)
	}
}

// TestCreateGroupRejectsInvalidRequests covers T01.2-AC-02.
func TestCreateGroupRejectsInvalidRequests(t *testing.T) {
	s := newGroupsServer(t)
	for _, test := range []struct {
		name        string
		contentType string
		body        string
		status      string
	}{
		{"blank name", "application/json", `{"name":"   "}`, "422"},
		{"empty name", "application/json", `{"name":""}`, "422"},
		{"61 characters", "application/json", `{"name":"` + strings.Repeat("a", 61) + `"}`, "422"},
		{"61 characters after trimming", "application/json", `{"name":"  ` + strings.Repeat("a", 61) + `  "}`, "422"},
		{"NUL character", "application/json", `{"name":"bad\u0000name"}`, "422"},
		{"missing name", "application/json", `{}`, "422"},
		{"unknown field", "application/json", `{"name":"Trip","extra":1}`, "422"},
		{"not valid JSON", "application/json", `{"name":`, "400"},
		{"wrong media type", "text/plain", `{"name":"Trip"}`, "415"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s.documented(t, test.status, s.post(t, creator, test.contentType, test.body))
		})
	}
	if g, m, _ := s.rows(t); g != 0 || m != 0 {
		t.Fatalf("rejected requests left groups %d and memberships %d", g, m)
	}
}

// TestCreateGroupDeniesIneligibleAccounts covers T01.2-AC-03.
func TestCreateGroupDeniesIneligibleAccounts(t *testing.T) {
	s := newGroupsServer(t)
	t.Run("signed out", func(t *testing.T) {
		response := s.post(t, "", "application/json", `{"name":"Trip"}`)
		s.documented(t, "401", response)
		if got := response.Header().Get("WWW-Authenticate"); got != "Bearer" {
			t.Fatalf("WWW-Authenticate = %q", got)
		}
	})
	for name, account := range map[string]string{"pending": pending, "suspended": suspended, "business": business, "administrator": admin} {
		t.Run(name, func(t *testing.T) {
			s.documented(t, "403", s.post(t, account, "application/json", `{"name":"Trip"}`))
		})
		t.Run(name+" asserting a role", func(t *testing.T) {
			s.documented(t, "403", s.post(t, account, "application/json", `{"name":"Trip","role":"member"}`))
		})
	}
	t.Run("member asserting a role or membership gains nothing", func(t *testing.T) {
		s.documented(t, "422", s.post(t, creator, "application/json", `{"name":"Trip","role":"admin","members":["x"]}`))
	})
	if g, m, _ := s.rows(t); g != 0 || m != 0 {
		t.Fatalf("denied requests left groups %d and memberships %d", g, m)
	}
}

// TestCreateGroupIsAtomicAndNewEachTime covers T01.2-AC-04.
func TestCreateGroupIsAtomicAndNewEachTime(t *testing.T) {
	s := newGroupsServer(t)

	t.Run("a failure after the group insert leaves neither row", func(t *testing.T) {
		mustExec(t, s.ctx, s.db, `CREATE FUNCTION fail_membership_insert() RETURNS trigger LANGUAGE plpgsql AS
			$$ BEGIN RAISE EXCEPTION 'membership insert refused'; END $$`)
		mustExec(t, s.ctx, s.db, `CREATE TRIGGER fail_membership BEFORE INSERT ON group_memberships
			FOR EACH ROW EXECUTE FUNCTION fail_membership_insert()`)
		response := s.post(t, creator, "application/json", `{"name":"Doomed"}`)
		s.documented(t, "500", response)
		if strings.Contains(response.Body.String(), "membership insert refused") {
			t.Fatalf("response exposes the database error: %s", response.Body.String())
		}
		if g, m, _ := s.rows(t); g != 0 || m != 0 {
			t.Fatalf("after the failure: groups %d, memberships %d; want none", g, m)
		}
		mustExec(t, s.ctx, s.db, `DROP TRIGGER fail_membership ON group_memberships`)
	})

	t.Run("a repeated name creates a new group each time", func(t *testing.T) {
		ids := map[string]bool{}
		for range 2 {
			response := s.post(t, creator, "application/json", `{"name":"Same Name"}`)
			s.documented(t, "201", response)
			var body struct {
				GroupID string `json:"groupId"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			ids[body.GroupID] = true
		}
		if len(ids) != 2 {
			t.Fatalf("group ids = %v; want two distinct groups", ids)
		}
		if g, m, _ := s.rows(t); g != 2 || m != 2 {
			t.Fatalf("rows = groups %d, memberships %d; want 2 and 2", g, m)
		}
	})

	t.Run("an organizer who stops being eligible before the write creates nothing", func(t *testing.T) {
		store := postgres.TravelGroups{Pool: s.pool}
		for _, account := range []string{suspended, business, admin, pending} {
			_, err := store.CreateGroup(s.ctx, groups.NewGroup{Name: "Late", OrganizerID: account, CreatedAt: time.Now()})
			if err != groups.ErrAccessDenied {
				t.Fatalf("CreateGroup for %s: error = %v, want ErrAccessDenied", account, err)
			}
		}
		if g, m, _ := s.rows(t); g != 2 || m != 2 {
			t.Fatalf("rows = groups %d, memberships %d; want the earlier 2 and 2", g, m)
		}
	})
}
