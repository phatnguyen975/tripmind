package httpapi

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

// accountRequestBodyLimit caps account request bodies before JSON decoding.
const accountRequestBodyLimit = 128 << 10

type requestFieldIssue struct {
	Pointer string `json:"pointer"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func readJSONObject(c *gin.Context) (map[string]json.RawMessage, bool, bool) {
	if !requireJSON(c) {
		return nil, false, false
	}

	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, accountRequestBodyLimit))
	var raw json.RawMessage
	if decoder.Decode(&raw) != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		accountProblem(c, http.StatusBadRequest, "invalid-json", "Invalid JSON request", "Send a valid JSON request body and try again.")
		return nil, false, false
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, false, true
	}
	return fields, true, true
}

func requireJSON(c *gin.Context) bool {
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err == nil && mediaType == "application/json" {
		return true
	}
	accountProblem(c, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type", "Send an application/json request body.")
	return false
}

func unknownFieldIssues(fields map[string]json.RawMessage, allowed ...string) []requestFieldIssue {
	known := make(map[string]struct{}, len(allowed))
	for _, name := range allowed {
		known[name] = struct{}{}
	}

	var unknown []string
	for name := range fields {
		if _, ok := known[name]; !ok {
			unknown = append(unknown, name)
		}
	}
	sort.Strings(unknown)

	issues := make([]requestFieldIssue, 0, len(unknown))
	for _, name := range unknown {
		pointer := strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
		issues = append(issues, requestFieldIssue{Pointer: "/" + pointer, Code: "invalid", Message: "Remove this unsupported field."})
	}
	return issues
}

func writeInvalidInputProblem(c *gin.Context, issues []requestFieldIssue) {
	writeInvalidInputProblemWithErrors(c, issues)
}

func writeInvalidInputProblemWithErrors(c *gin.Context, issues any) {
	writeProblem(c, http.StatusUnprocessableEntity, gin.H{
		"type": "urn:tripmind:problem:invalid-input", "title": "Invalid request fields",
		"detail": "Correct the listed fields and try again.", "errors": issues,
	})
}
