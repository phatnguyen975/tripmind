package httpapi

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRejectUnknownSortsAndEscapesJSONPointers(t *testing.T) {
	router := gin.New()
	router.POST("/", func(c *gin.Context) {
		request, ok := ReadRequestObject(c)
		if !ok {
			return
		}
		request.RejectUnknown("known")
		request.WriteInvalidIfAny(c)
	})
	request := httptest.NewRequest(http.MethodPost, "/",
		strings.NewReader(`{"z":true,"x/y~name":1,"a":null,"known":"value"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	body := response.Body.String()
	for _, want := range []string{`"pointer":"/a"`, `"pointer":"/x~1y~0name"`, `"pointer":"/z"`} {
		if !strings.Contains(body, want) {
			t.Errorf("response %s does not contain %s", body, want)
		}
	}
	for _, wantOrder := range []string{`/a`, `/x~1y~0name`, `/z`} {
		if strings.Index(body, wantOrder) < strings.Index(body, `/a`) {
			t.Errorf("unknown-field issues are not sorted: %s", body)
		}
	}
}

func TestReadRequestObjectPreservesTransportRejections(t *testing.T) {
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
		{name: "body limit", body: `{"value":"` + strings.Repeat("x", RequestBodyLimit) + `"}`, media: "application/json", status: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			router := gin.New()
			router.POST("/", func(c *gin.Context) {
				if _, ok := ReadRequestObject(c); !ok {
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

func TestReadRequestObjectCollectsFieldIssues(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/", func(c *gin.Context) {
		request, ok := ReadRequestObject(c)
		if !ok {
			return
		}
		request.NonEmptyString("required", 3, "Enter a value.")
		request.NonEmptyString("empty", 3, "Enter a value.")
		request.String("tooLong", 2, "Use a short value.")
		request.String("wrongType", 2, "Use a string.")
		request.WriteInvalidIfAny(c)
	})
	request := httptest.NewRequest(http.MethodPost, "/",
		strings.NewReader(`{"empty":"","tooLong":"abc","wrongType":1}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	body := response.Body.String()
	for _, want := range []string{
		`"pointer":"/required","code":"required"`,
		`"pointer":"/empty","code":"invalid"`,
		`"pointer":"/tooLong","code":"tooLong"`,
		`"pointer":"/wrongType","code":"invalid"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("response %s does not contain %s", body, want)
		}
	}
}

func TestInvalidStringUsesOneInvalidCodeForEveryRejection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/", func(c *gin.Context) {
		request, ok := ReadRequestObject(c)
		if !ok {
			return
		}
		request.InvalidString("missing", 4, "Enter a value.")
		request.InvalidString("empty", 4, "Enter a value.")
		request.InvalidString("tooLong", 2, "Enter a value.")
		request.InvalidString("wrongType", 4, "Enter a value.")
		request.WriteInvalidIfAny(c)
	})
	request := httptest.NewRequest(http.MethodPost, "/",
		strings.NewReader(`{"empty":"","tooLong":"abc","wrongType":1}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	body := response.Body.String()
	for _, pointer := range []string{"/missing", "/empty", "/tooLong", "/wrongType"} {
		want := `"pointer":"` + pointer + `","code":"invalid"`
		if !strings.Contains(body, want) {
			t.Errorf("response %s does not contain %s", body, want)
		}
	}
	if strings.Contains(body, `"code":"required"`) || strings.Contains(body, `"code":"tooLong"`) {
		t.Errorf("response %s distinguishes rejections that must stay invalid", body)
	}
}

func TestHasIssuesReportsCollectedIssues(t *testing.T) {
	got := map[string]bool{}
	router := gin.New()
	router.POST("/", func(c *gin.Context) {
		request, ok := ReadRequestObject(c)
		if !ok {
			return
		}
		got["before"] = request.HasIssues()
		request.RejectUnknown("known")
		got["after"] = request.HasIssues()
		c.Status(http.StatusNoContent)
	})
	for _, body := range []string{`{"known":1}`, `{"other":1}`} {
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(httptest.NewRecorder(), request)
		if got["before"] || got["after"] != (body == `{"other":1}`) {
			t.Errorf("%s: HasIssues before = %t, after = %t", body, got["before"], got["after"])
		}
	}
}

func TestIssuesListsTheCollectedIssuesInOrderAsACopy(t *testing.T) {
	var got []RequestFieldIssue
	router := gin.New()
	router.POST("/", func(c *gin.Context) {
		request, ok := ReadRequestObject(c)
		if !ok {
			return
		}
		request.RejectUnknown("known")
		request.AddIssue("/known", FieldRequired, "Send it.")
		got = request.Issues()
		got[0].Pointer = "/changed"
		if request.Issues()[0].Pointer == "/changed" {
			t.Error("Issues returned the collected slice itself")
		}
		c.Status(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"b":1,"a":2}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(httptest.NewRecorder(), request)
	want := []RequestFieldIssue{
		{Pointer: "/changed", Code: FieldInvalid, Message: "Remove this unsupported field."},
		{Pointer: "/b", Code: FieldInvalid, Message: "Remove this unsupported field."},
		{Pointer: "/known", Code: FieldRequired, Message: "Send it."},
	}
	want[0].Pointer = "/changed"
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Issues() = %+v, want %+v", got, want)
	}
}
