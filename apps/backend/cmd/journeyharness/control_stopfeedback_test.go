package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A malformed request is refused before the database is reached, so these
// cases need none.
func TestStopFeedbackControlsRefuseMalformedRequests(t *testing.T) {
	mux := http.NewServeMux()
	registerStopFeedbackControlRoutes(mux, nil, time.Now)

	const backdate = "/stop-feedback/schedules/backdate"
	const remove = "/groups/remove-member"
	const id = "7f9c24e8-3b12-4a6d-9a51-2f0c6f8e1a01"
	cases := map[string]struct{ path, body string }{
		"backdate without a body":        {backdate, ``},
		"backdate with a bad schedule":   {backdate, `{"scheduleId":"nope","days":3}`},
		"backdate without days":          {backdate, `{"scheduleId":"` + id + `"}`},
		"backdate with zero days":        {backdate, `{"scheduleId":"` + id + `","days":0}`},
		"backdate with too many days":    {backdate, `{"scheduleId":"` + id + `","days":3651}`},
		"backdate with an unknown field": {backdate, `{"scheduleId":"` + id + `","days":3,"all":true}`},
		"remove without a body":          {remove, ``},
		"remove with a bad group":        {remove, `{"groupId":"nope","email":"linh@example.test"}`},
		"remove without an email":        {remove, `{"groupId":"` + id + `","email":" "}`},
		"remove with an unknown field":   {remove, `{"groupId":"` + id + `","email":"linh@example.test","all":true}`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, c.path, bytes.NewBufferString(c.body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
			}
		})
	}
}
