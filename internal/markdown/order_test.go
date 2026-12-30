package markdown

import (
	"slices"
	"testing"
)

func TestKeyOrder(t *testing.T) {
	for data, want := range map[string][]string{
		"permission:\n  bash: allow\n  '*': deny\n":                     {"bash", "*"},
		"{\"permission\": {\n\t\"*\": \"deny\",\n\t\"b/\": \"x\"\n}}\n": {"*", "b/"},
		"permission: deny\n":              nil,
		"other: {a: 1}\n":                 nil,
		"permission: {a: 1\n":             nil,
		"base: &b {a: 1}\npermission: *b": nil,
	} {
		if got := KeyOrder([]byte(data), "permission"); !slices.Equal(got, want) {
			t.Errorf("%q: %v", data, got)
		}
	}
}
