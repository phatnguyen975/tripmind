package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"sort"
	"strconv"
	"strings"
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
	mediaType, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if mediaType != "application/json" {
		accountProblem(c, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type", "Send an application/json request body.")
		return "", "", false
	}

	// A JSON-escaped supplementary code point can occupy twelve bytes.
	body := http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	decoder := json.NewDecoder(body)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		accountProblem(c, http.StatusBadRequest, "invalid-json", "Invalid JSON request", "Send a valid JSON request body and try again.")
		return "", "", false
	}

	type fieldIssue struct {
		Pointer string `json:"pointer"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	var fields map[string]json.RawMessage
	issues := []fieldIssue{}
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		issues = append(issues, fieldIssue{"", "invalid", "Send a JSON object."})
	}

	read := func(name string, maxChars int, valid func(string) bool, message string) string {
		value, exists := fields[name]
		var out string
		switch {
		case !exists:
			issues = append(issues, fieldIssue{"/" + name, "required", message})
		case json.Unmarshal(value, &out) != nil || string(value) == "null":
			issues = append(issues, fieldIssue{"/" + name, "invalid", message})
		case utf8.RuneCountInString(out) > maxChars:
			issues = append(issues, fieldIssue{"/" + name, "tooLong", message})
		case !valid(out):
			issues = append(issues, fieldIssue{"/" + name, "invalid", message})
		}
		return out
	}

	email := read("email", 254, validContactEmail, "Enter a valid email address.")
	password := read("password", 8192, func(s string) bool { return s != "" }, "Enter your existing password.")

	var unknown []string
	for name := range fields {
		if name != "email" && name != "password" {
			unknown = append(unknown, name)
		}
	}
	sort.Strings(unknown)
	for _, name := range unknown {
		pointer := strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
		issues = append(issues, fieldIssue{"/" + pointer, "invalid", "Remove this unsupported field."})
	}

	if len(issues) != 0 {
		writeProblem(c, http.StatusUnprocessableEntity, gin.H{
			"type": "urn:tripmind:problem:invalid-input", "title": "Invalid request fields",
			"detail": "Correct the listed fields and try again.", "errors": issues,
		})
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
