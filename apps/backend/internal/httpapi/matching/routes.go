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
)

// ConsentManager manages companion matching consent for an active member.
type ConsentManager interface {
	Get(ctx context.Context, actor matching.Actor) (matching.ConsentState, error)
	OptIn(ctx context.Context, actor matching.Actor) (matching.ConsentState, error)
	OptOut(ctx context.Context, actor matching.Actor) (matching.ConsentState, error)
}

// Services holds the dependencies required to register Companion Matching HTTP routes.
type Services struct {
	Authorization accounts.Authorization
	Consent       ConsentManager
}

// RegisterRoutes registers Companion Matching routes on the shared router.
func RegisterRoutes(router *gin.Engine, services Services) {
	if services.Consent != nil {
		registerConsentRoutes(router, services.Authorization, services.Consent)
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
