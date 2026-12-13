package planningapi

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

var (
	// placeIDShape is the contract's pattern of a stable place identifier.
	placeIDShape = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	// uuidShape is the hyphenated 8-4-4-4-12 form of an identifier.
	uuidShape = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// The draft schema's bounds that the transport checks. The rules about stops
// per date, repeated values and the trip belong to the operation.
const (
	maxSelectionEntries = 20
	maxOptionsPerEntry  = 20
	maxOptionIDLength   = 64
)

func registerReplaceDraft(router *gin.Engine, auth accounts.Authorization, sessions SessionReader) {
	router.PUT(sessionsPath+"/:sessionId/draft", requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		request := decodeDraftEdit(body)
		request.Language = languageOf(c.GetHeader("Accept-Language"))
		session, err := sessions.ReplaceDraft(c.Request.Context(), actor, c.Param("sessionId"), request)
		if writeSessionError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, sessionBody(session))
	})
}

// decodeDraftEdit reads the draft revision and the itinerary and reports each
// part that cannot be read as an issue. It checks shapes and the bounds of the
// schema only; every rule about the draft belongs to the operation, which
// reports its own issues after the checks of the session.
func decodeDraftEdit(body *httpapi.RequestObject) planning.DraftEditRequest {
	var request planning.DraftEditRequest
	if len(body.Issues()) > 0 {
		// The body is not an object, so no field can be read from it.
		return planning.DraftEditRequest{Issues: issuesOf(body)}
	}
	body.RejectUnknown("draftRevision", "itinerary")

	if raw, found := body.Raw("draftRevision"); !found {
		body.AddIssue("/draftRevision", httpapi.FieldRequired, messageFor("/draftRevision"))
	} else if revision, ok := decodeInteger(raw); ok && revision >= 1 {
		request.DraftRevision = revision
	} else {
		body.AddIssue("/draftRevision", httpapi.FieldInvalid, messageFor("/draftRevision"))
	}

	raw, found := body.Raw("itinerary")
	if !found {
		body.AddIssue("/itinerary", httpapi.FieldRequired, messageFor("/itinerary"))
	} else if entries, ok := decodeList(raw); !ok {
		body.AddIssue("/itinerary", httpapi.FieldInvalid, messageFor("/itinerary"))
	} else {
		request.Itinerary = make([]planning.DraftEditDate, len(entries))
		for i, entry := range entries {
			request.Itinerary[i] = decodeDraftDate(body, fmt.Sprintf("/itinerary/%d", i), entry)
		}
	}

	request.Issues = issuesOf(body)
	return request
}

func issuesOf(body *httpapi.RequestObject) []planning.FieldIssue {
	var issues []planning.FieldIssue
	for _, issue := range body.Issues() {
		issues = append(issues, planning.FieldIssue{Pointer: issue.Pointer, Code: issue.Code})
	}
	return issues
}

// decodeList reads a JSON array.
func decodeList(raw json.RawMessage) ([]json.RawMessage, bool) {
	var entries []json.RawMessage
	if json.Unmarshal(raw, &entries) != nil || entries == nil {
		return nil, false
	}
	return entries, true
}

// decodeObject reads a JSON object and reports each field not in allowed.
func decodeObject(body *httpapi.RequestObject, at string, raw json.RawMessage, allowed ...string) (map[string]json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		body.AddIssue(at, httpapi.FieldInvalid, messageFor(at))
		return nil, false
	}
	for name := range fields {
		if !contains(allowed, name) {
			body.AddIssue(at+"/"+name, httpapi.FieldInvalid, "Remove this unsupported field.")
		}
	}
	return fields, true
}

func contains(list []string, name string) bool {
	for _, item := range list {
		if item == name {
			return true
		}
	}
	return false
}

func decodeDraftDate(body *httpapi.RequestObject, at string, raw json.RawMessage) planning.DraftEditDate {
	var out planning.DraftEditDate
	fields, ok := decodeObject(body, at, raw, "date", "stops")
	if !ok {
		return out
	}
	if value, found := fields["date"]; !found {
		body.AddIssue(at+"/date", httpapi.FieldRequired, messageFor(at+"/date"))
	} else if date, ok := decodeDate(value); ok {
		out.Date = date
	} else {
		body.AddIssue(at+"/date", httpapi.FieldInvalid, messageFor(at+"/date"))
	}
	value, found := fields["stops"]
	if !found {
		body.AddIssue(at+"/stops", httpapi.FieldRequired, messageFor(at+"/stops"))
		return out
	}
	stops, ok := decodeList(value)
	if !ok {
		body.AddIssue(at+"/stops", httpapi.FieldInvalid, messageFor(at+"/stops"))
		return out
	}
	out.Stops = make([]planning.DraftEditStop, len(stops))
	for j, stop := range stops {
		out.Stops[j] = decodeDraftStop(body, fmt.Sprintf("%s/stops/%d", at, j), stop)
	}
	return out
}

func decodeDraftStop(body *httpapi.RequestObject, at string, raw json.RawMessage) planning.DraftEditStop {
	var out planning.DraftEditStop
	fields, ok := decodeObject(body, at, raw, "stopId", "placeId", "startMinute", "endMinute", "selections")
	if !ok {
		return out
	}
	if value, found := fields["stopId"]; found {
		var id string
		if decodeString(value, &id) && uuidShape.MatchString(id) {
			out.StopID = strings.ToLower(id)
		} else {
			body.AddIssue(at+"/stopId", httpapi.FieldInvalid, messageFor(at+"/stopId"))
		}
	}
	if value, found := fields["placeId"]; !found {
		body.AddIssue(at+"/placeId", httpapi.FieldRequired, messageFor(at+"/placeId"))
	} else if id := ""; decodeString(value, &id) && placeIDShape.MatchString(id) {
		out.PlaceID = planning.PlaceID(id)
	} else {
		body.AddIssue(at+"/placeId", httpapi.FieldInvalid, messageFor(at+"/placeId"))
	}
	out.StartMinute = decodeBoundedMinute(body, fields, at, "startMinute", 0, 2879)
	out.EndMinute = decodeBoundedMinute(body, fields, at, "endMinute", 1, 2880)
	if value, found := fields["selections"]; found {
		entries, ok := decodeList(value)
		if !ok || len(entries) > maxSelectionEntries {
			body.AddIssue(at+"/selections", httpapi.FieldInvalid, messageFor(at+"/selections"))
			return out
		}
		for k, entry := range entries {
			out.Selections = append(out.Selections, decodeSelection(body, fmt.Sprintf("%s/selections/%d", at, k), entry))
		}
	}
	return out
}

func decodeBoundedMinute(body *httpapi.RequestObject, fields map[string]json.RawMessage, at, name string, low, high int64) int {
	value, found := fields[name]
	if !found {
		body.AddIssue(at+"/"+name, httpapi.FieldRequired, messageFor(at+"/"+name))
		return 0
	}
	minute, ok := decodeInteger(value)
	if !ok || minute < low || minute > high || minute > math.MaxInt32 {
		body.AddIssue(at+"/"+name, httpapi.FieldInvalid, messageFor(at+"/"+name))
		return 0
	}
	return int(minute)
}

func decodeSelection(body *httpapi.RequestObject, at string, raw json.RawMessage) planning.DraftEditSelection {
	var out planning.DraftEditSelection
	fields, ok := decodeObject(body, at, raw, "participantId", "optionIds", "options")
	if !ok {
		return out
	}
	if value, found := fields["participantId"]; !found {
		body.AddIssue(at+"/participantId", httpapi.FieldRequired, messageFor(at+"/participantId"))
	} else if id := ""; decodeString(value, &id) && uuidShape.MatchString(id) {
		out.ParticipantID = strings.ToLower(id)
	} else {
		body.AddIssue(at+"/participantId", httpapi.FieldInvalid, messageFor(at+"/participantId"))
	}
	value, found := fields["optionIds"]
	if quantified, sent := fields["options"]; sent {
		if found {
			body.AddIssue(at+"/options", httpapi.FieldInvalid, messageFor(at+"/options"))
			return out
		}
		out.Options = decodeQuantities(body, at+"/options", quantified)
		return out
	}
	if !found {
		body.AddIssue(at+"/optionIds", httpapi.FieldRequired, messageFor(at+"/optionIds"))
		return out
	}
	options, ok := decodeList(value)
	if !ok || len(options) < 1 || len(options) > maxOptionsPerEntry {
		body.AddIssue(at+"/optionIds", httpapi.FieldInvalid, messageFor(at+"/optionIds"))
		return out
	}
	for m, option := range options {
		var id string
		if !decodeString(option, &id) || id == "" || len([]rune(id)) > maxOptionIDLength {
			body.AddIssue(fmt.Sprintf("%s/optionIds/%d", at, m), httpapi.FieldInvalid, messageFor(at+"/optionIds/0"))
			continue
		}
		out.OptionIDs = append(out.OptionIDs, id)
	}
	return out
}

// decodeQuantities reads the options of a selection with their quantities. The
// list is never nil, so the operation knows that quantities were sent.
func decodeQuantities(body *httpapi.RequestObject, at string, raw json.RawMessage) []planning.DraftOption {
	out := []planning.DraftOption{}
	entries, ok := decodeList(raw)
	if !ok || len(entries) < 1 || len(entries) > maxOptionsPerEntry {
		body.AddIssue(at, httpapi.FieldInvalid, messageFor(at))
		return out
	}
	for m, entry := range entries {
		optionAt := fmt.Sprintf("%s/%d", at, m)
		fields, ok := decodeObject(body, optionAt, entry, "optionId", "quantity")
		if !ok {
			continue
		}
		var option planning.DraftOption
		if value, found := fields["optionId"]; !found {
			body.AddIssue(optionAt+"/optionId", httpapi.FieldRequired, messageFor(optionAt+"/optionId"))
		} else if !decodeString(value, &option.OptionID) || option.OptionID == "" || len([]rune(option.OptionID)) > maxOptionIDLength {
			body.AddIssue(optionAt+"/optionId", httpapi.FieldInvalid, messageFor(optionAt+"/optionId"))
		}
		if value, found := fields["quantity"]; !found {
			body.AddIssue(optionAt+"/quantity", httpapi.FieldRequired, messageFor(optionAt+"/quantity"))
		} else if quantity, ok := decodeInteger(value); ok && quantity >= 1 && quantity <= planning.MaxQuantity {
			option.Quantity = quantity
		} else {
			body.AddIssue(optionAt+"/quantity", httpapi.FieldInvalid, messageFor(optionAt+"/quantity"))
		}
		out = append(out, option)
	}
	return out
}

// staleBody is the contract's stale-revision problem.
func staleBody(stale *planning.StaleRevisionError) gin.H {
	return gin.H{
		"type": "urn:tripmind:problem:planning-revision-stale", "title": "This plan changed elsewhere",
		"detail":               "Your plan was changed in another tab. Review the latest version and try again.",
		"currentInputRevision": stale.InputRevision,
		"currentDraft":         draftResponse{DraftRevision: stale.DraftRevision, Itinerary: itineraryBody(stale.Itinerary)},
	}
}
