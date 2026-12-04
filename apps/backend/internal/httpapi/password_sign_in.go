package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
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
