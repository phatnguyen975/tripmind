package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const (
	sessionPath   = "/accounts/session"
	refreshCookie = "tripmind_refresh"
)

type passwordSigner interface {
	SignIn(context.Context, string, string, time.Time) (accounts.Session, error)
}

func RegisterPasswordSignIn(router *gin.Engine, origin string, service passwordSigner) {
	router.POST(sessionPath, trustedOrigin(origin), attemptLimit(10), func(c *gin.Context) {
		email, password, ok := readSignIn(c)
		if !ok {
			return
		}
		now := time.Now()
		session, err := service.SignIn(c.Request.Context(), email, password, now)
		switch {
		case errors.Is(err, accounts.ErrSignInRejected):
			accountProblem(c, http.StatusUnauthorized, "sign-in-rejected", "Sign-in could not be completed", "Check your credentials or use password recovery if available.")
		case err != nil:
			writeAccountInternalError(c)
		default:
			writeSession(c, session, now)
		}
	})
}

func accountProblem(c *gin.Context, status int, kind, title, detail string) {
	writeProblem(c, status, gin.H{"type": "urn:tripmind:problem:" + kind, "title": title, "detail": detail})
}

func writeAccountInternalError(c *gin.Context) {
	accountProblem(c, http.StatusInternalServerError, "internal-error",
		"The request could not be completed", "TripMind could not complete the request. Try again later.")
}

func readSignIn(c *gin.Context) (string, string, bool) {
	fields, object, ok := readJSONObject(c)
	if !ok {
		return "", "", false
	}
	issues := []requestFieldIssue{}
	if !object {
		issues = append(issues, requestFieldIssue{Pointer: "", Code: "invalid", Message: "Send a JSON object."})
		fields = map[string]json.RawMessage{}
	}

	read := func(name string, maxChars int, valid func(string) bool, message string) string {
		value, exists := fields[name]
		var out string
		switch {
		case !exists:
			issues = append(issues, requestFieldIssue{Pointer: "/" + name, Code: "required", Message: message})
		case json.Unmarshal(value, &out) != nil || string(value) == "null":
			issues = append(issues, requestFieldIssue{Pointer: "/" + name, Code: "invalid", Message: message})
		case utf8.RuneCountInString(out) > maxChars:
			issues = append(issues, requestFieldIssue{Pointer: "/" + name, Code: "tooLong", Message: message})
		case !valid(out):
			issues = append(issues, requestFieldIssue{Pointer: "/" + name, Code: "invalid", Message: message})
		}
		return out
	}

	email := read("email", 254, validContactEmail, "Enter a valid email address.")
	password := read("password", 8192, func(s string) bool { return s != "" }, "Enter your existing password.")

	issues = append(issues, unknownFieldIssues(fields, "email", "password")...)

	if len(issues) != 0 {
		writeInvalidInputProblem(c, issues)
		return "", "", false
	}

	return email, password, true
}

func validContactEmail(raw string) bool {
	address, err := mail.ParseAddress(raw)
	return err == nil && address.Name == "" && address.Address == raw
}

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

	c.JSON(http.StatusOK, gin.H{
		"outcome":     "signedIn",
		"accessToken": session.AccessToken,
		"expiresIn":   int(accounts.AccessTokenLifetime.Seconds()),
		"account": gin.H{
			"id":          session.Account.ID,
			"role":        session.Account.Role,
			"displayName": session.Account.DisplayName,
			"avatarUrl":   session.Account.AvatarURL,
		},
	})
}

func attemptLimit(maxAttempts int) gin.HandlerFunc {
	var mu sync.Mutex
	attempts := make(map[string]int)
	var reset time.Time
	return func(c *gin.Context) {
		now := time.Now()
		peer := c.RemoteIP()

		mu.Lock()
		if !now.Before(reset) {
			clear(attempts)
			reset = now.Add(time.Minute)
		}
		// Bound memory even when the peer population is large.
		used, exists := attempts[peer]
		allowed := used < maxAttempts && (exists || len(attempts) < 10000)
		if allowed {
			attempts[peer]++
		}
		retryAfter := 1 + int(reset.Sub(now)/time.Second)
		mu.Unlock()

		if !allowed {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			accountProblem(c, http.StatusTooManyRequests, "rate-limited", "Try again later", "Wait before trying again.")
			return
		}

		c.Next()
	}
}
