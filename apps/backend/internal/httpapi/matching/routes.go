// Package matchingapi registers HTTP routes for companion matching operations.
package matchingapi

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

const (
	matchingActorKey     = "matchingActor"
	consentPath          = "/matching/consent"
	blocksPath           = "/matching/blocks"
	blockMemberPath      = "/matching/blocks/:memberId"
	reportsPath          = "/matching/reports"
	adminReportsListPath = "/admin/member-reports"
	candidatesPath       = "/matching/candidates"
)

// ConsentManager manages companion matching consent for an active member.
type ConsentManager interface {
	Get(ctx context.Context, actor matching.Actor) (matching.ConsentState, error)
	OptIn(ctx context.Context, actor matching.Actor) (matching.ConsentState, error)
	OptOut(ctx context.Context, actor matching.Actor) (matching.ConsentState, error)
}

// BlockManager manages outgoing companion matching blocks for an opted-in member.
type BlockManager interface {
	Block(ctx context.Context, actor matching.Actor, targetID string) (matching.BlockResult, error)
	Unblock(ctx context.Context, actor matching.Actor, targetID string) error
	List(ctx context.Context, actor matching.Actor, query matching.ListBlocksQuery) (matching.BlockedMemberPage, error)
}

// ReportSubmitter submits immutable member reports for an opted-in member.
type ReportSubmitter interface {
	EnsureConsent(ctx context.Context, actor matching.Actor) error
	Submit(ctx context.Context, actor matching.Actor, input matching.SubmitReportInput) (matching.SubmitReportResult, error)
}

// AdminReportReader lists immutable member reports for active administrators.
type AdminReportReader interface {
	List(ctx context.Context, actor matching.Actor, query matching.AdminReportQuery) (matching.AdminMemberReportPage, error)
}

// CandidateLister lists scored Eligible Candidates for an opted-in member.
type CandidateLister interface {
	List(ctx context.Context, actor matching.Actor, query matching.ListCandidatesQuery) (matching.CandidatePage, error)
}

// Services holds the dependencies required to register Companion Matching HTTP routes.
type Services struct {
	Authorization accounts.Authorization
	Consent       ConsentManager
	Blocks        BlockManager
	Reports       ReportSubmitter
	AdminReports  AdminReportReader
	Candidates    CandidateLister
}

// RegisterRoutes registers Companion Matching routes on the shared router.
func RegisterRoutes(router *gin.Engine, services Services) {
	if services.Consent != nil {
		registerConsentRoutes(router, services.Authorization, services.Consent)
	}
	if services.Blocks != nil {
		registerBlockRoutes(router, services.Authorization, services.Blocks)
	}
	if services.Reports != nil {
		registerReportRoutes(router, services.Authorization, services.Reports)
	}
	if services.AdminReports != nil {
		registerAdminReportRoutes(router, services.Authorization, services.AdminReports)
	}
	if services.Candidates != nil {
		registerCandidateRoutes(router, services.Authorization, services.Candidates)
	}
}

func requireActiveMember(auth accounts.Authorization) gin.HandlerFunc {
	return requireRole(auth, "member")
}

func requireRole(auth accounts.Authorization, role string) gin.HandlerFunc {
	return httpapi.RequireAuthority(auth, func(c *gin.Context, authority accounts.Authority) bool {
		actor := matching.Actor{
			AccountID: authority.AccountID,
			Role:      authority.Role,
			Status:    authority.Status,
		}
		if actor.Role != role || actor.Status != "active" {
			return false
		}
		c.Set(matchingActorKey, actor)
		return true
	})
}

func actorFromContext(c *gin.Context) (matching.Actor, bool) {
	value, ok := c.Get(matchingActorKey)
	if !ok {
		return matching.Actor{}, false
	}
	actor, ok := value.(matching.Actor)
	return actor, ok
}
