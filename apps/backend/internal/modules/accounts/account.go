package accounts

import (
	"net/mail"
	"strings"
	"unicode/utf8"
)

// EmailMaxLength is the maximum accepted email address length.
const EmailMaxLength = 254

// Account roles and lifecycle states mirror the values enforced by the
// accounts table. Keep these names as the single Go-side vocabulary so new
// operations do not introduce spelling variants.
const (
	RoleMember   = "member"
	RoleBusiness = "business"
	RoleAdmin    = "admin"

	StatusPendingActivation = "pending_activation"
	StatusActive            = "active"
	StatusSuspended         = "suspended"
)

// CanonicalEmail returns the normalized address accepted by account
// operations, or an empty string when the input is not a plain email address.
func CanonicalEmail(raw string) string {
	address, err := mail.ParseAddress(raw)
	if err != nil || address.Name != "" || address.Address != strings.TrimSpace(raw) ||
		utf8.RuneCountInString(address.Address) > EmailMaxLength {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(address.Address))
}
