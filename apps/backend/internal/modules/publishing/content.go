// Package publishing owns the rules of moment posts and their reactions.
package publishing

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Field error codes, as the HTTP contract names them.
const (
	CodeRequired = "required"
	CodeTooLong  = "tooLong"
	CodeInvalid  = "invalid"
)

// ContentPointer is the JSON Pointer of the content document in a publish or
// edit request. Every field error points at or below it.
const ContentPointer = "/content"

// TextMaxLength is the most Unicode code points a moment may hold.
const TextMaxLength = 5000

// MaxFieldErrors bounds the errors one document can return.
const MaxFieldErrors = 20

// FieldError locates one rejected part of a document.
type FieldError struct {
	// Pointer is a JSON Pointer (RFC 6901) into the request body.
	Pointer string
	// Code is CodeRequired, CodeTooLong or CodeInvalid.
	Code string
}

// MomentContent is a document the content rule accepted.
type MomentContent struct {
	// Document is the submitted document, byte for byte.
	Document []byte
	// Digest is the SHA-256 of the canonical form of the document: compact
	// JSON with object keys sorted and strings decoded then re-encoded, so key
	// order, whitespace and character escapes do not change it.
	Digest [sha256.Size]byte
}

// ValidateMomentContent applies the moment content rule to a Tiptap JSON
// document. It returns the field errors that reject the document, or the
// accepted content with no errors. It never changes the document and does no
// I/O, so publish, edit and promotion submission can share it.
//
// The supported subset is paragraphs, level 2 and 3 headings, bullet and
// ordered lists nested at most three levels deep, blockquotes, hard breaks,
// and bold, italic, strike and http(s) link marks. Anything else, a repeated
// duplicate key included, is invalid at the offending element. Text length is
// counted in Unicode code points over all text plus one per hard break, after
// trimming whitespace at both ends of the whole document, and must be 1 to
// 5,000.
func ValidateMomentContent(document []byte) (MomentContent, []FieldError) {
	if len(bytes.TrimSpace(document)) == 0 {
		return MomentContent{}, []FieldError{{Pointer: ContentPointer, Code: CodeRequired}}
	}
	if !utf8.Valid(document) {
		return MomentContent{}, []FieldError{{Pointer: ContentPointer, Code: CodeInvalid}}
	}
	root, duplicates, err := parseDocument(document)
	if err != nil {
		return MomentContent{}, []FieldError{{Pointer: ContentPointer, Code: CodeInvalid}}
	}
	if root == nil {
		return MomentContent{}, []FieldError{{Pointer: ContentPointer, Code: CodeRequired}}
	}
	if hasUnpairedSurrogate(document) {
		return MomentContent{}, []FieldError{{Pointer: ContentPointer, Code: CodeInvalid}}
	}

	v := &validator{}
	for _, pointer := range duplicates {
		v.invalid(pointer)
	}
	v.document(root)
	if len(v.errs) > 0 {
		return MomentContent{}, v.errs
	}

	length := utf8.RuneCountInString(strings.TrimFunc(v.stream.String(), unicode.IsSpace))
	switch {
	case length == 0:
		return MomentContent{}, []FieldError{{Pointer: ContentPointer, Code: CodeRequired}}
	case length > TextMaxLength:
		return MomentContent{}, []FieldError{{Pointer: ContentPointer, Code: CodeTooLong}}
	}
	canonical, err := json.Marshal(root)
	if err != nil {
		// A validated tree holds only strings, numbers, arrays and objects.
		return MomentContent{}, []FieldError{{Pointer: ContentPointer, Code: CodeInvalid}}
	}
	return MomentContent{Document: bytes.Clone(document), Digest: sha256.Sum256(canonical)}, nil
}
