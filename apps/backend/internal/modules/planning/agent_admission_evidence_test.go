package planning_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestAgentAdmissionSnapshotPinsPrivateSelectedFacts(t *testing.T) {
	instant := time.Date(2026, time.December, 31, 15, 0, 0, 0, time.UTC)
	groupID := "synthetic-group"
	budget, capVnd := int64(3_000_000), int64(500_000)
	source := planning.AgentAdmissionSource{
		Session: planning.SessionRecord{
			CreatorID: "creator", CreatorDisplayName: "Private creator name",
			GroupID: &groupID, InputRevision: 8,
			Request: planning.RequestDocument{
				V: 1, Days: []planning.DayDocument{{Date: "2026-12-31", OpensAtMinute: 1260, ClosesAtMinute: 1560}},
				StartingPlaceID: "p017", ParticipantIDs: []string{"selected"},
			},
		},
		Party: planning.AgentAdmissionParty{GroupBudgetVnd: &budget, Participants: map[string]*int64{
			"selected": &capVnd, "other": nil,
		}},
		Publications:  planning.AgentPublicationPins{CheckedReleaseID: "release", StartingPlaceAvailable: true},
		InputRevision: 8, ProfileVersion: "test-profile-v1", AdmittedAt: instant,
	}
	got, err := planning.BuildAgentAdmissionSnapshot(source)
	if err != nil {
		t.Fatal(err)
	}
	if got.V != 1 || got.InputRevision != 8 || got.Language != planning.Vietnamese ||
		got.ProfileVersion != "test-profile-v1" || !got.AdmittedAt.Equal(instant) ||
		got.Scope != planning.GroupTrip || got.BudgetVnd != budget || got.StartingPlaceID != "p017" ||
		len(got.Days) != 1 || got.Days[0].ClosesAtMinute != 1560 {
		t.Fatalf("snapshot pins = %+v", got)
	}
	if len(got.Participants) != 1 || got.Participants[0].AccountID != "selected" ||
		got.Participants[0].Ref == "" || got.Participants[0].Ref == "selected" ||
		got.Participants[0].PersonalCapVnd == nil || *got.Participants[0].PersonalCapVnd != capVnd {
		t.Fatalf("selected participants = %+v", got.Participants)
	}
	// Snapshot fields outlive refreshes of their source facts and configuration.
	capVnd = 1
	source.Session.Request.Days[0].ClosesAtMinute = 1320
	source.ProfileVersion = "test-profile-v2"
	if got.ProfileVersion != "test-profile-v1" || *got.Participants[0].PersonalCapVnd != 500_000 || got.Days[0].ClosesAtMinute != 1560 {
		t.Fatalf("source change mutated the snapshot: %+v", got)
	}
	doc, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"Private creator name", "synthetic-group", "other"} {
		if strings.Contains(string(doc), private) {
			t.Fatalf("snapshot contains unrelated private data: %s", doc)
		}
	}
}
