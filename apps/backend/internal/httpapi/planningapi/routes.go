// Package planningapi registers Itinerary Planning HTTP routes and maps
// requests to planning operations. It owns the planning wire types and request
// validation but no business rules.
package planningapi

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	planningActorKey = "planningActor"
	sessionsPath     = "/planning-sessions"
)

// SessionStarter starts a Manual Mode planning session for an active member.
type SessionStarter interface {
	Start(ctx context.Context, actor planning.Actor, request planning.StartRequest) (planning.StartedSession, error)
}

// Services supplies the planning operations exposed by this package.
type Services struct {
	Authorization accounts.Authorization
	Start         SessionStarter
}

// RegisterRoutes composes every planning endpoint on the shared router.
func RegisterRoutes(router *gin.Engine, services Services) {
	registerStartSession(router, services.Authorization, services.Start)
}

// requireActiveMember authenticates the request and admits only active member
// accounts, before any session, group or schedule is looked up. The signed-in
// actor is kept for the handler; nothing in the request body can change it.
func requireActiveMember(auth accounts.Authorization) gin.HandlerFunc {
	return httpapi.RequireAuthority(auth, func(c *gin.Context, authority accounts.Authority) bool {
		actor := planning.Actor{AccountID: authority.AccountID, Role: authority.Role, Status: authority.Status}
		if !planning.Eligible(actor) {
			return false
		}
		c.Set(planningActorKey, actor)
		return true
	})
}

func actorFromContext(c *gin.Context) (planning.Actor, bool) {
	value, ok := c.Get(planningActorKey)
	if !ok {
		return planning.Actor{}, false
	}
	actor, ok := value.(planning.Actor)
	return actor, ok
}
