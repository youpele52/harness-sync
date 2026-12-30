package opencode

import (
	"strings"
	"testing"
)

func TestAdditionalAgentRenderCandidatesAreNotVerification(t *testing.T) {
	root := fixture(t, map[string]string{
		"opencode.json":     `{}`,
		"agents/example.md": "---\ndescription: Example\nmodel: custom\n---\nBody\n",
	})
	for _, target := range []string{"grok", "antigravity", "copilot", "devin-local", "omp"} {
		t.Run(target, func(t *testing.T) {
			_, _, rendered, err := InspectRendered(root, func(string) bool { return false }, target)
			if err != nil || len(rendered) != 1 {
				t.Fatalf("result %+v: %v", rendered, err)
			}
			if !strings.Contains(rendered[0].Content, "description: \"Example\"") || !strings.Contains(rendered[0].Content, "target="+target) {
				t.Fatalf("rendered: %s", rendered[0].Content)
			}
			warnings := strings.Join(rendered[0].Warnings, " ")
			if !strings.Contains(warnings, "model") || !strings.Contains(warnings, "not verified") {
				t.Fatalf("warnings: %v", rendered[0].Warnings)
			}
		})
	}
}
