package planning

import (
	"errors"
	"fmt"
	"time"
)

// AgentUsageScope identifies whether a daily allowance belongs to an individual
// account or a travel group.
type AgentUsageScope string

const (
	AgentUsageScopeIndividual AgentUsageScope = "individual"
	AgentUsageScopeGroup      AgentUsageScope = "group"
)

var (
	// ErrAgentDailyAllowanceExhausted indicates the owner's daily allowance is used up.
	ErrAgentDailyAllowanceExhausted = errors.New("daily Agent Mode allowance exhausted")
	// ErrAgentDailyAllowanceDisabled indicates the scope's daily limit is zero.
	ErrAgentDailyAllowanceDisabled = errors.New("daily Agent Mode allowance disabled")

	hoChiMinhZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)
)

// DailyAllowanceRejectedError reports a start rejected by the daily Agent Mode allowance.
type DailyAllowanceRejectedError struct {
	Scope             AgentUsageScope
	DailyLimit        int
	AccountingDate    string
	ResetAt           time.Time
	RetryAfterSeconds int
}

func (e *DailyAllowanceRejectedError) Error() string {
	if e.DailyLimit == 0 {
		return fmt.Sprintf("%s daily Agent Mode allowance is disabled", e.Scope)
	}
	return fmt.Sprintf("%s daily Agent Mode allowance (%d) exhausted for %s", e.Scope, e.DailyLimit, e.AccountingDate)
}

// Is supports errors.Is checks against ErrAgentDailyAllowanceDisabled and
// ErrAgentDailyAllowanceExhausted.
func (e *DailyAllowanceRejectedError) Is(target error) bool {
	if e.DailyLimit == 0 {
		return target == ErrAgentDailyAllowanceDisabled
	}
	return target == ErrAgentDailyAllowanceExhausted
}

// Disabled reports whether the scope's daily limit is currently set to zero.
func (e *DailyAllowanceRejectedError) Disabled() bool {
	return e.DailyLimit == 0
}

// DailyAllowanceWindow returns the Ho Chi Minh City accounting date, the next
// 00:00:00+07:00 reset instant, and the rounded-up Retry-After seconds (at least 1).
func DailyAllowanceWindow(at time.Time) (accountingDate time.Time, resetAt time.Time, retryAfterSeconds int) {
	local := at.In(hoChiMinhZone)
	accountingDate = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, hoChiMinhZone)
	resetAt = accountingDate.AddDate(0, 0, 1)
	remaining := resetAt.Sub(local)
	if remaining <= 0 {
		return accountingDate, resetAt, 1
	}
	seconds := int((remaining + time.Second - 1) / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	return accountingDate, resetAt, seconds
}
