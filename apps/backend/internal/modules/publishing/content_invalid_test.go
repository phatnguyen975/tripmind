package publishing

import (
	"reflect"
	"strings"
	"testing"
)

const (
	para = `{"type":"paragraph","content":[{"type":"text","text":"a"}]}`
)

func rawDoc(blocks ...string) string {
	return `{"type":"doc","content":[` + strings.Join(blocks, ",") + `]}`
}

// withMarks is a paragraph whose one text node carries the given marks.
func withMarks(marks string) string {
	return `{"type":"paragraph","content":[{"type":"text","text":"a","marks":[` + marks + `]}]}`
}

func link(attrs string) string {
	return `{"type":"link","attrs":` + attrs + `}`
}

// nestedList builds a bullet list nested the given number of levels deep. Each
// item holds a paragraph and, below the innermost level, the next list.
func nestedList(levels int) string {
	if levels == 0 {
		return ""
	}
	item := `{"type":"listItem","content":[` + para
	if inner := nestedList(levels - 1); inner != "" {
		item += "," + inner
	}
	return `{"type":"bulletList","content":[` + item + `]}]}`
}

func invalidAt(pointers ...string) []FieldError {
	errors := make([]FieldError, len(pointers))
	for i, pointer := range pointers {
		errors[i] = FieldError{Pointer: pointer, Code: CodeInvalid}
	}
	return errors
}

// TestMomentContentRejectsUnsupportedContent covers FEAT-012-T01.2-AC-02.
func TestMomentContentRejectsUnsupportedContent(t *testing.T) {
	const textAt = "/content/content/0/content/0"
	for _, test := range []struct {
		name     string
		document string
		want     []FieldError
	}{
		{"image node", rawDoc(para, `{"type":"image","attrs":{"src":"https://example.com/a.png"}}`), invalidAt("/content/content/1")},
		{"level 1 heading", rawDoc(`{"type":"heading","attrs":{"level":1},"content":[{"type":"text","text":"a"}]}`), invalidAt("/content/content/0/attrs/level")},
		{"level 4 heading", rawDoc(`{"type":"heading","attrs":{"level":4},"content":[{"type":"text","text":"a"}]}`), invalidAt("/content/content/0/attrs/level")},
		{"code block", rawDoc(`{"type":"codeBlock","content":[{"type":"text","text":"a"}]}`), invalidAt("/content/content/0")},
		{"underline mark", rawDoc(withMarks(`{"type":"underline"}`)), invalidAt(textAt + "/marks/0")},
		{"code mark", rawDoc(withMarks(`{"type":"code"}`)), invalidAt(textAt + "/marks/0")},
		{"javascript link", rawDoc(withMarks(link(`{"href":"javascript:alert(1)"}`))), invalidAt(textAt + "/marks/0/attrs/href")},
		{"data link", rawDoc(withMarks(link(`{"href":"data:text/html,x"}`))), invalidAt(textAt + "/marks/0/attrs/href")},
		{"relative link", rawDoc(withMarks(link(`{"href":"/food"}`))), invalidAt(textAt + "/marks/0/attrs/href")},
		{"link with a space", rawDoc(withMarks(link(`{"href":"https://example.com/a b"}`))), invalidAt(textAt + "/marks/0/attrs/href")},
		{"link without href", rawDoc(withMarks(link(`{}`))), invalidAt(textAt + "/marks/0/attrs")},
		{"link without attrs", rawDoc(withMarks(`{"type":"link"}`)), invalidAt(textAt + "/marks/0")},
		{"unknown link attribute", rawDoc(withMarks(link(`{"href":"https://example.com","onclick":"x"}`))), invalidAt(textAt + "/marks/0/attrs/onclick")},
		{"link class", rawDoc(withMarks(link(`{"href":"https://example.com","class":"big"}`))), invalidAt(textAt + "/marks/0/attrs/class")},
		{"link target other than blank", rawDoc(withMarks(link(`{"href":"https://example.com","target":"_top"}`))), invalidAt(textAt + "/marks/0/attrs/target")},
		{"list nested four levels", rawDoc(nestedList(4)), invalidAt("/content/content/0/content/0/content/1/content/0/content/1/content/0/content/1")},
		{"same mark twice", rawDoc(withMarks(`{"type":"bold"},{"type":"italic"},{"type":"bold"}`)), invalidAt(textAt + "/marks/2")},
		{"unknown property on a paragraph", rawDoc(`{"type":"paragraph","align":"left"}`), invalidAt("/content/content/0/align")},
		{"unknown property on text", rawDoc(`{"type":"paragraph","content":[{"type":"text","text":"a","style":"x"}]}`), invalidAt(textAt + "/style")},
		{"hard break with marks", rawDoc(`{"type":"paragraph","content":[{"type":"hardBreak","marks":[]}]}`), invalidAt(textAt + "/marks")},
		{"unknown property on the document", `{"type":"doc","version":1,"content":[` + para + `]}`, invalidAt("/content/version")},
		{"node without a type", rawDoc(`{"content":[]}`), invalidAt("/content/content/0")},
		{"node type not a string", rawDoc(`{"type":3}`), invalidAt("/content/content/0/type")},
		{"content that is not an array", `{"type":"doc","content":"text"}`, invalidAt("/content/content")},
		{"document that is not a doc", `{"type":"paragraph","content":[]}`, invalidAt("/content/type")},
		{"document that is an array", `[]`, invalidAt("/content")},
		{"document that is text", `"hello"`, invalidAt("/content")},
		{"malformed JSON", `{"type":"doc",`, invalidAt("/content")},
		{"data after the document", rawDoc(para) + ` {}`, invalidAt("/content")},
		{"duplicate key", `{"type":"doc","type":"doc","content":[` + para + `]}`, invalidAt("/content/type")},
		{"empty text node", rawDoc(`{"type":"paragraph","content":[{"type":"text","text":""}]}`), invalidAt(textAt + "/text")},
		{"text node without text", rawDoc(`{"type":"paragraph","content":[{"type":"text"}]}`), invalidAt(textAt)},
		{"text with a NUL character", rawDoc(`{"type":"paragraph","content":[{"type":"text","text":"a\u0000b"}]}`), invalidAt(textAt + "/text")},
		{"heading without attrs", rawDoc(`{"type":"heading","content":[{"type":"text","text":"a"}]}`), invalidAt("/content/content/0")},
		{"first list child is not a paragraph", rawDoc(`{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"heading","attrs":{"level":2}}]}]}`), invalidAt("/content/content/0/content/0/content/0")},
		{"empty list", rawDoc(`{"type":"bulletList","content":[]}`), invalidAt("/content/content/0/content")},
		{"blockquote inside a blockquote", rawDoc(`{"type":"blockquote","content":[{"type":"blockquote","content":[` + para + `]}]}`), invalidAt("/content/content/0/content/0")},
		{"ordered list start of 0", rawDoc(`{"type":"orderedList","attrs":{"start":0},"content":[{"type":"listItem","content":[` + para + `]}]}`), invalidAt("/content/content/0/attrs/start")},
		{"ordered list start that is not whole", rawDoc(`{"type":"orderedList","attrs":{"start":1.5},"content":[{"type":"listItem","content":[` + para + `]}]}`), invalidAt("/content/content/0/attrs/start")},
		{"too many blocks", `{"type":"doc","content":[` + strings.TrimSuffix(strings.Repeat(para+",", 201), ",") + `]}`, invalidAt("/content/content")},
		{"lone high surrogate escape", rawDoc(`{"type":"paragraph","content":[{"type":"text","text":"a\ud800b"}]}`), invalidAt("/content")},
		{"lone low surrogate escape", rawDoc(`{"type":"paragraph","content":[{"type":"text","text":"a\udc00b"}]}`), invalidAt("/content")},
		{"high surrogate followed by a letter", rawDoc(`{"type":"paragraph","content":[{"type":"text","text":"\ud83dx"}]}`), invalidAt("/content")},
		{"reversed surrogate pair", rawDoc(`{"type":"paragraph","content":[{"type":"text","text":"\ude00\ud83d"}]}`), invalidAt("/content")},
		{"lone surrogate in a link", rawDoc(withMarks(link(`{"href":"https://example.com/\ud800"}`))), invalidAt("/content")},
		{"two offenders are both reported", rawDoc(`{"type":"image"}`, `{"type":"codeBlock"}`), invalidAt("/content/content/0", "/content/content/1")},
		{"an unsupported node hides the length rule", rawDoc(`{"type":"image"}`), invalidAt("/content/content/0")},
	} {
		t.Run(test.name, func(t *testing.T) {
			accepted, got := ValidateMomentContent([]byte(test.document))
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("errors = %+v, want %+v", got, test.want)
			}
			if !reflect.DeepEqual(accepted, MomentContent{}) {
				t.Fatalf("a rejected document returned content %+v, want none", accepted)
			}
		})
	}
}

// TestMomentContentCapsFieldErrors keeps the response bounded when a document
// has many offenders.
func TestMomentContentCapsFieldErrors(t *testing.T) {
	blocks := make([]string, 100)
	for i := range blocks {
		blocks[i] = `{"type":"image"}`
	}
	_, got := ValidateMomentContent([]byte(rawDoc(blocks...)))
	if len(got) != MaxFieldErrors {
		t.Fatalf("field errors = %d, want %d", len(got), MaxFieldErrors)
	}
}

// TestMomentContentAcceptsWhatLooksLikeASurrogateEscape keeps the check from
// over-rejecting: a valid pair, a literal U+FFFD and an escaped backslash
// followed by the text "ud800" are all ordinary text.
func TestMomentContentAcceptsWhatLooksLikeASurrogateEscape(t *testing.T) {
	for name, text := range map[string]string{
		"valid pair":           `\ud83d\ude00`,
		"literal U+FFFD":       "\ufffd and \uFFFD",
		"escaped backslash":    `\\ud800`,
		"backslash then quote": `a\\\"b`,
		"BMP escape":           `\u00e9\u1ebf`,
	} {
		document := rawDoc(`{"type":"paragraph","content":[{"type":"text","text":"` + text + `"}]}`)
		if _, errs := ValidateMomentContent([]byte(document)); len(errs) != 0 {
			t.Errorf("%s: errors = %+v, want the document accepted", name, errs)
		}
	}
}
