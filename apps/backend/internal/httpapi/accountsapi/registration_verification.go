package accountsapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

type RegistrationVerifier interface {
	Verify(context.Context, accounts.RegistrationVerificationInput, time.Time) (accounts.Session, error)
}

const registrationVerificationPath = "/accounts/registrations/verification"

const (
	registrationMethodPassword = "password"
	registrationMethodGoogle   = "google"
)

type registrationVerificationRequest struct {
	method      string
	input       accounts.RegistrationVerificationInput
	googleInput accounts.GoogleRegistrationVerificationInput
}

type GoogleRegistrationVerifier interface {
	Verify(context.Context, accounts.GoogleRegistrationVerificationInput, time.Time) (accounts.Session, error)
}

func registerRegistrationVerification(router *gin.Engine, origin string, service RegistrationVerifier, googleService GoogleRegistrationVerifier) {
	router.POST(registrationVerificationPath, httpapi.TrustedOrigin(origin), httpapi.AttemptLimit(10), func(c *gin.Context) {
		request, ok := readRegistrationVerification(c)
		if !ok {
			return
		}
		if request.method == registrationMethodGoogle {
			if googleService == nil {
				httpapi.WriteInternalError(c)
				return
			}
			now := time.Now()
			session, err := googleService.Verify(c.Request.Context(), request.googleInput, now)
			if errors.Is(err, accounts.ErrRegistrationVerificationRejected) {
				httpapi.WriteProblemKind(c, http.StatusUnprocessableEntity, "verification-rejected", "Verification could not be completed", "Use the latest code and required sign-in proof. Request a new code if it has expired.")
			} else if err != nil {
				httpapi.WriteInternalError(c)
			} else {
				writeSession(c, session, now)
			}
			return
		}
		now := time.Now()
		session, err := service.Verify(c.Request.Context(), request.input, now)
		switch {
		case errors.Is(err, accounts.ErrRegistrationVerificationRejected):
			httpapi.WriteProblemKind(c, http.StatusUnprocessableEntity, "verification-rejected", "Verification could not be completed", "Use the latest code and required sign-in proof. Request a new code if it has expired.")
		case errors.Is(err, accounts.ErrInvalidNewPassword):
			httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{
				Pointer: "/password", Code: httpapi.FieldInvalid,
				Message: "Use eight or more characters with uppercase, lowercase, a digit and a special character.",
			}})
		case err != nil:
			httpapi.WriteInternalError(c)
		default:
			writeSession(c, session, now)
		}
	})
}

func readRegistrationVerification(c *gin.Context) (registrationVerificationRequest, bool) {
	request, ok := httpapi.ReadRequestObject(c)
	if !ok {
		return registrationVerificationRequest{}, false
	}

	method, methodOK := request.InvalidString("method", 16, "Choose the verification method used to start registration.")
	if methodOK && method != registrationMethodPassword && method != registrationMethodGoogle {
		request.AddIssue("/method", httpapi.FieldInvalid, "Choose the verification method used to start registration.")
	}
	if request.WriteInvalidIfAny(c) {
		return registrationVerificationRequest{}, false
	}

	input := accounts.RegistrationVerificationInput{
		RegistrationRef: mustString(request, "registrationRef", 512, "Resume registration from the original tab or start again."),
		Code:            mustString(request, "code", 32, "Enter the verification code from your email."),
	}
	var googleInput accounts.GoogleRegistrationVerificationInput
	allowedFields := []string{"method", "registrationRef", "code"}
	if method == registrationMethodPassword {
		password, passwordOK := request.InvalidString("password", accounts.RegistrationPasswordMaxLength, "Enter a valid password.")
		input.Password = password
		if passwordOK && !accounts.ValidNewPassword(password) {
			request.AddIssue("/password", httpapi.FieldInvalid, "Use eight or more characters with uppercase, lowercase, a digit and a special character.")
		}
		allowedFields = append(allowedFields, "password")
	} else {
		continuation := mustString(request, "continuationToken", 8192, "Start Google sign-in again to continue.")
		googleInput = accounts.GoogleRegistrationVerificationInput{
			RegistrationRef:   input.RegistrationRef,
			Code:              input.Code,
			ContinuationToken: continuation,
		}
		allowedFields = append(allowedFields, "continuationToken")
	}
	request.RejectUnknown(allowedFields...)
	if request.WriteInvalidIfAny(c) {
		return registrationVerificationRequest{}, false
	}
	return registrationVerificationRequest{method: method, input: input, googleInput: googleInput}, true
}

func mustString(request *httpapi.RequestObject, name string, maxChars int, message string) string {
	value, _ := request.InvalidString(name, maxChars, message)
	return value
}
