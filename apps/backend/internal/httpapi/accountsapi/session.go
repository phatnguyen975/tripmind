package accountsapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const (
	sessionPath   = "/accounts/session"
	refreshCookie = "tripmind_refresh"
)

type sessionResponse struct {
	Outcome     string                 `json:"outcome"`
	AccessToken string                 `json:"accessToken"`
	ExpiresIn   int                    `json:"expiresIn"`
	Account     sessionAccountResponse `json:"account"`
}

type sessionAccountResponse struct {
	ID          string  `json:"id"`
	Role        string  `json:"role"`
	DisplayName string  `json:"displayName"`
	Email       string  `json:"email"`
	AvatarURL   *string `json:"avatarUrl"`
}

func newSessionResponse(session accounts.Session) sessionResponse {
	return sessionResponse{
		Outcome:     "signedIn",
		AccessToken: session.AccessToken,
		ExpiresIn:   int(accounts.AccessTokenLifetime.Seconds()),
		Account: sessionAccountResponse{
			ID:          session.Account.ID,
			Role:        session.Account.Role,
			DisplayName: session.Account.DisplayName,
			Email:       session.Account.Email,
			AvatarURL:   session.Account.AvatarURL,
		},
	}
}

// writeSession writes the shared sign-in payload and scoped refresh cookie.
func writeSession(c *gin.Context, session accounts.Session, now time.Time) {
	c.Header("Cache-Control", "no-store")
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     refreshCookie,
		Value:    session.RefreshToken,
		Path:     sessionPath,
		Expires:  session.RefreshExpiresAt.UTC(),
		MaxAge:   max(1, int(session.RefreshExpiresAt.Sub(now).Seconds())),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})

	c.JSON(http.StatusOK, newSessionResponse(session))
}

// clearSessionCookie expires the scoped refresh cookie after sign-out.
func clearSessionCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     refreshCookie,
		Path:     sessionPath,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

func refreshValue(c *gin.Context) string {
	cookie, _ := c.Request.Cookie(refreshCookie)
	if cookie == nil {
		return ""
	}
	return cookie.Value
}
