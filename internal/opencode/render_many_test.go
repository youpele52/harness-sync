package opencode

import (
	"reflect"
	"testing"
)

func TestInspectRenderedManyIsDeterministic(t *testing.T) {
	root := fixture(t, map[string]string{"opencode.json": `{}`, "agents/review.md": "---\ndescription: Review\n---\nBody\n"})
	_, _, results, err := InspectRenderedMany(root, func(string) bool { return false }, []string{"codex", "claude"})
	if err != nil || len(results) != 2 || results[0].Target != "claude" || results[1].Target != "codex" {
		t.Fatalf("results %+v: %v", results, err)
	}
	for _, result := range results {
		_, _, single, err := InspectRendered(root, func(string) bool { return false }, result.Target)
		if err != nil || !reflect.DeepEqual(result.Agents, single) {
			t.Fatalf("%s differs: %+v %v", result.Target, single, err)
		}
	}
	if _, _, _, err := InspectRenderedMany(root, func(string) bool { return false }, []string{"claude", "claude"}); err == nil {
		t.Fatal("duplicate target accepted")
	}
}
