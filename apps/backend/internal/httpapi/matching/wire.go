package matchingapi

import (
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

type consentResponse struct {
	OptedIn      bool       `json:"optedIn"`
	OptedInAt    *time.Time `json:"optedInAt"`
	HasInterests bool       `json:"hasInterests"`
}

func consentBody(s matching.ConsentState) consentResponse {
	var optedInAt *time.Time
	if s.OptedInAt != nil {
		t := s.OptedInAt.UTC()
		optedInAt = &t
	}
	return consentResponse{
		OptedIn:      s.OptedIn,
		OptedInAt:    optedInAt,
		HasInterests: s.HasInterests,
	}
}

type blockedMemberResponse struct {
	MemberID    string    `json:"memberId"`
	DisplayName string    `json:"displayName"`
	AvatarURL   *string   `json:"avatarUrl"`
	BlockedAt   time.Time `json:"blockedAt"`
}

type blockedMemberPageResponse struct {
	Items      []blockedMemberResponse `json:"items"`
	NextCursor *string                 `json:"nextCursor"`
}

func blockedMemberBody(m matching.BlockedMember) blockedMemberResponse {
	return blockedMemberResponse{
		MemberID:    m.MemberID,
		DisplayName: m.DisplayName,
		AvatarURL:   m.AvatarURL,
		BlockedAt:   m.BlockedAt.UTC(),
	}
}

func blockedMemberPageBody(p matching.BlockedMemberPage) blockedMemberPageResponse {
	items := make([]blockedMemberResponse, len(p.Items))
	for i, item := range p.Items {
		items[i] = blockedMemberBody(item)
	}
	return blockedMemberPageResponse{
		Items:      items,
		NextCursor: p.NextCursor,
	}
}

type memberReportResponse struct {
	ReportID         string    `json:"reportId"`
	ReportedMemberID string    `json:"reportedMemberId"`
	Reason           string    `json:"reason"`
	ReportedAt       time.Time `json:"reportedAt"`
}

func memberReportBody(r matching.MemberReport) memberReportResponse {
	return memberReportResponse{
		ReportID:         r.ReportID,
		ReportedMemberID: r.ReportedMemberID,
		Reason:           r.Reason,
		ReportedAt:       r.ReportedAt.UTC(),
	}
}

type accountSummaryResponse struct {
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
}

type adminMemberReportResponse struct {
	ReportID       string                 `json:"reportId"`
	Reason         string                 `json:"reason"`
	ReportedAt     time.Time              `json:"reportedAt"`
	Reporter       accountSummaryResponse `json:"reporter"`
	ReportedMember accountSummaryResponse `json:"reportedMember"`
}

type adminMemberReportPageResponse struct {
	Items      []adminMemberReportResponse `json:"items"`
	NextCursor *string                     `json:"nextCursor"`
}

func adminMemberReportBody(r matching.AdminMemberReport) adminMemberReportResponse {
	return adminMemberReportResponse{
		ReportID:   r.ReportID,
		Reason:     r.Reason,
		ReportedAt: r.ReportedAt.UTC(),
		Reporter: accountSummaryResponse{
			AccountID:   r.Reporter.AccountID,
			DisplayName: r.Reporter.DisplayName,
		},
		ReportedMember: accountSummaryResponse{
			AccountID:   r.Reported.AccountID,
			DisplayName: r.Reported.DisplayName,
		},
	}
}

func adminMemberReportPageBody(p matching.AdminMemberReportPage) adminMemberReportPageResponse {
	items := make([]adminMemberReportResponse, len(p.Items))
	for i, item := range p.Items {
		items[i] = adminMemberReportBody(item)
	}
	return adminMemberReportPageResponse{
		Items:      items,
		NextCursor: p.NextCursor,
	}
}
