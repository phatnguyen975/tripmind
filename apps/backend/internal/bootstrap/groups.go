package bootstrap

import (
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/groupsapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

// registerGroups binds the group adapters and operations to the group HTTP
// routes. Groups have no setting of their own: they are registered together
// with accounts, whose access tokens and account records they depend on, so
// the health-only configuration and a server without account settings expose
// no group route.
func registerGroups(router *gin.Engine, pool *pgxpool.Pool, settings accountSettings) {
	groupsapi.RegisterRoutes(router, groupsapi.Services{
		Authorization: accounts.Authorization{
			Tokens: accounts.NewAccessTokens(settings.accessTokenKey),
			Store:  postgres.AccountSessions{Pool: pool},
		},
		Create:            groups.GroupCreation{Store: postgres.TravelGroups{Pool: pool}},
		View:              groups.GroupView{Store: postgres.TravelGroups{Pool: pool}},
		List:              groups.GroupList{Store: postgres.TravelGroups{Pool: pool}},
		Update:            groups.GroupUpdate{Store: postgres.TravelGroups{Pool: pool}},
		MyCap:             groups.GroupMyCap{Store: postgres.TravelGroups{Pool: pool}},
		IssueInvitation:   groups.InvitationIssue{Store: postgres.TravelGroups{Pool: pool}},
		InvitationStatus:  groups.InvitationStatusRead{Store: postgres.TravelGroups{Pool: pool}},
		RevokeInvitation:  groups.InvitationRevoke{Store: postgres.TravelGroups{Pool: pool}},
		PreviewInvitation: groups.InvitationPreview{Store: postgres.TravelGroups{Pool: pool}},
		AcceptInvitation:  groups.InvitationJoin{Store: postgres.TravelGroups{Pool: pool}},
	})
}
