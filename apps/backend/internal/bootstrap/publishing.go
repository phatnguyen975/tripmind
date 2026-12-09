package bootstrap

import (
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/publishingapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

// registerPublishing binds the PostgreSQL publishing adapter and the member
// operations to the Moments and Reactions routes. Like groups, the routes have
// no setting of their own: they are registered together with accounts, whose
// access tokens and account records they depend on, so the health-only
// configuration exposes none.
func registerPublishing(router *gin.Engine, pool *pgxpool.Pool, settings accountSettings) {
	store := postgres.Publishing{Pool: pool}
	publishingapi.RegisterRoutes(router, publishingapi.Services{
		Authorization: accounts.Authorization{
			Tokens: accounts.NewAccessTokens(settings.accessTokenKey),
			Store:  postgres.AccountSessions{Pool: pool},
		},
		Publish:       publishing.MomentPublisher{Store: store},
		Edit:          publishing.MomentEditor{Store: store},
		Withdraw:      publishing.MomentWithdrawer{Store: store},
		Read:          publishing.PostReader{Store: store},
		Feed:          publishing.FeedReader{Store: store},
		Like:          publishing.PostLiker{Store: store},
		AddComment:    publishing.CommentAdder{Store: store},
		ListComments:  publishing.CommentLister{Store: store},
		DeleteComment: publishing.CommentDeleter{Store: store},
	})
}
