package stopfeedbackapi

import (
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/stopfeedback"
)

type groupRefResponse struct {
	GroupID string `json:"groupId"`
	Name    string `json:"name"`
}

type placeSummaryResponse struct {
	PlaceID       string  `json:"placeId"`
	NameVI        string  `json:"nameVi"`
	NameEN        *string `json:"nameEn"`
	IndoorOutdoor string  `json:"indoorOutdoor"`
	Available     bool    `json:"available"`
}

type stopSummaryResponse struct {
	StopID      string               `json:"stopId"`
	DayDate     string               `json:"dayDate"`
	StartMinute int                  `json:"startMinute"`
	EndMinute   int                  `json:"endMinute"`
	Place       placeSummaryResponse `json:"place"`
}

type reporterResponse struct {
	MemberID    string `json:"memberId"`
	DisplayName string `json:"displayName"`
}

type adminReporterResponse struct {
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
}

type adminStopReportSummaryResponse struct {
	ReportID          string                `json:"reportId"`
	ScheduleID        string                `json:"scheduleId"`
	Revision          int64                 `json:"revision"`
	IsCurrentRevision bool                  `json:"isCurrentRevision"`
	Mode              string                `json:"mode"`
	Scope             string                `json:"scope"`
	Group             *groupRefResponse     `json:"group"`
	Stop              stopSummaryResponse   `json:"stop"`
	Reason            string                `json:"reason"`
	Reporter          adminReporterResponse `json:"reporter"`
	ReportedAt        time.Time             `json:"reportedAt"`
	OriginatingRunID  *string               `json:"originatingRunId"`
}

type adminStopReportDetailResponse struct {
	adminStopReportSummaryResponse
	RunEvidence *agentRunEvidenceResponse `json:"runEvidence"`
}

type agentRunEvidenceResponse struct {
	RunID             string                     `json:"runId"`
	Status            string                     `json:"status"`
	ToolAttemptCount  int                        `json:"toolAttemptCount"`
	RepairRoundsUsed  int                        `json:"repairRoundsUsed"`
	ProcessingMs      int                        `json:"processingMs"`
	ToolCalls         []agentToolCallResponse    `json:"toolCalls"`
	Repairs           []agentRepairResponse      `json:"repairs"`
	BlockedViolations []blockedViolationResponse `json:"blockedViolations"`
}

type agentToolCallResponse struct {
	EventNo        int64     `json:"eventNo"`
	StageRevision  int64     `json:"stageRevision"`
	Tool           *string   `json:"tool"`
	Origin         *string   `json:"origin"`
	ArgumentsValid *bool     `json:"argumentsValid"`
	Outcome        string    `json:"outcome"`
	RecordedAt     time.Time `json:"recordedAt"`
	DurationMs     *int64    `json:"durationMs"`
}

type agentRepairResponse struct {
	EventNo       int64     `json:"eventNo"`
	StageRevision int64     `json:"stageRevision"`
	Round         int       `json:"round"`
	Outcome       string    `json:"outcome"`
	RecordedAt    time.Time `json:"recordedAt"`
	DurationMs    *int64    `json:"durationMs"`
}

type blockedViolationResponse struct {
	EventNo *int64  `json:"eventNo"`
	Code    string  `json:"code"`
	Date    *string `json:"date"`
	PlaceID *string `json:"placeId"`
	StopID  *string `json:"stopId"`
}

func adminReportDetailBody(d stopfeedback.AdminReportDetail) adminStopReportDetailResponse {
	var ev *agentRunEvidenceResponse
	if d.RunEvidence != nil {
		toolCalls := make([]agentToolCallResponse, len(d.RunEvidence.ToolCalls))
		for i, tc := range d.RunEvidence.ToolCalls {
			toolCalls[i] = agentToolCallResponse{
				EventNo:        tc.EventNo,
				StageRevision:  tc.StageRevision,
				Tool:           tc.Tool,
				Origin:         tc.Origin,
				ArgumentsValid: tc.ArgumentsValid,
				Outcome:        tc.Outcome,
				RecordedAt:     tc.RecordedAt.UTC(),
				DurationMs:     tc.DurationMs,
			}
		}
		repairs := make([]agentRepairResponse, len(d.RunEvidence.Repairs))
		for i, rep := range d.RunEvidence.Repairs {
			repairs[i] = agentRepairResponse{
				EventNo:       rep.EventNo,
				StageRevision: rep.StageRevision,
				Round:         rep.Round,
				Outcome:       rep.Outcome,
				RecordedAt:    rep.RecordedAt.UTC(),
				DurationMs:    rep.DurationMs,
			}
		}
		violations := make([]blockedViolationResponse, len(d.RunEvidence.BlockedViolations))
		for i, v := range d.RunEvidence.BlockedViolations {
			violations[i] = blockedViolationResponse{
				EventNo: v.EventNo,
				Code:    v.Code,
				Date:    v.Date,
				PlaceID: v.PlaceID,
				StopID:  v.StopID,
			}
		}
		ev = &agentRunEvidenceResponse{
			RunID:             d.RunEvidence.RunID,
			Status:            d.RunEvidence.Status,
			ToolAttemptCount:  d.RunEvidence.ToolAttemptCount,
			RepairRoundsUsed:  d.RunEvidence.RepairRoundsUsed,
			ProcessingMs:      d.RunEvidence.ProcessingMs,
			ToolCalls:         toolCalls,
			Repairs:           repairs,
			BlockedViolations: violations,
		}
	}
	return adminStopReportDetailResponse{
		adminStopReportSummaryResponse: adminReportSummaryBody(d.Summary),
		RunEvidence:                    ev,
	}
}

func adminReportSummaryBody(r stopfeedback.AdminReportSummary) adminStopReportSummaryResponse {
	return adminStopReportSummaryResponse{
		ReportID:          r.ReportID,
		ScheduleID:        r.ScheduleID,
		Revision:          r.Revision,
		IsCurrentRevision: r.IsCurrentRevision,
		Mode:              r.Mode,
		Scope:             r.Scope,
		Group:             groupRefBody(r.Group),
		Stop:              stopSummaryBody(r.Stop),
		Reason:            string(r.Reason),
		Reporter:          adminReporterResponse{AccountID: r.Reporter.AccountID, DisplayName: r.Reporter.DisplayName},
		ReportedAt:        r.ReportedAt.UTC(),
		OriginatingRunID:  r.OriginatingRunID,
	}
}

func groupRefBody(g *stopfeedback.GroupRef) *groupRefResponse {
	if g == nil {
		return nil
	}
	return &groupRefResponse{GroupID: g.GroupID, Name: g.Name}
}

func stopSummaryBody(s stopfeedback.ReportedStop) stopSummaryResponse {
	return stopSummaryResponse{
		StopID:      s.StopID,
		DayDate:     s.DayDate,
		StartMinute: s.StartMinute,
		EndMinute:   s.EndMinute,
		Place: placeSummaryResponse{
			PlaceID:       s.Place.PlaceID,
			NameVI:        s.Place.NameVI,
			NameEN:        s.Place.NameEN,
			IndoorOutdoor: s.Place.IndoorOutdoor,
			Available:     s.Place.Available,
		},
	}
}

type travelerStopReportResponse struct {
	ReportID          string              `json:"reportId"`
	ScheduleID        string              `json:"scheduleId"`
	Revision          int64               `json:"revision"`
	IsCurrentRevision bool                `json:"isCurrentRevision"`
	Mode              string              `json:"mode"`
	Scope             string              `json:"scope"`
	Group             *groupRefResponse   `json:"group"`
	Stop              stopSummaryResponse `json:"stop"`
	Reason            string              `json:"reason"`
	Reporter          reporterResponse    `json:"reporter"`
	IsOwnReport       bool                `json:"isOwnReport"`
	ReportedAt        time.Time           `json:"reportedAt"`
}

func travelerReportBody(r stopfeedback.TravelerReport) travelerStopReportResponse {
	return travelerStopReportResponse{
		ReportID:          r.ReportID,
		ScheduleID:        r.ScheduleID,
		Revision:          r.Revision,
		IsCurrentRevision: r.IsCurrentRevision,
		Mode:              r.Mode,
		Scope:             r.Scope,
		Group:             groupRefBody(r.Group),
		Stop:              stopSummaryBody(r.Stop),
		Reason:            string(r.Reason),
		Reporter:          reporterResponse{MemberID: r.Reporter.MemberID, DisplayName: r.Reporter.DisplayName},
		IsOwnReport:       r.IsOwnReport,
		ReportedAt:        r.ReportedAt.UTC(),
	}
}
