package matching_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

type fakeReportStore struct {
	consentOK bool
	targets   map[string]string // id -> role
	reports   map[string]matching.StoredMemberReport
	err       error
}

func (f *fakeReportStore) EnsureConsent(_ context.Context, actor matching.Actor) error {
	if f.err != nil {
		return f.err
	}
	if !actor.IsActiveMember() {
		return matching.ErrAccessDenied
	}
	if !f.consentOK {
		return matching.ErrConsentRequired
	}
	return nil
}

func (f *fakeReportStore) CreateReport(_ context.Context, params matching.CreateReportParams) (matching.SubmitReportResult, error) {
	if f.err != nil {
		return matching.SubmitReportResult{}, f.err
	}
	if !f.consentOK {
		return matching.SubmitReportResult{}, matching.ErrConsentRequired
	}
	if existing, ok := f.reports[params.Actor.AccountID+":"+params.IdempotencyKey]; ok {
		if string(existing.CreateDigest) != string(params.CreateDigest) {
			return matching.SubmitReportResult{}, matching.ErrIdempotencyKeyReused
		}
		return matching.SubmitReportResult{Report: existing.Report, Created: false}, nil
	}
	if role, ok := f.targets[params.ReportedMemberID]; !ok || role != "member" {
		return matching.SubmitReportResult{}, matching.ErrMemberNotFound
	}
	if f.reports == nil {
		f.reports = map[string]matching.StoredMemberReport{}
	}
	rep := matching.MemberReport{
		ReportID:         params.ReportID,
		ReportedMemberID: params.ReportedMemberID,
		Reason:           params.Reason,
		ReportedAt:       params.ReportedAt,
	}
	f.reports[params.Actor.AccountID+":"+params.IdempotencyKey] = matching.StoredMemberReport{
		Report:       rep,
		CreateDigest: params.CreateDigest,
	}
	return matching.SubmitReportResult{Report: rep, Created: true}, nil
}

func TestReportService(t *testing.T) {
	linh := matching.Actor{AccountID: "00000000-0000-0000-0000-0000000000a1", Role: "member", Status: "active"}
	minhID := "00000000-0000-0000-0000-0000000000a2"
	key := "report-idempotency-key-1"
	now := time.Date(2026, 12, 19, 2, 20, 0, 0, time.UTC)

	t.Run("validates reason trimming, length, UUID, and self-report", func(t *testing.T) {
		svc := matching.ReportService{
			Store: &fakeReportStore{consentOK: true, targets: map[string]string{minhID: "member"}},
			Now:   func() time.Time { return now },
			NewID: func() string { return "00000000-0000-0000-0000-000000000r01" },
		}

		if _, err := svc.Submit(context.Background(), linh, matching.SubmitReportInput{
			IdempotencyKey: key, ReportedMemberID: minhID, Reason: "   \t\n  ",
		}); !errors.Is(err, matching.ErrInvalidInput) {
			t.Fatalf("blank reason err = %v; want ErrInvalidInput", err)
		}

		if _, err := svc.Submit(context.Background(), linh, matching.SubmitReportInput{
			IdempotencyKey: key, ReportedMemberID: minhID, Reason: strings.Repeat("a", 501),
		}); !errors.Is(err, matching.ErrInvalidInput) {
			t.Fatalf("501-char reason err = %v; want ErrInvalidInput", err)
		}

		if _, err := svc.Submit(context.Background(), linh, matching.SubmitReportInput{
			IdempotencyKey: key, ReportedMemberID: linh.AccountID, Reason: "Self report",
		}); !errors.Is(err, matching.ErrSelfTarget) {
			t.Fatalf("self-report err = %v; want ErrSelfTarget", err)
		}
	})

	t.Run("trims reason, computes canonical digest, and handles replay/conflict", func(t *testing.T) {
		store := &fakeReportStore{consentOK: true, targets: map[string]string{minhID: "member"}}
		svc := matching.ReportService{
			Store: store,
			Now:   func() time.Time { return now },
			NewID: func() string { return "00000000-0000-0000-0000-000000000r01" },
		}

		res1, err := svc.Submit(context.Background(), linh, matching.SubmitReportInput{
			IdempotencyKey: key, ReportedMemberID: minhID, Reason: "  Fake profile  ",
		})
		if err != nil || !res1.Created || res1.Report.Reason != "Fake profile" {
			t.Fatalf("first submit = (%+v, %v); want Created=true and trimmed reason", res1, err)
		}

		// Replay with same trimmed reason -> Created=false.
		res2, err := svc.Submit(context.Background(), linh, matching.SubmitReportInput{
			IdempotencyKey: key, ReportedMemberID: minhID, Reason: "Fake profile",
		})
		if err != nil || res2.Created || res2.Report.ReportID != res1.Report.ReportID {
			t.Fatalf("replay = (%+v, %v); want Created=false with same ReportID", res2, err)
		}

		// Reuse key with different reason -> ErrIdempotencyKeyReused.
		if _, err := svc.Submit(context.Background(), linh, matching.SubmitReportInput{
			IdempotencyKey: key, ReportedMemberID: minhID, Reason: "Harassment",
		}); !errors.Is(err, matching.ErrIdempotencyKeyReused) {
			t.Fatalf("reused key err = %v; want ErrIdempotencyKeyReused", err)
		}

		wantDigest := sha256.Sum256([]byte(minhID + ":Fake profile"))
		if string(store.reports[linh.AccountID+":"+key].CreateDigest) != string(wantDigest[:]) {
			t.Fatal("stored digest mismatch")
		}
	})
}
