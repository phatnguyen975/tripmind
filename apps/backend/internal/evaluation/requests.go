package evaluation

import (
	"bytes"
	"os"
	"regexp"
	"slices"
	"strconv"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

var timeShape = regexp.MustCompile(`^(?:(?:[01]\d|2[0-3]):[0-5]\d|24:00)$`)

// requestLine validates one line of the requests file.
type requestLine struct {
	path   string
	number int
	report *report
}

func (l requestLine) fail(rule string) {
	l.report.add(Violation{File: l.path, Line: l.number, Rule: rule})
}

// loadRequests applies the request rules of the scorer and reports every
// violation. nodes is nil when the travel matrix could not be read.
func loadRequests(path string, nodes []planning.PlaceID, batch *Batch, r *report) {
	raw, err := os.ReadFile(path)
	if err != nil {
		r.file(path, "the requests file is missing or unreadable")
		return
	}
	ids := map[string]bool{}
	found := false
	for i, line := range bytes.Split(bytes.TrimPrefix(raw, byteOrderMark), []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		found = true
		l := requestLine{path: path, number: i + 1, report: r}
		value, _ := decodeJSON(line)
		fields, ok := value.(object)
		if !ok {
			l.fail("the line must be one JSON object")
			continue
		}
		request := l.parse(fields, nodes)
		if request.ID != "" {
			if ids[request.ID] {
				l.fail(`"id" must be unique`)
			}
			ids[request.ID] = true
		}
		batch.Requests = append(batch.Requests, request)
	}
	if !found {
		r.file(path, "the file must hold at least one request")
	}
}

func (l requestLine) parse(fields object, nodes []planning.PlaceID) Request {
	request := Request{Line: l.number}
	if id, ok := fields["id"].(string); ok && id != "" {
		request.ID = id
	} else {
		l.fail(`"id" must be a non-empty string`)
	}
	l.dates(fields, &request)
	l.hours(fields, &request)

	start, ok := fields["startingPoint"].(string)
	request.StartingPoint = planning.PlaceID(start)
	if !ok || nodes != nil && !slices.Contains(nodes, request.StartingPoint) {
		l.fail(`"startingPoint" must be a place of the travel matrix`)
	}

	request.Budget = l.budget(fields["budget"])
	request.Interests = l.interests(fields["interests"], request.Budget.Members)
	return request
}

func (l requestLine) dates(fields object, request *Request) {
	asOf, asOfOK := civilDate(fields["asOf"])
	if !asOfOK {
		l.fail(`"asOf" must be a real date`)
	}
	request.AsOf = asOf

	list, _ := fields["dates"].([]any)
	early := false
	for _, entry := range list {
		date, ok := civilDate(entry)
		if !ok || slices.Contains(request.Dates, date) {
			request.Dates = nil
			break
		}
		early = early || asOfOK && date.Before(asOf)
		request.Dates = append(request.Dates, date)
	}
	if len(request.Dates) == 0 {
		l.fail(`"dates" must be a non-empty list of different real dates`)
	} else if early {
		l.fail(`no date of "dates" may be before "asOf"`)
	}
}

func (l requestLine) hours(fields object, request *Request) {
	hours, _ := fields["hours"].(object)
	from, fromOK := minuteOfDay(hours["from"])
	to, toOK := minuteOfDay(hours["to"])
	if !fromOK || !toOK || from >= to {
		l.fail(`"hours" must be {"from":"HH:MM","to":"HH:MM"} with from before to`)
		return
	}
	request.FromMinute, request.ToMinute = from, to
}

func minuteOfDay(value any) (int, bool) {
	s, ok := value.(string)
	if !ok || !timeShape.MatchString(s) {
		return 0, false
	}
	hour, _ := strconv.Atoi(s[:2])
	minute, _ := strconv.Atoi(s[3:])
	return hour*60 + minute, true
}

func (l requestLine) budget(value any) Budget {
	fields, ok := value.(object)
	if !ok {
		l.fail(`"budget" must be an object`)
		return Budget{}
	}
	switch fields["kind"] {
	case string(IndividualBudget):
		amount, ok := money(fields["amount"])
		if !ok {
			l.fail(`"budget.amount" must be a whole number of VND`)
		}
		return Budget{Kind: IndividualBudget, LimitVnd: amount, Members: []Member{{ID: IndividualMemberID}}}
	case string(GroupBudget):
		total, ok := money(fields["total"])
		if !ok {
			l.fail(`"budget.total" must be a whole number of VND`)
		}
		return Budget{Kind: GroupBudget, LimitVnd: total, Members: l.members(fields["members"])}
	}
	l.fail(`"budget.kind" must be individual or group`)
	return Budget{}
}

func (l requestLine) members(value any) []Member {
	list, _ := value.([]any)
	if len(list) == 0 {
		l.fail(`"budget.members" must be a non-empty list`)
		return nil
	}
	members := make([]Member, 0, len(list))
	seen := map[string]bool{}
	for i, entry := range list {
		position := strconv.Itoa(i + 1)
		fields, _ := entry.(object)
		id, ok := fields["id"].(string)
		if !ok || id == "" {
			l.fail(`"budget.members" member ` + position + ` needs a non-empty "id"`)
			continue
		}
		if seen[id] {
			l.fail(`"budget.members" ids must be unique, member ` + position + " repeats one")
			continue
		}
		seen[id] = true
		member := Member{ID: id}
		if fields["cap"] != nil {
			limit, ok := money(fields["cap"])
			if !ok {
				l.fail(`"cap" of member ` + position + " must be a whole number of VND or null")
			}
			member.CapVnd = &limit
		}
		members = append(members, member)
	}
	return members
}

// interests needs a list for every member. Entries of other members are
// ignored, as in the scorer.
func (l requestLine) interests(value any, members []Member) map[string][]string {
	fields, ok := value.(object)
	if !ok {
		l.fail(`"interests" must map each member to a list of strings`)
		return nil
	}
	interests := map[string][]string{}
	for i, member := range members {
		list, ok := texts(fields[member.ID])
		if !ok {
			// A member ID is input, so the position identifies the member.
			who := "member " + strconv.Itoa(i+1)
			if member.ID == IndividualMemberID {
				who = IndividualMemberID
			}
			l.fail(`"interests" of ` + who + " must be a list of strings")
			continue
		}
		interests[member.ID] = list
	}
	return interests
}
