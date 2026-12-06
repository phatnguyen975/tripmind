package bootstrap

import (
	"context"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/groupsapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

// loadGroupSettings validates the optional invitation attempt limits before the
// server opens PostgreSQL. An unset value takes its default; a set value that
// is empty or out of range stops startup with an error that names the setting.
func loadGroupSettings(get config.Settings) (config.GroupInvitationAttempts, error) {
	attempts, err := get.GroupInvitationAttempts()
	if err != nil {
		return config.GroupInvitationAttempts{}, fmt.Errorf("configure group invitations: %w", err)
	}
	return attempts, nil
}

// registerGroups binds the group adapters and operations to the group HTTP
// routes. Groups have no setting that enables them: they are registered
// together with accounts, whose access tokens and account records they depend
// on, so the health-only configuration and a server without account settings
// expose no group route. Their optional invitation limits are validated with
// the account settings. It also starts the background cleanup of ended
// invitation attempt windows and returns the function that stops it.
func registerGroups(ctx context.Context, router *gin.Engine, pool *pgxpool.Pool, settings accountSettings, attempts config.GroupInvitationAttempts) func() {
	groupsapi.RegisterRoutes(router, groupServices(pool, settings, attempts))
	return startInvitationAttemptCleanup(ctx, postgres.InvitationAttemptCleaner{Pool: pool, Window: attempts.Window})
}

// groupServices composes the group operations. The preview and join always get
// the per-account attempt limiter, so no route runs unlimited.
func groupServices(pool *pgxpool.Pool, settings accountSettings, attempts config.GroupInvitationAttempts) groupsapi.Services {
	store := postgres.TravelGroups{Pool: pool}
	limiter := groups.InvitationAttemptLimit{Store: store, Policy: groups.InvitationAttemptPolicy{
		Window: attempts.Window, PreviewMax: attempts.PreviewMax, JoinMax: attempts.JoinMax,
	}}
	return groupsapi.Services{
		Authorization: accounts.Authorization{
			Tokens: accounts.NewAccessTokens(settings.accessTokenKey),
			Store:  postgres.AccountSessions{Pool: pool},
		},
		Create:            groups.GroupCreation{Store: store},
		View:              groups.GroupView{Store: store},
		TripParticipants:  groups.GroupTripParticipants{Store: store},
		List:              groups.GroupList{Store: store},
		Update:            groups.GroupUpdate{Store: store},
		MyCap:             groups.GroupMyCap{Store: store},
		IssueInvitation:   groups.InvitationIssue{Store: store},
		InvitationStatus:  groups.InvitationStatusRead{Store: store},
		RevokeInvitation:  groups.InvitationRevoke{Store: store},
		PreviewInvitation: groups.InvitationPreview{Store: store, Attempts: limiter},
		AcceptInvitation:  groups.InvitationJoin{Store: store, Attempts: limiter},
	}
}
