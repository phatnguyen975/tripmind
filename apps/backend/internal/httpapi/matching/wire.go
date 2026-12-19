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
