package bootstrap

import (
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	stopfeedbackapi "github.com/phatnguyen975/tripmind/backend/internal/httpapi/stopfeedback"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/stopfeedback"
)

func registerStopFeedback(router *gin.Engine, pool *pgxpool.Pool, settings accountSettings) {
	store := postgres.StopFeedback{Pool: pool}
	stopfeedbackapi.RegisterRoutes(router, stopfeedbackapi.Services{
		Authorization: accounts.Authorization{
			Tokens: accounts.NewAccessTokens(settings.accessTokenKey),
			Store:  postgres.AccountSessions{Pool: pool},
		},
		Submit: stopfeedback.Submitter{Store: store},
		List:   stopfeedback.Lister{Store: store},
		Admin:  stopfeedback.AdminService{Store: store},
	})
}
