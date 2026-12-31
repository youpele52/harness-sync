package opencode

import (
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/markdown"
)

func TestOfflineTargetsFilterBeforeOpenCodeReferences(t *testing.T) {
	root := fixture(t, map[string]string{
		"opencode.json":    `{"agents":{"limited":{"description":"Limited","mode":"subagent","system":"Review.","permissions":[{"action":"shell","effect":"ask"}]}}}`,
		"agents/caller.md": "---\ndescription: Caller\nmode: subagent\nmodel: private-model\n---\nAsk @agent::helper. Do not call @agent::limited.\n",
		"agents/helper.md": "---\ndescription: Helper\nmode: all\n---\nHelp.\n",
		"agents/locked.md": "---\ndescription: Locked\nmode: subagent\ntools:\n  bash: false\n---\nLocked.\n",
		"agents/named.md":  "---\ndescription: Named\nmode: subagent\ndelegates: limited\n---\nNamed.\n",
	})
	_, _, results, err := InspectRenderedMany(root, func(string) bool { return false }, []string{"droid", "kiro"})
	if err != nil || len(results) != 2 {
		t.Fatalf("%+v: %v", results, err)
	}
	for _, result := range results {
		if !slices.Equal(result.Skipped, []string{"limited", "locked", "named"}) || len(result.Agents) != 2 {
			t.Fatalf("%+v", result)
		}
		content := result.Agents[0].Content
		parsed, err := markdown.Parse([]byte(content))
		if err != nil || len(parsed.Metadata) != 2 || parsed.Metadata["name"] != "caller" || parsed.Metadata["description"] != "Caller" || !strings.Contains(parsed.Body, "target="+result.Target) {
			t.Fatalf("%q: %v", content, err)
		}
		if !strings.HasSuffix(content, "Ask the `helper` agent. Do not call @agent::limited.\n") || strings.Contains(content, "private-model") {
			t.Fatalf("guidance or preferences changed: %q", content)
		}
	}
}

func TestOfflineTargetsWithholdOpenCodeInheritedPolicy(t *testing.T) {
	for _, config := range []string{`{"permission":{"bash":"ask"}}`, `{"tools":{"task":false}}`, `{"permissions":[]}`, `{"futureSecurityField":true}`} {
		root := fixture(t, map[string]string{
			"opencode.json":   config,
			"agents/plain.md": "---\ndescription: Plain\nmode: subagent\n---\nPlain.\n",
			"agents/grant.md": "---\ndescription: Grant\nmode: subagent\npermission:\n  bash: allow\n---\nGrant.\n",
		})
		_, _, results, err := InspectRenderedMany(root, func(string) bool { return false }, []string{"droid", "kiro"})
		if err != nil || len(results) != 2 {
			t.Fatalf("%+v: %v", results, err)
		}
		for _, result := range results {
			if len(result.Agents) != 0 || !slices.Equal(result.Skipped, []string{"grant", "plain"}) {
				t.Fatalf("%s: %+v", config, result)
			}
		}
	}
}
