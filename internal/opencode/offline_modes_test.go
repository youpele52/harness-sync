package opencode

import (
	"slices"
	"testing"
)

func TestOfflineTargetsWithholdOpenCodeOverridesAndPrimaryAgents(t *testing.T) {
	for _, tc := range []struct {
		name, config string
	}{
		{"v2", `{"agents":{
			"plan":{"description":"Plan","system":"Review."},
			"general":{"description":"General","mode":"all","system":"Research."},
			"lead":{"description":"Lead","mode":"primary","system":"Lead."},
			"implicit":{"description":"Implicit","system":"Lead."},
			"helper":{"description":"Helper","mode":"subagent","system":"Help."}
		}}`},
		{"v1", `{"agent":{
			"plan":{"description":"Plan","mode":"subagent","prompt":"Review."},
			"general":{"description":"General","mode":"all","prompt":"Research."},
			"implicit":{"description":"Implicit","prompt":"Lead."},
			"helper":{"description":"Helper","mode":"all","prompt":"Help."}
		},"mode":{"lead":{"description":"Lead","prompt":"Lead."}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, map[string]string{
				"opencode.json":      tc.config,
				"agents/explore.md":  "---\ndescription: Explore\nmode: subagent\n---\nExplore.\n",
				"agents/title.md":    "---\ndescription: Hidden\nmode: all\n---\nTitle.\n",
				"agents/main.md":     "---\ndescription: Main\nmode: primary\n---\nLead.\n",
				"agents/ordinary.md": "---\ndescription: Ordinary\n---\nLead.\n",
			})
			_, _, results, err := InspectRenderedMany(root, func(string) bool { return false }, []string{"claude", "droid", "kiro"})
			if err != nil || len(results) != 3 {
				t.Fatalf("%+v: %v", results, err)
			}
			for _, result := range results {
				if result.Target == "claude" {
					if len(result.Skipped) != 0 || len(result.Agents) != 9 {
						t.Fatalf("offline policy leaked into Claude: %+v", result)
					}
					continue
				}
				want := []string{"explore", "general", "implicit", "lead", "main", "ordinary", "plan", "title"}
				if !slices.Equal(result.Skipped, want) || len(result.Agents) != 1 || result.Agents[0].Name != "helper" {
					t.Fatalf("unexpected invocation or built-in policy: %+v", result)
				}
			}
		})
	}
}
