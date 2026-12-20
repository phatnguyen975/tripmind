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

// SessionReader lists, reads, evaluates and cancels the signed-in creator's
// sessions.
type SessionReader interface {
	List(ctx context.Context, actor planning.Actor, query planning.ListQuery) (planning.SessionPage, error)
	Get(ctx context.Context, actor planning.Actor, sessionID string, language planning.Language) (planning.Session, error)
	Evaluate(ctx context.Context, actor planning.Actor, sessionID string, language planning.Language) (planning.SessionEvaluation, error)
	Cancel(ctx context.Context, actor planning.Actor, sessionID string, language planning.Language) (planning.Session, error)
	ReplaceDraft(ctx context.Context, actor planning.Actor, sessionID string, request planning.DraftEditRequest) (planning.Session, error)
	ChangeInputs(ctx context.Context, actor planning.Actor, sessionID string, change planning.InputsChange) (planning.Session, error)
}

// Services supplies the planning operations exposed by this package. An
// operation that is not supplied has no route.
type Services struct {
	Authorization    accounts.Authorization
	Start            SessionStarter
	Sessions         SessionReader
	AgentSnapshots   *planning.AgentSnapshots
	AgentAllowance   AgentAllowanceGetter
	AgentUsageLimits AgentUsageLimitsManager
	AgentStart       AgentStarter
	// AgentProgress follows the saved progress of a run for its stream; the
	// route supplies Access from the request. Without it a run has no stream.
	AgentProgress *planning.AgentProgressFollower
	// AgentStreams bounds those streams; the zero value uses the defaults.
	AgentStreams AgentStreamBounds
	// AgentReadMetrics counts streams and snapshot reads; the zero value
	// records nothing.
	AgentReadMetrics AgentReadMetrics
	// AgentProposals reads checked proposals. Without it the proposal of a run
	// has no route.
	AgentProposals *planning.AgentProposals
	// AgentResults reads generated results. Without it the result of a run has
	// no route.
	AgentResults *planning.AgentResults
	// AgentAdoptions opens a checked result as the draft. Without it a result
	// cannot be adopted.
	AgentAdoptions *planning.AgentResultAdoptions
	// AgentSelections saves pins and removals. Without it a selection cannot
	// be edited.
	AgentSelections *planning.AgentSelections
	// AgentConfirmations seals a selection and queues generation. Without it
	// no generation can be queued.
	AgentConfirmations *planning.AgentConfirmations
	// Schedules saves reviewed drafts. Without it POST /schedules has no route.
	Schedules ScheduleSaver
	// ScheduleViews reads saved schedules. Without it GET /schedules/{scheduleId}
	// has no route.
	ScheduleViews ScheduleViewer
	// ScheduleList lists the saved schedules the requester can read. Without it
	// GET /schedules has no route.
	ScheduleList ScheduleLister
	// SharedScheduleEvaluations evaluates proposed updates to saved group
	// schedules. Without it POST /schedules/{scheduleId}/evaluation has no route.
	SharedScheduleEvaluations SharedScheduleEvaluator
	// SharedScheduleUpdates atomically accepts reviewed updates to saved group
	// schedules. Without it PATCH /schedules/{scheduleId} has no route.
	SharedScheduleUpdates SharedScheduleUpdater
}

// RegisterRoutes composes every planning endpoint on the shared router.
func RegisterRoutes(router *gin.Engine, services Services) {
	registerStartSession(router, services.Authorization, services.Start)
	if services.Sessions != nil {
		registerSessionReads(router, services.Authorization, services.Sessions)
	}
	if services.AgentSnapshots != nil {
		registerAgentSnapshot(router, services.Authorization, *services.AgentSnapshots, services.AgentReadMetrics)
	}
	if services.AgentAllowance != nil {
		registerAgentAllowance(router, services.Authorization, services.AgentAllowance)
	}
	if services.AgentUsageLimits != nil {
		registerAdminAgentUsageLimits(router, services.Authorization, services.AgentUsageLimits)
	}
	if services.AgentProgress != nil {
		registerAgentStream(router, services.Authorization, *services.AgentProgress, services.AgentStreams, services.AgentReadMetrics)
	}
	if services.AgentProposals != nil {
		registerAgentProposal(router, services.Authorization, *services.AgentProposals)
	}
	if services.AgentResults != nil {
		registerAgentResult(router, services.Authorization, *services.AgentResults)
	}
	if services.AgentAdoptions != nil {
		registerAgentAdoption(router, services.Authorization, *services.AgentAdoptions)
	}
	if services.AgentSelections != nil {
		registerAgentSelection(router, services.Authorization, *services.AgentSelections)
	}
	if services.AgentConfirmations != nil {
		registerAgentConfirmation(router, services.Authorization, *services.AgentConfirmations)
	}
	if services.AgentStart != nil && services.Sessions != nil {
		registerAgentStart(router, services.Authorization, services.AgentStart, services.Sessions)
	}
	if services.Schedules != nil {
		registerSaveSchedule(router, services.Authorization, services.Schedules)
	}
	if services.ScheduleList != nil {
		registerListSchedules(router, services.Authorization, services.ScheduleList)
	}
	if services.ScheduleViews != nil {
		registerViewSchedule(router, services.Authorization, services.ScheduleViews)
	}
	if services.SharedScheduleEvaluations != nil {
		registerEvaluateSharedSchedule(router, services.Authorization, services.SharedScheduleEvaluations)
	}
	if services.SharedScheduleUpdates != nil {
		registerUpdateSharedSchedule(router, services.Authorization, services.SharedScheduleUpdates)
	}
}

// requireActiveMember authenticates the request and admits only active member
// accounts, before any session, group or schedule is looked up. The signed-in
// actor is kept for the handler; nothing in the request body can change it.
func requireActiveMember(auth accounts.Authorization) gin.HandlerFunc {
	return httpapi.RequireAuthority(auth, func(c *gin.Context, authority accounts.Authority) bool {
		actor := actorOf(authority)
		if !planning.Eligible(actor) {
			return false
		}
		c.Set(planningActorKey, actor)
		return true
	})
}

// actorOf is the planning actor of an authenticated account.
func actorOf(authority accounts.Authority) planning.Actor {
	return planning.Actor{AccountID: authority.AccountID, Role: authority.Role, Status: authority.Status}
}

func actorFromContext(c *gin.Context) (planning.Actor, bool) {
	value, ok := c.Get(planningActorKey)
	if !ok {
		return planning.Actor{}, false
	}
	actor, ok := value.(planning.Actor)
	return actor, ok
}
