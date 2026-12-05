// Package accountsapi registers account HTTP routes and maps requests to account
// operations. It owns account wire types and request validation but no business
// rules.
package accountsapi

import (
	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// Services supplies the account operations exposed by this package.
type Services struct {
	Authorization      accounts.Authorization
	Interests          MemberInterestService
	SignIn             PasswordSigner
	Refresh            RefreshSessionService
	Registration       RegistrationStarter
	Resend             RegistrationResender
	Verification       RegistrationVerifier
	Recovery           PasswordRecoveryRequester
	RecoveryCompletion PasswordRecoveryCompleter
	GoogleAttempts     GoogleAttemptPreparer
	GoogleSignIn       GoogleSignInExchanger
	GoogleContactEmail GoogleContactEmailSubmitter
	GoogleVerification GoogleRegistrationVerifier
	GoogleLink         GoogleIdentityLinker
}

// RegisterRoutes composes every account endpoint on the shared router.
func RegisterRoutes(router *gin.Engine, origin string, services Services) {
	registerMemberInterests(router, services.Authorization, services.Interests)
	registerPasswordSignIn(router, origin, services.SignIn)
	registerRefreshSessions(router, origin, services.Refresh)
	registerRegistration(router, services.Registration)
	registerRegistrationResend(router, services.Resend)
	registerRegistrationVerification(router, origin, services.Verification, services.GoogleVerification)
	registerPasswordRecoveryRequest(router, services.Recovery)
	registerPasswordRecoveryCompletion(router, services.RecoveryCompletion)
	registerGoogleAttempts(router, origin, services.GoogleAttempts)
	registerGoogleSignIn(router, origin, services.GoogleSignIn)
	registerGoogleContactEmail(router, origin, services.GoogleContactEmail)
	registerGoogleIdentityLink(router, services.Authorization, services.GoogleLink)
}
