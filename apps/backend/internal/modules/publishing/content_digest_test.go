package publishing

import (
	"crypto/sha256"
	"testing"
)

func digestOf(t *testing.T, document string) [sha256.Size]byte {
	t.Helper()
	accepted, errs := ValidateMomentContent([]byte(document))
	if len(errs) != 0 {
		t.Fatalf("errors = %+v for %s", errs, document)
	}
	return accepted.Digest
}

// TestMomentContentDigestIsCanonical covers FEAT-012-T01.2-AC-04.
func TestMomentContentDigestIsCanonical(t *testing.T) {
	const compact = `{"content":[{"content":[{"text":"a","type":"text"}],"type":"paragraph"}],"type":"doc"}`

	t.Run("it is the SHA-256 of the key-sorted compact form", func(t *testing.T) {
		got := digestOf(t, `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a"}]}]}`)
		if want := sha256.Sum256([]byte(compact)); got != want {
			t.Fatalf("digest = %x, want %x", got, want)
		}
	})

	same := digestOf(t, `{"type":"doc","content":[{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Phở","marks":[{"type":"bold"}]}]}]}`)
	for name, document := range map[string]string{
		"key order": `{"content":[{"content":[{"marks":[{"type":"bold"}],"text":"Phở","type":"text"}],"attrs":{"level":2},"type":"heading"}],"type":"doc"}`,
		"whitespace": `
			{ "type" : "doc" ,
			  "content" : [ { "type" : "heading", "attrs" : { "level" : 2 },
			    "content" : [ { "type" : "text", "text" : "Phở", "marks" : [ { "type" : "bold" } ] } ] } ] }
		`,
		"escaped characters": `{"type":"doc","content":[{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Phở","marks":[{"type":"bold"}]}]}]}`,
	} {
		t.Run("same digest for different "+name, func(t *testing.T) {
			if got := digestOf(t, document); got != same {
				t.Fatalf("digest = %x, want %x", got, same)
			}
		})
	}

	base := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a","marks":[{"type":"bold"}]}]}]}`
	baseDigest := digestOf(t, base)
	for name, document := range map[string]string{
		"text":               `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"b","marks":[{"type":"bold"}]}]}]}`,
		"text case":          `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"A","marks":[{"type":"bold"}]}]}]}`,
		"mark":               `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a","marks":[{"type":"italic"}]}]}]}`,
		"an added mark":      `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a","marks":[{"type":"bold"},{"type":"italic"}]}]}]}`,
		"node":               `{"type":"doc","content":[{"type":"blockquote","content":[{"type":"paragraph","content":[{"type":"text","text":"a","marks":[{"type":"bold"}]}]}]}]}`,
		"an added node":      `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a","marks":[{"type":"bold"}]}]},{"type":"paragraph"}]}`,
		"a hard break":       `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a","marks":[{"type":"bold"}]},{"type":"hardBreak"}]}]}`,
		"the order of nodes": `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"b"},{"type":"text","text":"a","marks":[{"type":"bold"}]}]}]}`,
	} {
		t.Run("different digest for a different "+name, func(t *testing.T) {
			if got := digestOf(t, document); got == baseDigest {
				t.Fatalf("digest of %s equals the base digest", document)
			}
		})
	}

	linkWith := func(attrs string) string {
		return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a","marks":[{"type":"link","attrs":` + attrs + `}]}]}]}`
	}
	linkBase := digestOf(t, linkWith(`{"href":"https://example.com/food"}`))
	for name, attrs := range map[string]string{
		"the href":   `{"href":"https://example.com/drink"}`,
		"the target": `{"href":"https://example.com/food","target":"_blank"}`,
		"the rel":    `{"href":"https://example.com/food","rel":"nofollow"}`,
	} {
		t.Run("different digest for a different link attribute: "+name, func(t *testing.T) {
			if got := digestOf(t, linkWith(attrs)); got == linkBase {
				t.Fatalf("digest of %s equals the base link digest", attrs)
			}
		})
	}

	levels := func(level string) string {
		return `{"type":"doc","content":[{"type":"heading","attrs":{"level":` + level + `},"content":[{"type":"text","text":"a"}]}]}`
	}
	t.Run("different digest for a different heading level", func(t *testing.T) {
		if digestOf(t, levels("2")) == digestOf(t, levels("3")) {
			t.Fatal("heading levels 2 and 3 share a digest")
		}
	})
}
