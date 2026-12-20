package bootstrap

import (
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	matchingapi "github.com/phatnguyen975/tripmind/backend/internal/httpapi/matching"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

func registerMatching(router *gin.Engine, pool *pgxpool.Pool, settings accountSettings) {
	store := postgres.Matching{Pool: pool}
	matchingapi.RegisterRoutes(router, matchingapi.Services{
		Authorization: accounts.Authorization{
			Tokens: accounts.NewAccessTokens(settings.accessTokenKey),
			Store:  postgres.AccountSessions{Pool: pool},
		},
		Consent:      matching.ConsentService{Store: store},
		Blocks:       matching.BlockService{Store: store},
		Reports:      matching.ReportService{Store: store},
		AdminReports: matching.AdminReportService{Store: store},
		// No matching model is configured yet, so scored pages are unavailable.
		Candidates: matching.CandidateService{Store: store, Scorer: matching.UnavailableScorer{}},
	})
}
