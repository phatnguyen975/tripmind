package publishing

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// docOf builds a document from top-level blocks.
func docOf(blocks ...any) []byte {
	return mustJSON(map[string]any{"type": "doc", "content": append([]any{}, blocks...)})
}

func mustJSON(value any) []byte {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return encoded
}

func text(value string, marks ...any) map[string]any {
	node := map[string]any{"type": "text", "text": value}
	if len(marks) > 0 {
		node["marks"] = marks
	}
	return node
}

func hardBreak() map[string]any { return map[string]any{"type": "hardBreak"} }

func paragraph(inline ...any) map[string]any {
	node := map[string]any{"type": "paragraph"}
	if len(inline) > 0 {
		node["content"] = inline
	}
	return node
}

func onePointer(code string) []FieldError {
	return []FieldError{{Pointer: "/content", Code: code}}
}

// TestMomentContentLength covers FEAT-012-T01.2-AC-01.
func TestMomentContentLength(t *testing.T) {
	for _, test := range []struct {
		name     string
		document []byte
		want     []FieldError
	}{
		{"no text at all", docOf(paragraph()), onePointer(CodeRequired)},
		{"no blocks", docOf(), onePointer(CodeRequired)},
		{"only spaces", docOf(paragraph(text("   "))), onePointer(CodeRequired)},
		{"only spaces and hard breaks", docOf(paragraph(text("  "), hardBreak(), text("\t"), hardBreak())), onePointer(CodeRequired)},
		{"one character", docOf(paragraph(text("a"))), nil},
		{"exactly 5000 code points", docOf(paragraph(text(strings.Repeat("a", 5000)))), nil},
		{"5001 code points", docOf(paragraph(text(strings.Repeat("a", 5001)))), onePointer(CodeTooLong)},
		{"5000 multi-byte Vietnamese characters", docOf(paragraph(text(strings.Repeat("ế", 5000)))), nil},
		{"5001 multi-byte Vietnamese characters", docOf(paragraph(text(strings.Repeat("ế", 5001)))), onePointer(CodeTooLong)},
		{"text across blocks adds up", docOf(paragraph(text(strings.Repeat("a", 2500))), paragraph(text(strings.Repeat("b", 2501)))), onePointer(CodeTooLong)},
		{"a hard break counts as one", docOf(paragraph(text(strings.Repeat("a", 2499)), hardBreak(), text(strings.Repeat("a", 2500)))), nil},
		{"a hard break counts as one above the limit", docOf(paragraph(text(strings.Repeat("a", 2500)), hardBreak(), text(strings.Repeat("a", 2500)))), onePointer(CodeTooLong)},
		{"whitespace around the whole document is trimmed", docOf(paragraph(text("  \n"), hardBreak()), paragraph(text(strings.Repeat("a", 5000)), hardBreak(), text(" \t"))), nil},
		{"whitespace inside the document counts", docOf(paragraph(text("a" + strings.Repeat(" ", 4999) + "b"))), onePointer(CodeTooLong)},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, got := ValidateMomentContent(test.document)
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("errors = %+v, want %+v", got, test.want)
			}
		})
	}
}
