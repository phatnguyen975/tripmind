package planningapi

import "regexp"

var (
	dayPointer      = regexp.MustCompile(`^/days/[0-9]+$`)
	dayFieldPointer = regexp.MustCompile(`^/days/[0-9]+/(date|opensAtMinute|closesAtMinute)$`)
)

// messageFor is the displayable feedback of a rejected field. Field feedback
// is not translated: only violations and warnings follow Accept-Language.
func messageFor(pointer string) string {
	switch pointer {
	case "/scope":
		return "Choose individual or group."
	case "/groupId":
		return "An individual trip has no group. Remove this field."
	case "/days":
		return "Send 1 to 7 consecutive dates, each with its daily window."
	case "/startingPlaceId":
		return "Choose a place in the current checked release."
	case "/individualBudgetVnd":
		return "Enter a budget from 1,000 to 1,000,000,000 VND."
	case "":
		return "Send a JSON object."
	}
	if match := dayFieldPointer.FindStringSubmatch(pointer); match != nil {
		switch match[1] {
		case "date":
			return "Choose consecutive dates, the first from today to 365 days ahead."
		case "opensAtMinute":
			return "Choose an opening time from 00:00 to 23:59."
		default:
			return "Choose a closing time after the opening, at most 24 hours later and before the next date's window opens."
		}
	}
	if dayPointer.MatchString(pointer) {
		return "Send an object with date, opensAtMinute and closesAtMinute."
	}
	// Every other pointer names a field the request must not carry.
	return "Remove this unsupported field."
}
