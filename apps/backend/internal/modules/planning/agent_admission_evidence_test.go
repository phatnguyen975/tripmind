package planning_test

import (
	"encoding/json"
	"errors"
	"slices"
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

func TestAgentAdmissionRejectsUnusableEvidence(t *testing.T) {
	valid := func() planning.AgentAdmissionSource {
		budget := int64(1_000_000)
		return planning.AgentAdmissionSource{
			Session: planning.SessionRecord{CreatorID: "creator", InputRevision: 1, Request: planning.RequestDocument{
				V: 1, Days: []planning.DayDocument{{Date: "2027-01-01", OpensAtMinute: 480, ClosesAtMinute: 1200}},
				StartingPlaceID: "p017", ParticipantIDs: []string{"creator"}, IndividualBudgetVnd: &budget,
			}},
			Party:         planning.AgentAdmissionParty{Participants: map[string]*int64{"creator": nil}},
			Publications:  planning.AgentPublicationPins{CheckedReleaseID: "release", StartingPlaceAvailable: true},
			InputRevision: 1, Language: planning.English, ProfileVersion: "test-profile",
			AdmittedAt: time.Date(2026, time.December, 31, 18, 0, 0, 0, time.UTC),
		}
	}
	source := valid()
	got, err := planning.BuildAgentAdmissionSnapshot(source)
	if err != nil || got.Language != planning.English || got.Scope != planning.IndividualTrip ||
		got.BudgetVnd != 1_000_000 || len(got.Participants) != 1 || got.Participants[0].PersonalCapVnd != nil {
		t.Fatalf("individual snapshot = %+v, %v", got, err)
	}
	for _, tt := range []struct {
		name string
		edit func(*planning.AgentAdmissionSource)
		want error
	}{
		{"stale revision", func(s *planning.AgentAdmissionSource) { s.InputRevision++ }, planning.ErrRevisionStale},
		{"missing profile", func(s *planning.AgentAdmissionSource) { s.ProfileVersion = "" }, planning.ErrAgentProfileUnavailable},
		{"no active evidence", func(s *planning.AgentAdmissionSource) { s.Publications.CheckedReleaseID = "" }, planning.ErrReleaseUnavailable},
		{"retired origin", func(s *planning.AgentAdmissionSource) { s.Publications.StartingPlaceAvailable = false }, planning.ErrAgentTripInputs},
		{"past in Ho Chi Minh City", func(s *planning.AgentAdmissionSource) {
			s.Session.Request.Days[0].Date = "2026-12-31"
		}, planning.ErrAgentTripInputs},
		{"unavailable participant", func(s *planning.AgentAdmissionSource) { clear(s.Party.Participants) }, planning.ErrAgentTripInputs},
		{"empty selection", func(s *planning.AgentAdmissionSource) { s.Session.Request.ParticipantIDs = nil }, planning.ErrAgentTripInputs},
		{"missing individual budget", func(s *planning.AgentAdmissionSource) {
			s.Session.Request.IndividualBudgetVnd = nil
		}, planning.ErrAgentTripInputs},
		{"missing group budget", func(s *planning.AgentAdmissionSource) {
			group := "group"
			s.Session.GroupID = &group
		}, planning.ErrGroupBudgetRequired},
		{"invalid language", func(s *planning.AgentAdmissionSource) { s.Language = "fr" }, planning.ErrAgentTripInputs},
	} {
		t.Run(tt.name, func(t *testing.T) {
			source := valid()
			tt.edit(&source)
			got, err := planning.BuildAgentAdmissionSnapshot(source)
			if !errors.Is(err, tt.want) || got.V != 0 {
				t.Fatalf("snapshot = %+v, error %v, want %v", got, err, tt.want)
			}
		})
	}
}

func TestAgentAdmissionYearsUsesEndExclusiveCivilWindows(t *testing.T) {
	at := time.Date(2026, time.December, 31, 15, 0, 0, 0, time.UTC)
	request := planning.RequestDocument{
		V: 1, Days: []planning.DayDocument{{Date: "2026-12-31", OpensAtMinute: 1260, ClosesAtMinute: 1440}},
	}
	got, err := planning.AgentAdmissionYears(request, at)
	if err != nil || !slices.Equal(got, []int{2026}) {
		t.Fatalf("years at midnight = %v, %v", got, err)
	}
	request.Days[0].ClosesAtMinute++
	got, err = planning.AgentAdmissionYears(request, at)
	if err != nil || !slices.Equal(got, []int{2026, 2027}) {
		t.Fatalf("years past midnight = %v, %v", got, err)
	}
}
