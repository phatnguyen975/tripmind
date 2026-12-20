package chat

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Refusal classifies a response other than success.
type Refusal int

const (
	// Unavailable is any refusal without a more specific meaning.
	Unavailable Refusal = iota
	// Throttled asks for a later request.
	Throttled
	// QuotaExhausted is a used-up daily quota.
	QuotaExhausted
	// SpendCapReached is a refusal for payment or a spending cap.
	SpendCapReached
)

// providerError is the part of an error body that classifies a refusal.
type providerError struct {
	Error struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
		Details []struct {
			RetryDelay string `json:"retryDelay"`
			Violations []struct {
				QuotaID string `json:"quotaId"`
			} `json:"violations"`
		} `json:"details"`
	} `json:"error"`
}

// Classify reads a refusal without keeping its text. The duration is the wait
// the provider asked for, and is set only for Throttled.
func Classify(status int, header http.Header, body []byte) (Refusal, time.Duration) {
	switch status {
	case http.StatusPaymentRequired:
		return SpendCapReached, 0
	case http.StatusTooManyRequests:
	default:
		return Unavailable, 0
	}
	wait := retryAfter(header)
	daily := false
	for _, reported := range providerErrors(body) {
		if strings.Contains(strings.ToLower(reported.Error.Message), "spending cap") {
			return SpendCapReached, 0
		}
		daily = daily || string(reported.Error.Code) == `"quota_exceeded"`
		for _, detail := range reported.Error.Details {
			if delay, err := time.ParseDuration(detail.RetryDelay); err == nil {
				wait = max(wait, delay)
			}
			for _, violation := range detail.Violations {
				daily = daily || strings.Contains(violation.QuotaID, "PerDay")
			}
		}
	}
	if daily {
		return QuotaExhausted, 0
	}
	return Throttled, wait
}

// providerErrors accepts one error object or a list of them.
func providerErrors(body []byte) []providerError {
	var list []providerError
	if json.Unmarshal(body, &list) == nil {
		return list
	}
	var one providerError
	if json.Unmarshal(body, &one) != nil {
		return nil
	}
	return []providerError{one}
}

// retryAfter reads the header as seconds or as a date, and as no wait when it
// is neither.
func retryAfter(header http.Header) time.Duration {
	value := header.Get("Retry-After")
	if seconds, err := strconv.Atoi(value); err == nil {
		return max(time.Duration(seconds)*time.Second, 0)
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(time.Until(at), 0)
	}
	return 0
}
