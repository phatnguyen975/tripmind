package httpapi

import (
	"bufio"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// RequestBodyLimit caps JSON request bodies before decoding.
const RequestBodyLimit = 128 << 10

const (
	FieldRequired     = "required"
	FieldInvalid      = "invalid"
	FieldTooLong      = "tooLong"
	FieldWeakPassword = "weakPassword"
)

// RequestFieldIssue describes one rejected request field using the published
// invalid-input problem shape.
type RequestFieldIssue struct {
	Pointer string `json:"pointer"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// RequestObject accumulates a decoded JSON object and its field issues so a
// handler can validate the whole request before applying business rules.
type RequestObject struct {
	values map[string]json.RawMessage
	issues []RequestFieldIssue
}

// Raw returns an object's original JSON value for a caller-specific decoder.
func (r *RequestObject) Raw(name string) (json.RawMessage, bool) {
	value, ok := r.values[name]
	return value, ok
}

// ReadRequestObject decodes one bounded JSON object. Transport failures are
// written immediately; field-shape failures are collected for the caller.
func ReadRequestObject(c *gin.Context) (*RequestObject, bool) {
	if !requireJSON(c) {
		return nil, false
	}

	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, RequestBodyLimit))
	var raw json.RawMessage
	if decoder.Decode(&raw) != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		WriteProblem(c, http.StatusBadRequest, gin.H{
			"type": "urn:tripmind:problem:invalid-json", "title": "Invalid JSON request",
			"detail": "Send a valid JSON request body and try again.",
		})
		return nil, false
	}

	var values map[string]json.RawMessage
	request := &RequestObject{values: map[string]json.RawMessage{}}
	if err := json.Unmarshal(raw, &values); err != nil || values == nil {
		request.addIssue("", FieldInvalid, "Send a JSON object.")
		return request, true
	}
	request.values = values
	return request, true
}

// ReadOptionalRequestObject is ReadRequestObject for an operation whose body is
// optional. A request that sends no body at all is an empty object, whatever
// its media type; any body that is sent must be a bounded JSON object.
func ReadOptionalRequestObject(c *gin.Context) (*RequestObject, bool) {
	body := bufio.NewReader(c.Request.Body)
	if _, err := body.Peek(1); err == io.EOF {
		return &RequestObject{values: map[string]json.RawMessage{}}, true
	}
	c.Request.Body = io.NopCloser(body)
	return ReadRequestObject(c)
}

// String reads a required string field and reports missing, type and length
// issues with the standard codes. The value is still returned when it is too
// long so callers can avoid duplicating a more specific issue.
func (r *RequestObject) String(name string, maxChars int, message string) (string, bool) {
	return r.stringField(name, maxChars, FieldRequired, FieldInvalid, FieldTooLong, message)
}

// InvalidString reads a required non-empty string and reports every rejection
// as invalid. Use it where the published contract does not distinguish a
// missing, malformed or over-long field.
func (r *RequestObject) InvalidString(name string, maxChars int, message string) (string, bool) {
	out, ok := r.stringField(name, maxChars, FieldInvalid, FieldInvalid, FieldInvalid, message)
	if ok && out == "" {
		r.addIssue("/"+name, FieldInvalid, message)
		return out, false
	}
	return out, ok
}

// NonEmptyString reads a required string that must contain at least one
// character after the caller's own trimming rules are applied.
func (r *RequestObject) NonEmptyString(name string, maxChars int, message string) (string, bool) {
	out, ok := r.String(name, maxChars, message)
	if !ok {
		return out, false
	}
	if out == "" {
		r.addIssue("/"+name, FieldInvalid, message)
		return out, false
	}
	return out, true
}

func (r *RequestObject) stringField(name string, maxChars int, missingCode, invalidCode, tooLongCode, message string) (string, bool) {
	value, exists := r.values[name]
	if !exists {
		r.addIssue("/"+name, missingCode, message)
		return "", false
	}
	var out string
	if json.Unmarshal(value, &out) != nil || string(value) == "null" {
		r.addIssue("/"+name, invalidCode, message)
		return "", false
	}
	if utf8.RuneCountInString(out) > maxChars {
		r.addIssue("/"+name, tooLongCode, message)
		return out, false
	}
	return out, true
}

// AddIssue records a field issue discovered by a caller-specific rule.
func (r *RequestObject) AddIssue(pointer, code, message string) {
	r.addIssue(pointer, code, message)
}

func (r *RequestObject) addIssue(pointer, code, message string) {
	r.issues = append(r.issues, RequestFieldIssue{Pointer: pointer, Code: code, Message: message})
}

// RejectUnknown adds an invalid issue for each undeclared field in stable order.
func (r *RequestObject) RejectUnknown(allowed ...string) {
	known := make(map[string]struct{}, len(allowed))
	for _, name := range allowed {
		known[name] = struct{}{}
	}

	unknown := make([]string, 0)
	for name := range r.values {
		if _, ok := known[name]; !ok {
			unknown = append(unknown, name)
		}
	}
	sort.Strings(unknown)
	for _, name := range unknown {
		r.addIssue("/"+escapeJSONPointer(name), FieldInvalid, "Remove this unsupported field.")
	}
}

// Issues returns a copy of the field issues collected so far, in the order they
// were found.
func (r *RequestObject) Issues() []RequestFieldIssue { return slices.Clone(r.issues) }

// HasIssues reports whether any field issue has been collected so far.
func (r *RequestObject) HasIssues() bool { return len(r.issues) > 0 }

// WriteInvalidIfAny writes the collected issues and reports whether the
// handler must stop. The caller decides when validation is complete.
func (r *RequestObject) WriteInvalidIfAny(c *gin.Context) bool {
	if len(r.issues) == 0 {
		return false
	}
	WriteInvalidInput(c, r.issues)
	return true
}

func escapeJSONPointer(name string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
}

func requireJSON(c *gin.Context) bool {
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err == nil && mediaType == "application/json" {
		return true
	}
	WriteProblem(c, http.StatusUnsupportedMediaType, gin.H{
		"type": "urn:tripmind:problem:unsupported-media-type", "title": "Unsupported media type",
		"detail": "Send an application/json request body.",
	})
	return false
}
