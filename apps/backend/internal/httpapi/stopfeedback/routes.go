// Package stopfeedbackapi registers HTTP routes for traveler stop-report operations.
package stopfeedbackapi

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/stopfeedback"
)

const (
	stopFeedbackActorKey = "stopFeedbackActor"
	scheduleReportsPath  = "/schedules/:scheduleId/stop-reports"
	myReportsPath        = "/stop-reports"
	adminReportsPath     = "/admin/stop-reports"
	adminReportPath      = "/admin/stop-reports/:reportId"
)

// ReportSubmitter submits an immutable stop report for an active member.
type ReportSubmitter interface {
	Submit(ctx context.Context, actor stopfeedback.Actor, input stopfeedback.SubmitInput) (stopfeedback.TravelerReport, error)
}

// ReportLister lists authorized traveler stop reports.
type ReportLister interface {
	ListMy(ctx context.Context, actor stopfeedback.Actor, query stopfeedback.ListMyQuery) (stopfeedback.ReportPage, error)
	ListForSchedule(ctx context.Context, actor stopfeedback.Actor, query stopfeedback.ListScheduleQuery) (stopfeedback.ReportPage, error)
}

// AdminReportReader reads administrator stop-report lists and details.
type AdminReportReader interface {
	List(ctx context.Context, actor stopfeedback.Actor, query stopfeedback.AdminListQuery) (stopfeedback.AdminReportPage, error)
	Get(ctx context.Context, actor stopfeedback.Actor, reportID string) (stopfeedback.AdminReportDetail, error)
}

// Services holds the dependencies required to register Stop Feedback HTTP routes.
type Services struct {
	Authorization accounts.Authorization
	Submit        ReportSubmitter
	List          ReportLister
	Admin         AdminReportReader
}

// RegisterRoutes registers Stop Feedback routes on the shared router.
func RegisterRoutes(router *gin.Engine, services Services) {
	if services.Submit != nil {
		registerSubmitStopReport(router, services.Authorization, services.Submit)
	}
	if services.List != nil {
		registerListMyStopReports(router, services.Authorization, services.List)
		registerListScheduleStopReports(router, services.Authorization, services.List)
	}
	if services.Admin != nil {
		registerListAdminStopReports(router, services.Authorization, services.Admin)
		registerGetAdminStopReport(router, services.Authorization, services.Admin)
	}
}

func requireActiveMember(auth accounts.Authorization) gin.HandlerFunc {
	return requireRole(auth, "member")
}

func requireActiveAdmin(auth accounts.Authorization) gin.HandlerFunc {
	return requireRole(auth, "admin")
}

func requireRole(auth accounts.Authorization, role string) gin.HandlerFunc {
	return httpapi.RequireAuthority(auth, func(c *gin.Context, authority accounts.Authority) bool {
		actor := stopfeedback.Actor{
			AccountID: authority.AccountID,
			Role:      authority.Role,
			Status:    authority.Status,
		}
		if actor.Role != role || actor.Status != "active" {
			return false
		}
		c.Set(stopFeedbackActorKey, actor)
		return true
	})
}

func actorFromContext(c *gin.Context) (stopfeedback.Actor, bool) {
	value, ok := c.Get(stopFeedbackActorKey)
	if !ok {
		return stopfeedback.Actor{}, false
	}
	actor, ok := value.(stopfeedback.Actor)
	return actor, ok
}
