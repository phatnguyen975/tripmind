package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const registrationPath = "/accounts/registrations"

type registrationStarter interface {
	Start(context.Context, accounts.RegistrationInput, time.Time) (accounts.RegistrationResult, error)
}

func RegisterRegistration(router *gin.Engine, service registrationStarter) {
	router.POST(registrationPath, func(c *gin.Context) {
		input, ok := readRegistration(c)
		if !ok {
			return
		}
		result, err := service.Start(c.Request.Context(), input, time.Now())
		switch {
		case errors.Is(err, accounts.ErrRegistrationUnavailable):
			accountProblem(c, http.StatusConflict, "registration-unavailable", "Registration is unavailable for this address", "Use sign-in for an existing account or resume verification from the original tab.")
		case errors.Is(err, accounts.ErrRegistrationRateLimited):
			var retry interface{ RetryAfterSeconds() int }
			if errors.As(err, &retry) {
				c.Header("Retry-After", strconv.Itoa(retry.RetryAfterSeconds()))
			}
			accountProblem(c, http.StatusTooManyRequests, "rate-limited", "Try again later", "Wait before trying again.")
		case err != nil:
			writeAccountInternalError(c)
		default:
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusAccepted, result)
		}
	})
}

func readRegistration(c *gin.Context) (accounts.RegistrationInput, bool) {
	fields, object, ok := readJSONObject(c)
	if !ok {
		return accounts.RegistrationInput{}, false
	}

	issues := []requestFieldIssue{}
	if !object {
		issues = append(issues, requestFieldIssue{Pointer: "", Code: "invalid", Message: "Send a JSON object."})
		fields = map[string]json.RawMessage{}
	}
	read := func(name string, maximum int, message string) (string, bool) {
		value, exists := fields[name]
		if !exists {
			issues = append(issues, requestFieldIssue{Pointer: "/" + name, Code: "required", Message: message})
			return "", false
		}
		var out string
		if json.Unmarshal(value, &out) != nil || string(value) == "null" {
			issues = append(issues, requestFieldIssue{Pointer: "/" + name, Code: "invalid", Message: message})
			return "", false
		}
		if utf8.RuneCountInString(out) > maximum {
			issues = append(issues, requestFieldIssue{Pointer: "/" + name, Code: "tooLong", Message: message})
			return out, false
		}
		return out, true
	}
	name, nameTypeOK := read("displayName", accounts.RegistrationNameMaxLength, "Enter your display name.")
	if nameTypeOK && !accounts.ValidRegistrationDisplayName(name) {
		issues = append(issues, requestFieldIssue{Pointer: "/displayName", Code: "invalid", Message: "Enter your display name."})
	}
	email, emailTypeOK := read("email", accounts.RegistrationEmailMaxLength, "Enter a valid email address.")
	if emailTypeOK && accounts.CanonicalRegistrationEmail(email) == "" {
		issues = append(issues, requestFieldIssue{Pointer: "/email", Code: "invalid", Message: "Enter a valid email address."})
	}
	password, passwordTypeOK := read("password", 128, "Use eight or more characters with uppercase, lowercase, a digit and a special character.")
	if passwordTypeOK && !accounts.ValidNewPassword(password) {
		issues = append(issues, requestFieldIssue{Pointer: "/password", Code: "weakPassword", Message: "Use eight or more characters with uppercase, lowercase, a digit and a special character."})
	}
	issues = append(issues, unknownFieldIssues(fields, "displayName", "email", "password")...)
	if len(issues) != 0 {
		writeInvalidInputProblem(c, issues)
		return accounts.RegistrationInput{}, false
	}
	return accounts.RegistrationInput{DisplayName: name, Email: email, Password: password}, true
}
