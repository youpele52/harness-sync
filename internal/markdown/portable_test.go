package markdown

import (
	"strings"
	"testing"
)

func TestPortableParserRejectsAmbiguousNativeYAML(t *testing.T) {
	for _, content := range []string{
		"---\ndescription: hello: world\n---\nBody\n",
		"---\ndescription: yes\n---\nBody\n",
		"---\ndescription: 0x10\n---\nBody\n",
		"---\ndescription: 12:34\n---\nBody\n",
		"---\nbase: &base {read: true}\ntools: {<<: *base}\n---\nBody\n",
	} {
		if _, err := ParsePortable([]byte(content)); err == nil {
			t.Fatalf("accepted ambiguous input %q", content)
		}
	}
}

func TestPortableParserHandlesYAMLCommentsAndBlocks(t *testing.T) {
	doc, err := ParsePortable([]byte("---\nname: example\ndescription: hello # comment\nnotes: >\n  first\n\n  second\nurl: https://example.org/#part\n---\nBody\n"))
	if err != nil || doc.Metadata["description"] != "hello" || doc.Metadata["notes"] != "first\nsecond\n" || !strings.Contains(doc.Body, "Body") {
		t.Fatalf("document %+v: %v", doc, err)
	}
}

func TestPortableParserAcceptsQuotedAmbiguousStrings(t *testing.T) {
	doc, err := ParsePortable([]byte("---\nname: example\ndescription: 'yes'\ntime: '12:34'\nurl: https://example.org/#part\n---\nBody\n"))
	if err != nil || doc.Metadata["description"] != "yes" || !strings.Contains(doc.Body, "Body") {
		t.Fatalf("document %+v: %v", doc, err)
	}
}
