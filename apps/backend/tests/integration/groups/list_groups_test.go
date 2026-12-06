//go:build integration

package groupintegration

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

// Synthetic accounts and groups for the list-groups suite.
const (
	lister      = "00000000-0000-0000-0000-0000000000c1"
	otherLister = "00000000-0000-0000-0000-0000000000c2"
	emptyLister = "00000000-0000-0000-0000-0000000000c3"
	idleMember  = "00000000-0000-0000-0000-0000000000c4"
)

type listBody struct {
	Items []struct {
		GroupID     string `json:"groupId"`
		Name        string `json:"name"`
		IsOrganizer bool   `json:"isOrganizer"`
		MemberCount int    `json:"memberCount"`
	} `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func listGroupID(n int) string { return fmt.Sprintf("20000000-0000-4000-8000-%012d", n) }

// seedGroup creates a group organized by organizerID with the organizer joined
// at joinedAt.
func (s *groupsServer) seedGroup(t *testing.T, id, name, organizerID, joinedAt string) {
	t.Helper()
	mustExecTx(t, s.ctx, s.db,
		`INSERT INTO travel_groups (id, name, organizer_account_id, created_at) VALUES ('`+id+`', '`+name+`', '`+organizerID+`', '`+joinedAt+`')`,
		`INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES ('`+id+`', '`+organizerID+`', '`+joinedAt+`')`,
	)
}

func (s *groupsServer) join(t *testing.T, groupID, accountID, joinedAt string) {
	t.Helper()
	mustExec(t, s.ctx, s.db, `INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES ($1, $2, $3)`, groupID, accountID, joinedAt)
}

func (s *groupsServer) list(t *testing.T, account, query string) (*httptest.ResponseRecorder, listBody) {
	t.Helper()
	target := "/groups"
	if query != "" {
		target += "?" + query
	}
	response := s.get(t, account, target)
	var body listBody
	if response.Code == 200 {
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
	}
	return response, body
}

func ids(body listBody) []string {
	out := make([]string, len(body.Items))
	for i, item := range body.Items {
		out[i] = item.GroupID
	}
	return out
}

func sameIDs(got []string, want ...string) bool {
	return strings.Join(got, ",") == strings.Join(want, ",")
}

// seedListGroups gives `lister` three groups, joined at different times, and
// another member two groups of their own.
func (s *groupsServer) seedListGroups(t *testing.T) {
	t.Helper()
	s.addAccount(t, lister, "Lister", "active")
	s.addAccount(t, otherLister, "OtherLister", "active")
	s.addAccount(t, emptyLister, "EmptyLister", "active")
	s.addAccount(t, idleMember, "Idle", "suspended")
	s.seedGroup(t, listGroupID(1), "Oldest", otherLister, "2026-11-01 10:00:00+00") // lister joins later
	s.join(t, listGroupID(1), lister, "2026-11-05 10:00:00+00")
	s.seedGroup(t, listGroupID(2), "Middle", lister, "2026-11-10 10:00:00+00")
	s.seedGroup(t, listGroupID(3), "Newest", otherLister, "2026-11-02 10:00:00+00")
	s.join(t, listGroupID(3), lister, "2026-11-20 10:00:00+00")
	s.seedGroup(t, listGroupID(4), "Not Listers", otherLister, "2026-11-25 10:00:00+00")
	s.join(t, listGroupID(4), idleMember, "2026-11-26 10:00:00+00")
}

// TestListGroupsPagesThroughOnlyTheRequestersGroups covers T01.4-AC-01.
func TestListGroupsPagesThroughOnlyTheRequestersGroups(t *testing.T) {
	s := newGroupsServer(t)
	s.seedListGroups(t)

	response, first := s.list(t, lister, "limit=2")
	s.documentedFor(t, groupsPathItem, "get", "200", response)
	if !sameIDs(ids(first), listGroupID(3), listGroupID(2)) || first.NextCursor == nil {
		t.Fatalf("first page = %v, cursor %v; want the two most recently joined groups and a cursor", ids(first), first.NextCursor)
	}
	// Ordered by the requester's join time, not the group's creation time.
	if first.Items[0].Name != "Newest" || first.Items[0].IsOrganizer || first.Items[0].MemberCount != 2 ||
		first.Items[1].Name != "Middle" || !first.Items[1].IsOrganizer || first.Items[1].MemberCount != 1 {
		t.Fatalf("first page items = %+v", first.Items)
	}

	response, second := s.list(t, lister, "limit=2&cursor="+url.QueryEscape(*first.NextCursor))
	s.documentedFor(t, groupsPathItem, "get", "200", response)
	if !sameIDs(ids(second), listGroupID(1)) || second.NextCursor != nil {
		t.Fatalf("second page = %v, cursor %v; want the remaining group and a null cursor", ids(second), second.NextCursor)
	}

	t.Run("a default-sized read returns every group on one page", func(t *testing.T) {
		response, all := s.list(t, lister, "")
		s.documentedFor(t, groupsPathItem, "get", "200", response)
		if !sameIDs(ids(all), listGroupID(3), listGroupID(2), listGroupID(1)) || all.NextCursor != nil {
			t.Fatalf("page = %v, cursor %v", ids(all), all.NextCursor)
		}
	})
	t.Run("an exact multiple of the page size ends with a null cursor", func(t *testing.T) {
		response, page := s.list(t, lister, "limit=3")
		s.documentedFor(t, groupsPathItem, "get", "200", response)
		if len(page.Items) != 3 || page.NextCursor != nil {
			t.Fatalf("page = %v, cursor %v", ids(page), page.NextCursor)
		}
	})
	t.Run("another member sees only their own groups", func(t *testing.T) {
		response, page := s.list(t, otherLister, "")
		s.documentedFor(t, groupsPathItem, "get", "200", response)
		if !sameIDs(ids(page), listGroupID(4), listGroupID(3), listGroupID(1)) {
			t.Fatalf("page = %v", ids(page))
		}
		for _, item := range page.Items {
			if item.GroupID == listGroupID(2) {
				t.Fatal("another member's group was listed")
			}
		}
	})
	t.Run("a member without groups gets an empty list", func(t *testing.T) {
		response, page := s.list(t, emptyLister, "")
		s.documentedFor(t, groupsPathItem, "get", "200", response)
		if page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil || !strings.Contains(response.Body.String(), `"items":[]`) {
			t.Fatalf("body = %s", response.Body.String())
		}
	})
	t.Run("member count includes members whose accounts are not active", func(t *testing.T) {
		_, page := s.list(t, otherLister, "")
		for _, item := range page.Items {
			if item.GroupID == listGroupID(4) && item.MemberCount != 2 {
				t.Fatalf("memberCount = %d, want 2 with the suspended member", item.MemberCount)
			}
		}
	})
}

// TestListGroupsOrdersTiesAndIgnoresLaterJoins covers T01.4-AC-02.
func TestListGroupsOrdersTiesAndIgnoresLaterJoins(t *testing.T) {
	s := newGroupsServer(t)
	s.addAccount(t, lister, "Lister", "active")
	s.addAccount(t, otherLister, "OtherLister", "active")
	// Five groups the member joins at one instant, created in scrambled
	// identifier order, plus one older group.
	for _, n := range []int{4, 2, 5, 1, 3} {
		s.seedGroup(t, listGroupID(n), fmt.Sprintf("Tied %d", n), otherLister, "2026-11-01 10:00:00+00")
		s.join(t, listGroupID(n), lister, "2026-11-15 10:00:00+00")
	}
	s.seedGroup(t, listGroupID(6), "Older", lister, "2026-11-10 10:00:00+00")

	var seen []string
	cursor := ""
	for page := 0; ; page++ {
		query := "limit=2"
		if cursor != "" {
			query += "&cursor=" + url.QueryEscape(cursor)
		}
		response, body := s.list(t, lister, query)
		s.documentedFor(t, groupsPathItem, "get", "200", response)
		seen = append(seen, ids(body)...)
		if page == 0 {
			// A group joined after the first page was read must not shift the
			// pages that follow.
			s.seedGroup(t, listGroupID(7), "Joined during traversal", otherLister, "2026-11-01 10:00:00+00")
			s.join(t, listGroupID(7), lister, "2026-11-30 10:00:00+00")
		}
		if body.NextCursor == nil {
			break
		}
		cursor = *body.NextCursor
		if page > 10 {
			t.Fatal("the traversal does not end")
		}
	}
	want := []string{listGroupID(1), listGroupID(2), listGroupID(3), listGroupID(4), listGroupID(5), listGroupID(6)}
	if !sameIDs(seen, want...) {
		t.Fatalf("traversal = %v\nwant       %v: ties by group id, each group once, the later join absent", seen, want)
	}

	_, fresh := s.list(t, lister, "")
	if len(fresh.Items) == 0 || fresh.Items[0].GroupID != listGroupID(7) {
		t.Fatalf("a fresh read = %v, want the later join first", ids(fresh))
	}
}

// TestListGroupsRejectsInvalidQueries covers T01.4-AC-03.
func TestListGroupsRejectsInvalidQueries(t *testing.T) {
	s := newGroupsServer(t)
	s.seedListGroups(t)
	_, first := s.list(t, lister, "limit=1")
	cursor := url.QueryEscape(*first.NextCursor)

	for name, query := range map[string]string{
		"limit zero":        "limit=0",
		"limit above 50":    "limit=51",
		"non-numeric limit": "limit=many",
		"repeated limit":    "limit=1&limit=2",
		"repeated cursor":   "cursor=" + cursor + "&cursor=" + cursor,
		"unknown parameter": "sort=name",
		"malformed cursor":  "cursor=not-a-cursor",
		"several at once":   "limit=0&cursor=bad&zeta=1",
	} {
		t.Run(name, func(t *testing.T) {
			response := s.get(t, lister, "/groups?"+query)
			s.documentedFor(t, groupsPathItem, "get", "400", response)
			if !strings.Contains(response.Body.String(), `"invalidParameters":[{"`) || strings.Contains(response.Body.String(), "Newest") {
				t.Fatalf("body = %s", response.Body.String())
			}
		})
	}

	t.Run("a valid cursor that names no remaining group returns an empty page", func(t *testing.T) {
		// A position before every join time has no group after it.
		cursor := groups.EncodeListCursor(groups.ListPosition{
			JoinedAt: time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC), GroupID: "00000000-0000-0000-0000-000000000000",
		})
		response, empty := s.list(t, lister, "cursor="+url.QueryEscape(cursor))
		s.documentedFor(t, groupsPathItem, "get", "200", response)
		if len(empty.Items) != 0 || empty.NextCursor != nil || !strings.Contains(response.Body.String(), `"items":[]`) {
			t.Fatalf("body = %s", response.Body.String())
		}
	})
	t.Run("a cursor from another member only reaches the requester's own groups", func(t *testing.T) {
		_, theirs := s.list(t, otherLister, "limit=1")
		response, page := s.list(t, emptyLister, "cursor="+url.QueryEscape(*theirs.NextCursor))
		s.documentedFor(t, groupsPathItem, "get", "200", response)
		if len(page.Items) != 0 {
			t.Fatalf("page = %v, want none", ids(page))
		}
	})
}

// TestListGroupsDeniesAccountsThatAreNotEligible covers T01.4-AC-04.
func TestListGroupsDeniesAccountsThatAreNotEligible(t *testing.T) {
	s := newGroupsServer(t)
	s.seedListGroups(t)
	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, lister)

	t.Run("signed out", func(t *testing.T) {
		response := s.get(t, "", "/groups")
		s.documentedFor(t, groupsPathItem, "get", "401", response)
		if response.Header().Get("WWW-Authenticate") != "Bearer" || strings.Contains(response.Body.String(), "Middle") {
			t.Fatalf("response = %v %s", response.Header(), response.Body.String())
		}
	})
	for name, account := range map[string]string{"suspended after joining": lister, "pending": pending, "business": business, "administrator": admin} {
		t.Run(name, func(t *testing.T) {
			response := s.get(t, account, "/groups")
			s.documentedFor(t, groupsPathItem, "get", "403", response)
			if strings.Contains(response.Body.String(), "Middle") {
				t.Fatalf("denial leaks a group: %s", response.Body.String())
			}
		})
		t.Run(name+" with an invalid query", func(t *testing.T) {
			s.documentedFor(t, groupsPathItem, "get", "403", s.get(t, account, "/groups?limit=0"))
		})
	}
}
