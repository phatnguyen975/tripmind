package planningapi

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	dayPointer      = regexp.MustCompile(`^/days/[0-9]+$`)
	dayFieldPointer = regexp.MustCompile(`^/days/[0-9]+/(date|opensAtMinute|closesAtMinute)$`)
)

// messageFor is the displayable feedback of a rejected field. Field feedback
// is not translated: only violations and warnings follow Accept-Language.
func messageFor(pointer string) string {
	switch pointer {
	case "/mode":
		return "Choose an available planning mode."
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
	case "/draftRevision":
		return "Send the draft revision you edited."
	case "/sessionId":
		return "Send the identifier of your planning session."
	case "/inputRevision":
		return "Send the input revision you reviewed."
	case "/selectionRevision":
		return "Send the revision of the selection you reviewed."
	case "/estimateDigest":
		return "Send the estimateDigest of the evaluation you reviewed."
	case "/itinerary":
		return "Send a list of the dates that have stops."
	}
	switch {
	case strings.HasPrefix(pointer, "/pinnedPlaceIds"):
		return "Pin different places of the proposal."
	case strings.HasPrefix(pointer, "/removedPlaceIds"):
		return "Remove different places of the proposal that are not pinned, and keep at least one."
	}
	if message, ok := itineraryMessage(pointer); ok {
		return message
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

// itineraryMessage is the feedback of a rejected part of a submitted draft,
// chosen by the last part of its pointer.
func itineraryMessage(pointer string) (string, bool) {
	if !strings.HasPrefix(pointer, "/itinerary/") {
		return "", false
	}
	parts := strings.Split(pointer, "/")
	last := parts[len(parts)-1]
	if _, err := strconv.Atoi(last); err == nil {
		last = parts[len(parts)-2]
		if last == "optionIds" {
			return "Send each option as a name of 1 to 64 characters, once.", true
		}
	}
	switch last {
	case "date":
		return "Choose a date within your trip.", true
	case "stops":
		if len(parts) == 4 {
			return "A day can have at most 12 stops.", true
		}
		return "Send each date's stops as a list.", true
	case "stopId":
		return "Send the identity of a stop that appears once, or omit it for a new stop.", true
	case "placeId":
		return "Choose a place in the current checked release.", true
	case "startMinute":
		return "Choose a start from 00:00 to the end of the second day.", true
	case "endMinute":
		return "Choose an end later than the start, at most 48 hours after midnight.", true
	case "selections":
		return "Send at most 20 selections.", true
	case "participantId":
		return "Choose a participant of this trip.", true
	case "optionIds":
		return "Send 1 to 20 options, each once.", true
	case "options":
		return "Send optionIds, or in Agent Mode 1 to 20 options with quantities, not both.", true
	case "optionId":
		return "Send each option as a name of 1 to 64 characters, once.", true
	case "quantity":
		return "Send a whole quantity of at least 1 whose cost can still be calculated.", true
	}
	return "Send an object with only the documented fields.", true
}
