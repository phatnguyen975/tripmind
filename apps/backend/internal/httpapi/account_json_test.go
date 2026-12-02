package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestUnknownFieldIssuesSortAndEscapeJSONPointers(t *testing.T) {
	fields := map[string]json.RawMessage{
		"z":        json.RawMessage(`true`),
		"x/y~name": json.RawMessage(`1`),
		"a":        json.RawMessage(`null`),
		"known":    json.RawMessage(`"value"`),
	}

	issues := unknownFieldIssues(fields, "known")
	want := []string{"/a", "/x~1y~0name", "/z"}
	if len(issues) != len(want) {
		t.Fatalf("got %d issues, want %d: %#v", len(issues), len(want), issues)
	}
	for i, pointer := range want {
		if issues[i].Pointer != pointer || issues[i].Code != "invalid" || issues[i].Message != "Remove this unsupported field." {
			t.Errorf("issue[%d] = %#v, want pointer %q and the standard unknown-field issue", i, issues[i], pointer)
		}
	}
}

func TestReadJSONObjectPreservesTransportRejections(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name   string
		body   string
		media  string
		status int
	}{
		{name: "unsupported media", body: `{}`, media: "text/plain", status: http.StatusUnsupportedMediaType},
		{name: "malformed JSON", body: `{`, media: "application/json", status: http.StatusBadRequest},
		{name: "multiple values", body: `{} {}`, media: "application/json", status: http.StatusBadRequest},
		{name: "body limit", body: `{"value":"` + strings.Repeat("x", 128<<10) + `"}`, media: "application/json", status: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			router := gin.New()
			router.POST("/", func(c *gin.Context) {
				_, _, ok := readJSONObject(c)
				if !ok {
					return
				}
				t.Fatal("invalid transport input was accepted")
			})
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.media)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || response.Header().Get("Content-Type") != "application/problem+json" {
				t.Fatalf("response = (%d, %s), want status %d problem+json", response.Code, response.Body.String(), test.status)
			}
			if response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(response.Body.String(), "urn:tripmind:problem:") {
				t.Fatalf("response lacks the standard problem headers/body: headers=%v body=%s", response.Header(), response.Body.String())
			}
		})
	}
}
