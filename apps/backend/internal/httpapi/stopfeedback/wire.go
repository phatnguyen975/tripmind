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
