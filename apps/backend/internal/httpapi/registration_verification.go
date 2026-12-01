package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

type registrationVerifier interface {
	Verify(context.Context, accounts.RegistrationVerificationInput, time.Time) (accounts.Session, error)
}

const registrationVerificationPath = "/accounts/registrations/verification"

type registrationVerificationIssue struct {
	Pointer string
	Code    string
	Message string
}

func RegisterRegistrationVerification(router *gin.Engine, origin string, service registrationVerifier) {
	router.POST(registrationVerificationPath, trustedOrigin(origin), attemptLimit(10), func(c *gin.Context) {
		input, ok := readRegistrationVerification(c)
		if !ok {
			return
		}
		now := time.Now()
		session, err := service.Verify(c.Request.Context(), input, now)
		switch {
		case errors.Is(err, accounts.ErrRegistrationVerificationRejected):
			accountProblem(c, http.StatusUnprocessableEntity, "verification-rejected", "Verification could not be completed", "Use the latest code and required sign-in proof. Request a new code if it has expired.")
		case errors.Is(err, accounts.ErrInvalidNewPassword):
			writeProblem(c, http.StatusUnprocessableEntity, gin.H{
				"type": "urn:tripmind:problem:invalid-input", "title": "Invalid request fields",
				"detail": "Correct the listed fields and try again.", "errors": []gin.H{{
					"pointer": "/password", "code": "invalid",
					"message": "Use eight or more characters with uppercase, lowercase, a digit and a special character.",
				}},
			})
		case err != nil:
			writeAccountInternalError(c)
		default:
			writeSession(c, session, now)
		}
	})
}

func readRegistrationVerification(c *gin.Context) (accounts.RegistrationVerificationInput, bool) {
	if !requireJSON(c) {
		return accounts.RegistrationVerificationInput{}, false
	}
	body := http.MaxBytesReader(c.Writer, c.Request.Body, registrationBodyLimit)
	decoder := json.NewDecoder(body)
	var raw json.RawMessage
	if decoder.Decode(&raw) != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		accountProblem(c, http.StatusBadRequest, "invalid-json", "Invalid JSON request", "Send a valid JSON request body and try again.")
		return accounts.RegistrationVerificationInput{}, false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		writeRegistrationVerificationFields(c, []registrationVerificationIssue{{Pointer: "", Code: "invalid", Message: "Send a JSON object."}})
		return accounts.RegistrationVerificationInput{}, false
	}

	methodRaw, exists := fields["method"]
	var method string
	if !exists || json.Unmarshal(methodRaw, &method) != nil || string(methodRaw) == "null" ||
		(method != accounts.RegistrationMethodPassword && method != accounts.RegistrationMethodGoogle) {
		writeRegistrationVerificationFields(c, []registrationVerificationIssue{{
			Pointer: "/method", Code: "invalid", Message: "Choose the verification method used to start registration.",
		}})
		return accounts.RegistrationVerificationInput{}, false
	}

	issues := make([]registrationVerificationIssue, 0)
	read := func(name string, maximum int, message string) string {
		value, exists := fields[name]
		if !exists {
			issues = append(issues, registrationVerificationIssue{Pointer: "/" + name, Code: "required", Message: message})
			return ""
		}
		var result string
		if json.Unmarshal(value, &result) != nil || string(value) == "null" {
			issues = append(issues, registrationVerificationIssue{Pointer: "/" + name, Code: "invalid", Message: message})
			return ""
		}
		if utf8.RuneCountInString(result) < 1 || utf8.RuneCountInString(result) > maximum {
			issues = append(issues, registrationVerificationIssue{Pointer: "/" + name, Code: "invalid", Message: message})
		}
		return result
	}
	input := accounts.RegistrationVerificationInput{
		Method:          method,
		RegistrationRef: read("registrationRef", 512, "Resume registration from the original tab or start again."),
		Code:            read("code", 32, "Enter the verification code from your email."),
	}
	allowed := map[string]bool{"method": true, "registrationRef": true, "code": true}
	if method == accounts.RegistrationMethodPassword {
		input.Password = read("password", 128, "Enter a valid password.")
		allowed["password"] = true
		if runeCount := utf8.RuneCountInString(input.Password); runeCount > 0 && runeCount <= 128 && !accounts.ValidNewPassword(input.Password) {
			issues = append(issues, registrationVerificationIssue{Pointer: "/password", Code: "invalid", Message: "Use eight or more characters with uppercase, lowercase, a digit and a special character."})
		}
	} else {
		input.ContinuationToken = read("continuationToken", 8192, "Start Google sign-in again to continue.")
		allowed["continuationToken"] = true
	}
	var unknown []string
	for name := range fields {
		if !allowed[name] {
			unknown = append(unknown, name)
		}
	}
	sort.Strings(unknown)
	for _, name := range unknown {
		pointer := strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
		issues = append(issues, registrationVerificationIssue{Pointer: "/" + pointer, Code: "invalid", Message: "Remove this unsupported field."})
	}
	if len(issues) > 0 {
		writeRegistrationVerificationFields(c, issues)
		return accounts.RegistrationVerificationInput{}, false
	}
	return input, true
}

func writeRegistrationVerificationFields(c *gin.Context, issues []registrationVerificationIssue) {
	serialized := make([]gin.H, 0, len(issues))
	for _, issue := range issues {
		serialized = append(serialized, gin.H{"pointer": issue.Pointer, "code": issue.Code, "message": issue.Message})
	}
	writeProblem(c, http.StatusUnprocessableEntity, gin.H{
		"type": "urn:tripmind:problem:invalid-input", "title": "Invalid request fields",
		"detail": "Correct the listed fields and try again.", "errors": serialized,
	})
}

func requireJSON(c *gin.Context) bool {
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err == nil && mediaType == "application/json" {
		return true
	}
	accountProblem(c, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type", "Send an application/json request body.")
	return false
}
