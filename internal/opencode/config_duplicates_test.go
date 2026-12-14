package opencode

import (
	"strings"
	"testing"
)

func TestRejectAmbiguousConfigAgentDefinitions(t *testing.T) {
	cases := []string{
		`{"agent":{"hidden":{"description":"Hidden"}},"agent":{}}`,
		`{"agents":{"hidden":{"description":"Hidden"},"hidden":{}}}`,
		`{"unrelated":{"key":1,"key":2}}`,
	}
	for _, config := range cases {
		root := fixture(t, map[string]string{"opencode.json": config})
		if _, _, err := Inspect(root, func(string) bool { return false }); err == nil || !strings.Contains(err.Error(), "duplicate") {
			t.Fatalf("config %s: %v", config, err)
		}
	}
}
