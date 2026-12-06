package config

import (
	"fmt"
	"strconv"
	"time"
)

// GroupInvitationAttempts are the per-account limits on invitation preview and
// join attempts within one fixed window.
type GroupInvitationAttempts struct {
	Window     time.Duration
	PreviewMax int
	JoinMax    int
}

const (
	groupInvitationWindowSetting  = "GROUP_INVITATION_ATTEMPT_WINDOW_MINUTES"
	groupInvitationPreviewSetting = "GROUP_INVITATION_PREVIEW_MAX_ATTEMPTS"
	groupInvitationJoinSetting    = "GROUP_INVITATION_JOIN_MAX_ATTEMPTS"
)

// setProbe asks a Settings whether a variable is set at all, even to the empty
// string, which a plain lookup cannot tell from an unset one. Environment
// answers the probe; any other Settings does not, and IsSet then reads an empty
// value as unset.
const (
	setProbe  = "\x00set:"
	setAnswer = "set"
)

// IsSet reports whether the variable is set, including set to the empty
// string, so a setting with a default can tell an unset value, which takes the
// default, from an empty one, which is a mistake.
func (get Settings) IsSet(name string) bool {
	return get(setProbe+name) == setAnswer || get(name) != ""
}

// GroupInvitationAttempts reads the optional preview and join limits. Unset
// settings take their defaults: a 15 minute window, 30 previews and 10 joins per
// account. A set value that is not a whole number in its range, the empty value
// included, is an error that names the setting and not its value.
func (get Settings) GroupInvitationAttempts() (GroupInvitationAttempts, error) {
	window, err := get.boundedInteger(groupInvitationWindowSetting, 15, 1, 1440)
	if err != nil {
		return GroupInvitationAttempts{}, err
	}
	preview, err := get.boundedInteger(groupInvitationPreviewSetting, 30, 1, 10000)
	if err != nil {
		return GroupInvitationAttempts{}, err
	}
	join, err := get.boundedInteger(groupInvitationJoinSetting, 10, 1, 10000)
	if err != nil {
		return GroupInvitationAttempts{}, err
	}
	return GroupInvitationAttempts{Window: time.Duration(window) * time.Minute, PreviewMax: preview, JoinMax: join}, nil
}

// boundedInteger reads a setting that is a whole decimal number from low to
// high, or fallback when the setting is not set.
func (get Settings) boundedInteger(name string, fallback, low, high int) (int, error) {
	if !get.IsSet(name) {
		return fallback, nil
	}
	raw := get(name)
	if !decimalDigits(raw) {
		return 0, fmt.Errorf("%s must be a whole number from %d to %d", name, low, high)
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < low || value > high {
		return 0, fmt.Errorf("%s must be a whole number from %d to %d", name, low, high)
	}
	return value, nil
}

// decimalDigits reports whether text is one or more ASCII digits, so a sign,
// a fraction, an exponent and surrounding space are all refused.
func decimalDigits(text string) bool {
	if text == "" {
		return false
	}
	for i := range len(text) {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	return true
}
