// Package accountsapi registers account HTTP routes and maps requests to account
// operations. It owns account wire types and request validation but no business
// rules.
package accountsapi

import "github.com/gin-gonic/gin"

// Services supplies the account operations exposed by this package.
type Services struct {
	SignIn             PasswordSigner
	Refresh            RefreshSessionService
	Registration       RegistrationStarter
	Resend             RegistrationResender
	Verification       RegistrationVerifier
	Recovery           PasswordRecoveryRequester
	RecoveryCompletion PasswordRecoveryCompleter
}

// RegisterRoutes composes every account endpoint on the shared router.
func RegisterRoutes(router *gin.Engine, origin string, services Services) {
	registerPasswordSignIn(router, origin, services.SignIn)
	registerRefreshSessions(router, origin, services.Refresh)
	registerRegistration(router, services.Registration)
	registerRegistrationResend(router, services.Resend)
	registerRegistrationVerification(router, origin, services.Verification)
	registerPasswordRecoveryRequest(router, services.Recovery)
	registerPasswordRecoveryCompletion(router, services.RecoveryCompletion)
}
