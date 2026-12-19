package stopfeedbackapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/stopfeedback"
)

// The contract lists every rejected parameter of a stop report list, each
// with its name, a stable code and a message.
func TestInvalidListQueryNamesEveryRejectedParameter(t *testing.T) {
	const accountID = "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81"
	const schedule = "/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e/stop-reports"

	// The lists answer a cursor they cannot read with ErrInvalidQuery.
	member, memberTokens := newListRig(accounts.Authority{AccountID: accountID, Role: "member", Status: "active", AuthVersion: 1},
		&fakeLister{err: stopfeedback.ErrInvalidQuery})
	admin, adminTokens := newAdminRig(accounts.Authority{AccountID: accountID, Role: "admin", Status: "active", AuthVersion: 1},
		fakeAdminReader{listFn: func(context.Context, stopfeedback.Actor, stopfeedback.AdminListQuery) (stopfeedback.AdminReportPage, error) {
			return stopfeedback.AdminReportPage{}, stopfeedback.ErrInvalidQuery
		}})
	memberToken, err := memberTokens.Issue(accountID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	adminToken, err := adminTokens.Issue(accountID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		path string
		want []string
	}{
		{"/stop-reports?reason=expensive", []string{"reason:invalidFormat"}},
		{"/stop-reports?limit=0", []string{"limit:outOfRange"}},
		{"/stop-reports?limit=51", []string{"limit:outOfRange"}},
		{"/stop-reports?limit=ten", []string{"limit:invalidFormat"}},
		{"/stop-reports?reason=", []string{"reason:invalidFormat"}},
		{"/stop-reports?cursor=%21%21", []string{"cursor:invalidFormat"}},
		{"/stop-reports?reason=closed&reason=too_far&unknown=1&limit=0", []string{
			"limit:outOfRange", "reason:repeated", "unknown:unknownParameter",
		}},
		{schedule + "?stopId=nope&revision=abc", []string{"revision:invalidFormat", "stopId:invalidFormat"}},
		{schedule + "?revision=0", []string{"revision:outOfRange"}},
		{schedule + "?cursor=%21%21", []string{"cursor:invalidFormat"}},
		{"/admin/stop-reports?mode=hybrid&scheduleId=nope&runId=nope", []string{
			"mode:invalidFormat", "runId:invalidFormat", "scheduleId:invalidFormat",
		}},
		{"/admin/stop-reports?cursor=%21%21", []string{"cursor:invalidFormat"}},
		// The contract takes a UUID in its 36 character form. The other
		// spellings a UUID parser reads are refused under their own name.
		{"/admin/stop-reports?runId=urn:uuid:" + accountID, []string{"runId:invalidFormat"}},
		{"/admin/stop-reports?scheduleId=%7B" + accountID + "%7D", []string{"scheduleId:invalidFormat"}},
		{"/admin/stop-reports?runId=4f6d2a1b8c3e4e7ab1d29a0c5e6f7a81", []string{"runId:invalidFormat"}},
		{schedule + "?stopId=urn:uuid:" + accountID, []string{"stopId:invalidFormat"}},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			router, token := member, memberToken
			if c.path[:len("/admin")] == "/admin" {
				router, token = admin, adminToken
			}
			request := httptest.NewRequest(http.MethodGet, c.path, nil)
			request.Header.Set("Authorization", "Bearer "+token)
			recorded := httptest.NewRecorder()
			router.ServeHTTP(recorded, request)

			var problem struct {
				Type              string
				InvalidParameters []struct{ Name, Code, Message string }
			}
			if err := json.Unmarshal(recorded.Body.Bytes(), &problem); err != nil {
				t.Fatal(err)
			}
			if recorded.Code != http.StatusBadRequest || problem.Type != "urn:tripmind:problem:invalid-stop-report-query" {
				t.Fatalf("status = %d, type = %q", recorded.Code, problem.Type)
			}
			var got []string
			for _, parameter := range problem.InvalidParameters {
				got = append(got, parameter.Name+":"+parameter.Code)
				if parameter.Message == "" {
					t.Errorf("%s has no message", parameter.Name)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("invalid parameters = %v, want %v", got, c.want)
			}
		})
	}
}
