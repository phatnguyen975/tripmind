package accounts

import "context"

// ActivationDelivery sends a pending member's code after the challenge commits.
type ActivationDelivery interface {
	SendActivation(context.Context, string, string) error
}
