//go:build integration

package planningintegration

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/tests/internal/contractschema"
)

const agentEventsItem = "paths/planning/agent-run-events.yaml"

// progressEvents states the events that the stream operation describes: named
// progress, identified by the revision of their data, which is a run snapshot.
var progressEvents = contractschema.EventRules{
	Name: "progress", RevisionField: "progressRevision",
	DataSchema: "components/schemas/planning/agent-run.yaml",
}

const (
	queuedSnapshot = `{"runId":"125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13","inputRevision":1,"progressRevision":1,` +
		`"state":"queued","phase":"proposal","milestone":"queued","proposalAvailable":false,"resultAvailable":false,` +
		`"actions":{"editSelection":false,"confirmSelection":false,"adoptResult":false},"selectionRevision":null,"outcome":null}`
	firstEvent     = "id: 1\nevent: progress\ndata: " + queuedSnapshot + "\n\n"
	contractStream = firstEvent + ": heartbeat\n\n"
)

// FEAT-006-T07.6-AC-01
func TestContractChecksEveryProgressEvent(t *testing.T) {
	contracts := contractschema.New(t)
	stream := contracts.ResponseOf(t, agentEventsItem, "get", "200")
	check := func(body string) error {
		return contracts.ValidateEvents(t, stream, progressEvents, []byte(body))
	}
	changed := func(old, replacement string) string {
		return strings.Replace(contractStream, old, replacement, 1)
	}
	second := strings.Replace(strings.Replace(firstEvent, "id: 1", "id: 2", 1), `"progressRevision":1`, `"progressRevision":2`, 1)
	for name, malformed := range map[string]string{
		"no id":                           changed("id: 1\n", ""),
		"id that is not decimal":          changed("id: 1", "id: +1"),
		"id unlike the revision":          changed("id: 1", "id: 2"),
		"no event name":                   changed("event: progress\n", ""),
		"another event name":              changed("event: progress", "event: status"),
		"no data":                         changed("data: "+queuedSnapshot+"\n", ""),
		"data that is not JSON":           changed(queuedSnapshot, "{"),
		"data outside the schema":         changed(`"state":"queued"`, `"state":"bogus"`),
		"data with an undocumented field": changed(`"outcome":null`, `"outcome":null,"actor":"x"`),
		"a later event outside it":        contractStream + strings.Replace(second, `"phase":"proposal"`, `"phase":"other"`, 1),
		"an unknown field":                changed("event: progress", "retry: 5\nevent: progress"),
		"a second id":                     changed("event: progress", "id: 1\nevent: progress"),
		"no final blank line":             strings.TrimSuffix(firstEvent, "\n"),
		"no event at all":                 ": heartbeat\n\n",
		"nothing":                         "",
	} {
		t.Run(name, func(t *testing.T) {
			if err := check(contractStream + second); err != nil {
				t.Fatalf("the documented events were refused: %v", err)
			}
			if malformed == contractStream {
				t.Fatal("the case changes nothing")
			}
			if err := check(malformed); err == nil {
				t.Errorf("accepted %q", malformed)
			}
		})
	}
}

// FEAT-006-T07.6-AC-01: an event stream is never checked as one JSON value, and
// only an event stream is checked event by event.
func TestContractRefusesAnEventStreamReadAsJSON(t *testing.T) {
	contracts := contractschema.New(t)
	stream := contracts.ResponseOf(t, agentEventsItem, "get", "200")
	text, err := json.Marshal(contractStream)
	if err != nil {
		t.Fatal(err)
	}

	if err := contracts.Validate(t, stream, text); err == nil {
		t.Error("a JSON string was accepted as an event stream")
	}
	snapshot := contracts.ResponseOf(t, "paths/planning/agent-run.yaml", "get", "200")
	if err := contracts.ValidateEvents(t, snapshot, progressEvents, []byte(contractStream)); err == nil {
		t.Error("a JSON response was checked as an event stream")
	}
}
