package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const registrationPath = "/accounts/registrations"

const registrationBodyLimit = 128 << 10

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

type registrationResender interface {
	Resend(context.Context, string, time.Time) (accounts.RegistrationResult, error)
}

func RegisterRegistrationResend(router *gin.Engine, service registrationResender) {
	router.POST("/accounts/registrations/resend", func(c *gin.Context) {
		mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || mediaType != "application/json" {
			accountProblem(c, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type", "Send an application/json request body.")
			return
		}
		body := http.MaxBytesReader(c.Writer, c.Request.Body, registrationBodyLimit)
		decoder := json.NewDecoder(body)
		var fields map[string]json.RawMessage
		if decoder.Decode(&fields) != nil || fields == nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
			accountProblem(c, http.StatusBadRequest, "invalid-json", "Invalid JSON request", "Send a valid JSON request body and try again.")
			return
		}
		ref, ok := fields["registrationRef"]
		var reference string
		if ok && json.Unmarshal(ref, &reference) == nil && len(reference) > 0 && len(reference) <= 512 && len(fields) == 1 {
			// Continue with the opaque reference after validating its bounded shape.
		} else {
			writeProblem(c, http.StatusUnprocessableEntity, gin.H{"type": "urn:tripmind:problem:invalid-input", "title": "Invalid request fields", "detail": "Correct the listed fields and try again.", "errors": []gin.H{{"pointer": "/registrationRef", "code": "invalid", "message": "Resume registration from the original tab or start again."}}})
			return
		}
		result, err := service.Resend(c.Request.Context(), reference, time.Now())
		switch {
		case errors.Is(err, accounts.ErrInvalidRegistrationReference):
			accountProblem(c, http.StatusUnprocessableEntity, "registration-unavailable", "Registration cannot be resumed", "Use sign-in for an existing account or resume verification from the original tab.")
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
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mediaType != "application/json" {
		accountProblem(c, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type", "Send an application/json request body.")
		return accounts.RegistrationInput{}, false
	}
	body := http.MaxBytesReader(c.Writer, c.Request.Body, registrationBodyLimit)
	decoder := json.NewDecoder(body)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		accountProblem(c, http.StatusBadRequest, "invalid-json", "Invalid JSON request", "Send a valid JSON request body and try again.")
		return accounts.RegistrationInput{}, false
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
		fields = map[string]json.RawMessage{}
	}
	read := func(name string, maximum int, message string) (string, bool) {
		value, exists := fields[name]
		if !exists {
			issues = append(issues, fieldIssue{"/" + name, "required", message})
			return "", false
		}
		var out string
		if json.Unmarshal(value, &out) != nil || string(value) == "null" {
			issues = append(issues, fieldIssue{"/" + name, "invalid", message})
			return "", false
		}
		if utf8.RuneCountInString(out) > maximum {
			issues = append(issues, fieldIssue{"/" + name, "tooLong", message})
			return out, false
		}
		return out, true
	}
	name, nameTypeOK := read("displayName", accounts.RegistrationNameMaxLength, "Enter your display name.")
	if nameTypeOK && !accounts.ValidRegistrationDisplayName(name) {
		issues = append(issues, fieldIssue{"/displayName", "invalid", "Enter your display name."})
	}
	email, emailTypeOK := read("email", accounts.RegistrationEmailMaxLength, "Enter a valid email address.")
	if emailTypeOK && accounts.CanonicalRegistrationEmail(email) == "" {
		issues = append(issues, fieldIssue{"/email", "invalid", "Enter a valid email address."})
	}
	password, passwordTypeOK := read("password", 128, "Use eight or more characters with uppercase, lowercase, a digit and a special character.")
	if passwordTypeOK && !accounts.ValidNewPassword(password) {
		issues = append(issues, fieldIssue{"/password", "weakPassword", "Use eight or more characters with uppercase, lowercase, a digit and a special character."})
	}
	var unknown []string
	for name := range fields {
		if name != "displayName" && name != "email" && name != "password" {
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
		return accounts.RegistrationInput{}, false
	}
	return accounts.RegistrationInput{DisplayName: name, Email: email, Password: password}, true
}
