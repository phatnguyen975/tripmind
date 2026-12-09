package accounts

import (
	"context"
	"strings"
)

// AccountStatusDelivery sends post-commit notification emails for account status transitions.
type AccountStatusDelivery interface {
	SendAccountSuspended(ctx context.Context, recipient, displayName, reason string) error
	SendAccountReactivated(ctx context.Context, recipient, displayName string, reason *string) error
}

// SafeDeliveryErrorCode maps a delivery error to a bounded, non-sensitive error code.
func SafeDeliveryErrorCode(err error) string {
	if err == nil {
		return ""
	}
	return DeliveryErrorProviderUnavailable
}

// SanitizeEmailLine strips CR/LF characters so user-supplied text cannot inject email headers.
func SanitizeEmailLine(value string) string {
	replacer := strings.NewReplacer("\r", " ", "\n", " ")
	return strings.TrimSpace(replacer.Replace(value))
}
