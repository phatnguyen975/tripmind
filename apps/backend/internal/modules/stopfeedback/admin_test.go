package stopfeedback_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/stopfeedback"
)

type stubAdminStore struct {
	listFn func(ctx context.Context, params stopfeedback.ListAdminReportsParams) (stopfeedback.AdminReportPage, error)
	getFn  func(ctx context.Context, reportID string) (stopfeedback.AdminReportDetail, error)
}

func (s stubAdminStore) ListAdminStopReports(ctx context.Context, params stopfeedback.ListAdminReportsParams) (stopfeedback.AdminReportPage, error) {
	return s.listFn(ctx, params)
}

func (s stubAdminStore) GetAdminStopReport(ctx context.Context, reportID string) (stopfeedback.AdminReportDetail, error) {
	return s.getFn(ctx, reportID)
}

func TestAdminListRejectsNonAdminActors(t *testing.T) {
	svc := stopfeedback.AdminService{Store: stubAdminStore{
		listFn: func(context.Context, stopfeedback.ListAdminReportsParams) (stopfeedback.AdminReportPage, error) {
			t.Fatal("store must not be called for non-admin actor")
			return stopfeedback.AdminReportPage{}, nil
		},
	}}
	for _, actor := range []stopfeedback.Actor{
		{AccountID: "00000000-0000-4000-8000-000000000001", Role: "member", Status: "active"},
		{AccountID: "00000000-0000-4000-8000-000000000002", Role: "business", Status: "active"},
		{AccountID: "00000000-0000-4000-8000-000000000003", Role: "admin", Status: "suspended"},
		{AccountID: "00000000-0000-4000-8000-000000000004", Role: "admin", Status: "pending"},
	} {
		if _, err := svc.List(context.Background(), actor, stopfeedback.AdminListQuery{}); !errors.Is(err, stopfeedback.ErrAdminForbidden) {
			t.Fatalf("actor %+v: err = %v, want ErrAdminForbidden", actor, err)
		}
	}
}

func TestAdminListValidatesFiltersAndPaginates(t *testing.T) {
	admin := stopfeedback.Actor{AccountID: "00000000-0000-4000-8000-000000000099", Role: "admin", Status: "active"}
	badMode := "auto"
	badUUID := "not-a-uuid"
	badReason := stopfeedback.Reason("other")
	badLimit := 51
	for _, q := range []stopfeedback.AdminListQuery{
		{Mode: &badMode},
		{ScheduleID: &badUUID},
		{RunID: &badUUID},
		{Reason: &badReason},
		{Limit: &badLimit},
	} {
		svc := stopfeedback.AdminService{Store: stubAdminStore{
			listFn: func(context.Context, stopfeedback.ListAdminReportsParams) (stopfeedback.AdminReportPage, error) {
				t.Fatal("store must not be called on invalid query")
				return stopfeedback.AdminReportPage{}, nil
			},
		}}
		if _, err := svc.List(context.Background(), admin, q); !errors.Is(err, stopfeedback.ErrInvalidQuery) {
			t.Fatalf("query %+v: err = %v, want ErrInvalidQuery", q, err)
		}
	}

	now := time.Date(2026, 12, 18, 3, 15, 0, 0, time.UTC)
	runID := "5a7b9c1d-3e5f-4a7b-9c1d-3e5f7a9b1c3d"
	limit := 1
	var captured stopfeedback.ListAdminReportsParams
	svc := stopfeedback.AdminService{Store: stubAdminStore{
		listFn: func(_ context.Context, params stopfeedback.ListAdminReportsParams) (stopfeedback.AdminReportPage, error) {
			captured = params
			return stopfeedback.AdminReportPage{
				Items: []stopfeedback.AdminReportSummary{
					{ReportID: "8e1c4a90-2d3f-4b7a-9c5e-1f8a2b3c4d5e", ReportedAt: now, OriginatingRunID: &runID},
					{ReportID: "8e1c4a90-2d3f-4b7a-9c5e-1f8a2b3c4d5f", ReportedAt: now.Add(-time.Minute)},
				},
			}, nil
		},
	}}
	mode := "agent"
	page, err := svc.List(context.Background(), admin, stopfeedback.AdminListQuery{
		Mode:  &mode,
		RunID: &runID,
		Limit: &limit,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if captured.Limit != 1 || captured.Mode == nil || *captured.Mode != "agent" || captured.RunID == nil || *captured.RunID != runID {
		t.Fatalf("captured params = %+v", captured)
	}
	if len(page.Items) != 1 || page.NextCursor == nil {
		t.Fatalf("page = %+v, want 1 item and non-nil nextCursor", page)
	}
}

func TestAdminGetInspectsRunEvidenceAndLogsRunID(t *testing.T) {
	admin := stopfeedback.Actor{AccountID: "00000000-0000-4000-8000-000000000099", Role: "admin", Status: "active"}
	member := stopfeedback.Actor{AccountID: "00000000-0000-4000-8000-000000000001", Role: "member", Status: "active"}
	reportID := "8e1c4a90-2d3f-4b7a-9c5e-1f8a2b3c4d5e"
	runID := "5a7b9c1d-3e5f-4a7b-9c1d-3e5f7a9b1c3d"

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	svc := stopfeedback.AdminService{
		Logger: logger,
		Store: stubAdminStore{
			getFn: func(_ context.Context, id string) (stopfeedback.AdminReportDetail, error) {
				if id != reportID {
					return stopfeedback.AdminReportDetail{}, stopfeedback.ErrReportNotFound
				}
				return stopfeedback.AdminReportDetail{
					Summary: stopfeedback.AdminReportSummary{
						ReportID:         reportID,
						OriginatingRunID: &runID,
					},
					RunEvidence: &stopfeedback.AgentRunEvidence{
						RunID:  runID,
						Status: "completed",
					},
				}, nil
			},
		},
	}

	if _, err := svc.Get(context.Background(), member, reportID); !errors.Is(err, stopfeedback.ErrAdminForbidden) {
		t.Fatalf("member get err = %v, want ErrAdminForbidden", err)
	}
	if _, err := svc.Get(context.Background(), admin, "not-a-uuid"); !errors.Is(err, stopfeedback.ErrReportNotFound) {
		t.Fatalf("bad uuid err = %v, want ErrReportNotFound", err)
	}
	detail, err := svc.Get(context.Background(), admin, reportID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if detail.RunEvidence == nil || detail.RunEvidence.RunID != runID {
		t.Fatalf("detail = %+v", detail)
	}
	logged := logBuf.String()
	if !strings.Contains(logged, runID) {
		t.Fatalf("expected runId %s in structured log, got %s", runID, logged)
	}
	if strings.Contains(logged, "@") || strings.Contains(logged, "cap") || strings.Contains(logged, "prompt") {
		t.Fatalf("structured log leaked sensitive terms: %s", logged)
	}
}
