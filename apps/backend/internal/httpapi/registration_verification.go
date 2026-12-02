package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

type registrationVerifier interface {
	Verify(context.Context, accounts.RegistrationVerificationInput, time.Time) (accounts.Session, error)
}

const registrationVerificationPath = "/accounts/registrations/verification"
const (
	registrationMethodPassword = "password"
	registrationMethodGoogle   = "google"
)

type registrationVerificationRequest struct {
	method string
	input  accounts.RegistrationVerificationInput
}

func RegisterRegistrationVerification(router *gin.Engine, origin string, service registrationVerifier) {
	router.POST(registrationVerificationPath, trustedOrigin(origin), attemptLimit(10), func(c *gin.Context) {
		request, ok := readRegistrationVerification(c)
		if !ok {
			return
		}
		if request.method == registrationMethodGoogle {
			accountProblem(c, http.StatusUnprocessableEntity, "verification-rejected", "Verification could not be completed", "Use the latest code and required sign-in proof. Request a new code if it has expired.")
			return
		}
		now := time.Now()
		session, err := service.Verify(c.Request.Context(), request.input, now)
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

func readRegistrationVerification(c *gin.Context) (registrationVerificationRequest, bool) {
	fields, object, ok := readJSONObject(c)
	if !ok {
		return registrationVerificationRequest{}, false
	}
	if !object {
		writeRegistrationVerificationProblem(c, []requestFieldIssue{{Pointer: "", Code: "invalid", Message: "Send a JSON object."}})
		return registrationVerificationRequest{}, false
	}

	methodRaw, exists := fields["method"]
	var method string
	if !exists || json.Unmarshal(methodRaw, &method) != nil || string(methodRaw) == "null" ||
		(method != registrationMethodPassword && method != registrationMethodGoogle) {
		writeRegistrationVerificationProblem(c, []requestFieldIssue{{
			Pointer: "/method", Code: "invalid", Message: "Choose the verification method used to start registration.",
		}})
		return registrationVerificationRequest{}, false
	}

	issues := make([]requestFieldIssue, 0)
	read := func(name string, maximum int, message string) string {
		value, exists := fields[name]
		if !exists {
			issues = append(issues, requestFieldIssue{Pointer: "/" + name, Code: "required", Message: message})
			return ""
		}
		var result string
		if json.Unmarshal(value, &result) != nil || string(value) == "null" {
			issues = append(issues, requestFieldIssue{Pointer: "/" + name, Code: "invalid", Message: message})
			return ""
		}
		if utf8.RuneCountInString(result) < 1 || utf8.RuneCountInString(result) > maximum {
			issues = append(issues, requestFieldIssue{Pointer: "/" + name, Code: "invalid", Message: message})
		}
		return result
	}
	request := registrationVerificationRequest{method: method}
	request.input = accounts.RegistrationVerificationInput{
		RegistrationRef: read("registrationRef", 512, "Resume registration from the original tab or start again."),
		Code:            read("code", 32, "Enter the verification code from your email."),
	}
	allowed := map[string]bool{"method": true, "registrationRef": true, "code": true}
	if method == registrationMethodPassword {
		request.input.Password = read("password", 128, "Enter a valid password.")
		allowed["password"] = true
		if runeCount := utf8.RuneCountInString(request.input.Password); runeCount > 0 && runeCount <= 128 && !accounts.ValidNewPassword(request.input.Password) {
			issues = append(issues, requestFieldIssue{Pointer: "/password", Code: "invalid", Message: "Use eight or more characters with uppercase, lowercase, a digit and a special character."})
		}
	} else {
		read("continuationToken", 8192, "Start Google sign-in again to continue.")
		allowed["continuationToken"] = true
	}
	allowedNames := make([]string, 0, len(allowed))
	for name := range allowed {
		allowedNames = append(allowedNames, name)
	}
	issues = append(issues, unknownFieldIssues(fields, allowedNames...)...)
	if len(issues) > 0 {
		writeRegistrationVerificationProblem(c, issues)
		return registrationVerificationRequest{}, false
	}
	return request, true
}

func writeRegistrationVerificationProblem(c *gin.Context, issues []requestFieldIssue) {
	serialized := make([]gin.H, 0, len(issues))
	for _, issue := range issues {
		serialized = append(serialized, gin.H{"pointer": issue.Pointer, "code": issue.Code, "message": issue.Message})
	}
	writeInvalidInputProblemWithErrors(c, serialized)
}
