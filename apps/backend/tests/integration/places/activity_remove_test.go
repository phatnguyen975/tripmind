//go:build integration

package placesintegration

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func (s *activityServer) remove(account, placeID string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.send(http.MethodDelete, "/saved-places/"+placeID, account)
}

func (s *activityServer) savedIDs(account string) []string {
	s.t.Helper()
	rows, err := s.conn.Query(s.ctx, `SELECT place_id FROM saved_places WHERE account_id = $1 ORDER BY place_id`, account)
	if err != nil {
		s.t.Fatal(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			s.t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

// TestRemoveDeletesTheSavedEntry covers T01.3-AC-01.
func TestRemoveDeletesTheSavedEntry(t *testing.T) {
	s := newActivityServer(t)
	s.documentedFor(savedPlacePath, "put", http.StatusCreated, s.save(activityMember, "p002"))

	s.documentedFor(savedPlacePath, "delete", http.StatusNoContent, s.remove(activityMember, "p002"))
	if ids := s.savedIDs(activityMember); len(ids) != 0 {
		t.Fatalf("entries after removal = %v; want none", ids)
	}
	s.documentedFor(savedPlacePath, "delete", http.StatusNoContent, s.remove(activityMember, "p002"))
}

// TestRemoveIsAlwaysNoContent covers T01.3-AC-02.
func TestRemoveIsAlwaysNoContent(t *testing.T) {
	s := newActivityServer(t)
	s.publishRelease(withSamplePlace(t, loadRepositoryRelease(t)))
	s.activate("hcm-r1")
	for _, id := range []string{"p002", "p079"} {
		s.documentedFor(savedPlacePath, "put", http.StatusCreated, s.save(activityMember, id))
	}
	s.documentedFor(savedPlacePath, "put", http.StatusCreated, s.save(activityOther, "p002"))

	t.Run("an unsaved, unknown, retired or malformed place", func(t *testing.T) {
		for _, id := range []string{"p001", "p999", samplePlaceID, "%20", "%00", "%FF", "p" + strings.Repeat("9", 70)} {
			s.documentedFor(savedPlacePath, "delete", http.StatusNoContent, s.remove(activityMember, id))
		}
		if ids := s.savedIDs(activityMember); strings.Join(ids, ",") != "p002,p079" {
			t.Fatalf("member entries = %v; want the others unchanged", ids)
		}
	})

	t.Run("another member's entry is never removed", func(t *testing.T) {
		s.documentedFor(savedPlacePath, "delete", http.StatusNoContent, s.send(http.MethodDelete, "/saved-places/p002?accountId="+activityOther, activityMember))
		if ids := s.savedIDs(activityOther); strings.Join(ids, ",") != "p002" {
			t.Fatalf("other member's entries = %v; want p002 kept", ids)
		}
		if ids := s.savedIDs(activityMember); strings.Join(ids, ",") != "p079" {
			t.Fatalf("member entries = %v; want only p079 left", ids)
		}
	})

	t.Run("a retired place is removable while it is outside the active release", func(t *testing.T) {
		// An activated release that lacks p079 retires it.
		s.retire("p079")
		s.documentedFor(savedPlacePath, "put", http.StatusCreated, s.save(activityMember, "p002"))
		s.documentedFor(savedPlacePath, "delete", http.StatusNoContent, s.remove(activityMember, "p079"))
		if ids := s.savedIDs(activityMember); strings.Join(ids, ",") != "p002" {
			t.Fatalf("member entries = %v; want only p002", ids)
		}
	})

	t.Run("removal works while no release is active", func(t *testing.T) {
		s.exec(`UPDATE checked_releases SET is_active = false`)
		s.documentedFor(savedPlacePath, "delete", http.StatusNoContent, s.remove(activityMember, "p002"))
		if ids := s.savedIDs(activityMember); len(ids) != 0 {
			t.Fatalf("member entries = %v; want none", ids)
		}
		if ids := s.savedIDs(activityOther); strings.Join(ids, ",") != "p002" {
			t.Fatalf("other member's entries = %v; want p002 kept", ids)
		}
	})
}

// TestRemoveRequiresAnEligibleMember covers T01.3-AC-03.
func TestRemoveRequiresAnEligibleMember(t *testing.T) {
	s := newActivityServer(t)
	for _, account := range []string{activityMember, activityPending, activitySuspended, activityBusiness, activityAdmin} {
		s.exec(`INSERT INTO places (id) VALUES ($1) ON CONFLICT DO NOTHING`, "p002")
		s.exec(`INSERT INTO saved_places (account_id, place_id, saved_at) VALUES ($1, 'p002', now())`, account)
	}
	expired, err := s.tokens.Issue(activityMember, 1, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for name, header := range map[string]string{"signed out": "", "invalid": "Bearer not-a-token", "expired": "Bearer " + expired} {
		response := s.sendRequest(newRequest(http.MethodDelete, "/saved-places/p002", header))
		s.documentedFor(savedPlacePath, "delete", http.StatusUnauthorized, response)
		if problemType(t, response) != "invalid-access-token" {
			t.Errorf("%s: %s", name, response.Body.String())
		}
	}
	for name, account := range map[string]string{"pending": activityPending, "suspended": activitySuspended, "business": activityBusiness, "administrator": activityAdmin} {
		response := s.remove(account, "p002")
		s.documentedFor(savedPlacePath, "delete", http.StatusForbidden, response)
		if problemType(t, response) != "access-denied" {
			t.Errorf("%s: %s", name, response.Body.String())
		}
	}
	if got := s.count(`SELECT count(*) FROM saved_places`); got != 5 {
		t.Fatalf("entries after refused removals = %d; want all 5", got)
	}
}
