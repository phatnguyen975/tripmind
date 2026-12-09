package publishing

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

// richDocument uses every supported construct: a level 2 heading, a bold
// phrase, a bulleted list nested three levels deep, a blockquote, a hard break
// and a link with the attributes the editor emits.
const richDocument = `{
  "type": "doc",
  "content": [
    {"type": "heading", "attrs": {"level": 2}, "content": [{"type": "text", "text": "Breakfast walk"}]},
    {"type": "paragraph", "content": [
      {"type": "text", "text": "Bánh mì at dawn,"},
      {"type": "text", "marks": [{"type": "bold"}, {"type": "italic"}, {"type": "strike"}], "text": " best in District 1"},
      {"type": "hardBreak"},
      {"type": "text", "marks": [{"type": "link", "attrs": {"href": "https://example.com/food", "target": "_blank", "rel": "noopener noreferrer nofollow", "class": null}}], "text": "Stall map"}
    ]},
    {"type": "bulletList", "content": [
      {"type": "listItem", "content": [
        {"type": "paragraph", "content": [{"type": "text", "text": "Level one"}]},
        {"type": "orderedList", "attrs": {"start": 3, "type": null}, "content": [
          {"type": "listItem", "content": [
            {"type": "paragraph", "content": [{"type": "text", "text": "Level two"}]},
            {"type": "bulletList", "content": [
              {"type": "listItem", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "Level three"}]}]}
            ]}
          ]}
        ]}
      ]}
    ]},
    {"type": "blockquote", "content": [
      {"type": "paragraph", "content": [{"type": "text", "text": "Worth the queue"}]},
      {"type": "orderedList", "content": [{"type": "listItem", "content": [{"type": "paragraph"}]}]}
    ]}
  ]
}`

// TestMomentContentAcceptedUnchanged covers FEAT-012-T01.2-AC-03.
func TestMomentContentAcceptedUnchanged(t *testing.T) {
	input := []byte(richDocument)
	accepted, errs := ValidateMomentContent(input)
	if len(errs) != 0 {
		t.Fatalf("errors = %+v, want the document accepted", errs)
	}
	if !bytes.Equal(accepted.Document, input) {
		t.Fatalf("accepted document differs from the input:\n%s", accepted.Document)
	}
	var got, want any
	if err := json.Unmarshal(accepted.Document, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(input, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("accepted value = %v, want %v", got, want)
	}
}

// TestMomentContentAcceptedDoesNotAliasInput keeps a caller's later write to
// its buffer from changing what was accepted.
func TestMomentContentAcceptedDoesNotAliasInput(t *testing.T) {
	input := []byte(richDocument)
	accepted, errs := ValidateMomentContent(input)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	input[0] = 'X'
	if len(accepted.Document) == 0 || accepted.Document[0] != '{' {
		t.Fatal("accepted document shares memory with the input")
	}
}
