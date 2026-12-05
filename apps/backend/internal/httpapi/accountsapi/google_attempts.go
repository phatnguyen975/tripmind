package accountsapi

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const googleAttemptsPath = "/accounts/session/google/attempts"

// GoogleAttemptPreparer issues a nonce-bound popup attempt.
type GoogleAttemptPreparer interface {
	Prepare(context.Context, time.Time) (accounts.GoogleAttemptResult, error)
}

type googleAttemptResponse struct {
	AttemptRef string    `json:"attemptRef"`
	Nonce      string    `json:"nonce"`
	ExpiresAt  time.Time `json:"expiresAt"`
}

func registerGoogleAttempts(router *gin.Engine, origin string, service GoogleAttemptPreparer) {
	router.POST(googleAttemptsPath, httpapi.TrustedOrigin(origin), httpapi.AttemptLimit(10), func(c *gin.Context) {
		result, err := service.Prepare(c.Request.Context(), time.Now())
		if err != nil {
			httpapi.WriteInternalError(c)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusCreated, googleAttemptResponse{
			AttemptRef: result.AttemptRef, Nonce: result.Nonce, ExpiresAt: result.ExpiresAt,
		})
	})
}
