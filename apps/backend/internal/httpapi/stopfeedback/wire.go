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
	var group *groupRefResponse
	if r.Group != nil {
		group = &groupRefResponse{GroupID: r.Group.GroupID, Name: r.Group.Name}
	}
	return travelerStopReportResponse{
		ReportID:          r.ReportID,
		ScheduleID:        r.ScheduleID,
		Revision:          r.Revision,
		IsCurrentRevision: r.IsCurrentRevision,
		Mode:              r.Mode,
		Scope:             r.Scope,
		Group:             group,
		Stop: stopSummaryResponse{
			StopID:      r.Stop.StopID,
			DayDate:     r.Stop.DayDate,
			StartMinute: r.Stop.StartMinute,
			EndMinute:   r.Stop.EndMinute,
			Place: placeSummaryResponse{
				PlaceID:       r.Stop.Place.PlaceID,
				NameVI:        r.Stop.Place.NameVI,
				NameEN:        r.Stop.Place.NameEN,
				IndoorOutdoor: r.Stop.Place.IndoorOutdoor,
				Available:     r.Stop.Place.Available,
			},
		},
		Reason:      string(r.Reason),
		Reporter:    reporterResponse{MemberID: r.Reporter.MemberID, DisplayName: r.Reporter.DisplayName},
		IsOwnReport: r.IsOwnReport,
		ReportedAt:  r.ReportedAt.UTC(),
	}
}
