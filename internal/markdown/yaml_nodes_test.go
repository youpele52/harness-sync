package markdown

import (
	"reflect"
	"strings"
	"testing"
)

func TestYAMLFrontmatterSupportsFlowCollectionsAndAliases(t *testing.T) {
	data := "---\ndescription: Review # ignored comment\ntools: &allowed [read, search]\nmore: *allowed\nprofiles:\n  - name: one\n    enabled: true\n---\nBody\n"
	doc, err := Parse([]byte(data))
	if err != nil || doc.Metadata["description"] != "Review" || !reflect.DeepEqual(doc.Metadata["tools"], []any{"read", "search"}) || !reflect.DeepEqual(doc.Metadata["tools"], doc.Metadata["more"]) {
		t.Fatalf("document %+v: %v", doc, err)
	}
	profiles, ok := doc.Metadata["profiles"].([]any)
	if !ok || len(profiles) != 1 {
		t.Fatalf("profiles %+v", doc.Metadata["profiles"])
	}
	profile, ok := profiles[0].(map[string]any)
	if !ok || profile["enabled"] != true {
		t.Fatalf("profile %+v", profiles[0])
	}
}

func TestYAMLAliasExpansionIsBounded(t *testing.T) {
	var front strings.Builder
	front.WriteString("a: &a [x, x, x, x, x, x, x, x, x, x]\n")
	for _, level := range []struct{ name, prior string }{{"b", "a"}, {"c", "b"}, {"d", "c"}, {"e", "d"}, {"f", "e"}} {
		front.WriteString(level.name + ": &" + level.name + " [" + strings.Repeat("*"+level.prior+", ", 9) + "*" + level.prior + "]\n")
	}
	if _, err := Parse([]byte("---\n" + front.String() + "---\n")); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("alias expansion: %v", err)
	}
}

func TestYAMLFrontmatterRejectsDuplicatesCyclesAndUnknownTags(t *testing.T) {
	for _, front := range []string{
		"description: one\ndescription: two\n",
		"description: &loop [*loop]\n",
		"description: !custom value\n",
		"description: 2025-01-01\n",
		"description: on\n",
		"description: \"\\uD800\"\n",
		"description: [one\n",
	} {
		if _, err := Parse([]byte("---\n" + front + "---\nBody\n")); err == nil {
			t.Fatalf("accepted %q", front)
		}
	}
	if _, err := Parse([]byte("---\ndescription: one\ndescription: two\n---\n")); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate error %v", err)
	}
}
