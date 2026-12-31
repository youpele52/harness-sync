package opencode

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/agentname"
	"harness-sync/internal/mdsource"
)

func TestDeniedListingRemovesGlobOnlyInGrok(t *testing.T) {
	grok, omp := mdsource.PolicyTargetFor("grok"), mdsource.PolicyTargetFor("omp")
	for _, text := range []string{
		`{"permission":{"list":"deny"}}`,
		`{"permission":{"list":"ask"}}`,
		`{"permission":{"list":{"src/*":"allow"}}}`,
		`{"permission":{"li*":"deny"}}`,
		`{"permissions":[{"action":"list","resource":"*","effect":"deny"}]}`,
		`{"tools":{"list":false}}`,
		`{"permission":{"*":"deny","read":"allow","glob":"allow"}}`,
	} {
		for _, level := range []string{"agent", "config"} {
			own, base := jsonLayer(t, text), jsonLayer(t, "{}")
			if level == "config" {
				own, base = base, own
			}
			if p := agentPolicy(grok, base, own, nil); slices.Contains(p.Tools, "glob") || !slices.Contains(p.Tools, "read") || !strings.Contains(strings.Join(p.Warnings, "\n"), "listing folders") {
				t.Errorf("%s %s: %+v", level, text, p)
			}
			if p := agentPolicy(omp, base, own, nil); !slices.Contains(p.Tools, "glob") || strings.Contains(strings.Join(p.Warnings, "\n"), "listing folders") {
				t.Errorf("omp %s %s: %+v", level, text, p)
			}
		}
	}
	if p := agentPolicy(grok, jsonLayer(t, `{"permission":{"list":"deny"}}`), jsonLayer(t, `{"permission":{"list":"allow"}}`), nil); !slices.Contains(p.Tools, "glob") {
		t.Errorf("the agent's own value should win: %+v", p)
	}
}

func TestGrokDelegationNamesOnlySyncedAgents(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "agents"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "opencode.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"lead": "Ask @agent::explore, @agent::helper and @agent::unsynced.", "explore": "Alone", "helper": "Alone", "unsynced": "Alone"} {
		if err := os.WriteFile(filepath.Join(root, "agents", name+".md"), []byte("---\ndescription: "+name+"\nmode: subagent\n---\n"+body+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	hints := map[string]agentname.Hints{"grok": {Skipped: []string{"unsynced"}}}
	_, _, rendered, err := InspectFiltered(root, func(string) bool { return false }, []string{"grok"}, nil, hints)
	if err != nil || len(rendered) != 1 || !slices.Equal(rendered[0].Skipped, []string{"unsynced"}) || len(rendered[0].Agents) != 3 {
		t.Fatalf("%+v %v", rendered, err)
	}
	for _, agent := range rendered[0].Agents {
		if agent.Name != "lead" {
			continue
		}
		if !strings.Contains(agent.Content, `"Agent(explore-custom, helper)"`) || !strings.Contains(agent.Content, "Use the `Agent` tool to delegate to these agents: `explore-custom`, `helper`.") || !strings.Contains(agent.Content, "Ask the `explore-custom` agent, the `helper` agent") {
			t.Fatal(agent.Content)
		}
		if !strings.Contains(strings.Join(agent.Warnings, "\n"), mdsource.GrokLimitWarning) {
			t.Fatal(agent.Warnings)
		}
		return
	}
	t.Fatal("no lead agent")
}

func TestGrokSkipsMCPRestrictedHelpersBeforeDelegation(t *testing.T) {
	root := fixture(t, map[string]string{
		"opencode.json":    `{"permission":{"server_*":"deny"}}`,
		"agents/lead.md":   "---\ndescription: Lead\npermission: allow\n---\nAsk @agent::review and @agent::safe.\n",
		"agents/review.md": "---\ndescription: Review\n---\nReview.\n",
		"agents/safe.md":   "---\ndescription: Safe\npermission: allow\n---\nHelp.\n",
	})
	_, _, rendered, err := InspectRenderedMany(root, func(string) bool { return false }, []string{"grok", "omp"})
	if err != nil || len(rendered) != 2 || !slices.Equal(rendered[0].Skipped, []string{"review"}) || len(rendered[0].Agents) != 2 || len(rendered[1].Agents) != 3 {
		t.Fatalf("%+v %v", rendered, err)
	}
	if lead := rendered[0].Agents[0].Content; !strings.Contains(lead, `"Agent(safe)"`) {
		t.Fatal(lead)
	}
}

func TestGrokOnlyDelegateSkipped(t *testing.T) {
	root := fixture(t, map[string]string{
		"opencode.json":    `{}`,
		"agents/lead.md":   "---\ndescription: Lead\ndelegates: [review]\npermission: {task: allow}\n---\nLead.\n",
		"agents/review.md": "---\ndescription: Review\npermission: {server_read: deny}\n---\nReview.\n",
	})
	_, _, agents, err := InspectRendered(root, func(string) bool { return false }, "grok")
	if err != nil || len(agents) != 1 || agents[0].Name != "lead" {
		t.Fatalf("%+v %v", agents, err)
	}
	lead := agents[0]
	warnings := strings.Join(lead.Warnings, "\n")
	if !strings.Contains(lead.Content, "Agent, task, spawn_subagent") || !strings.Contains(warnings, "no synced delegation targets") || strings.Contains(warnings, "source names no agents") {
		t.Fatal(lead)
	}
}

func TestListedToDoAndQuestionTools(t *testing.T) {
	const lacks = "cannot match `todowrite`, `todoread`, `question`, so they were left out"
	for _, text := range []string{
		`{"permission":{"question":"allow","todowrite":"allow","todoread":"allow"}}`, `{"tools":{"question":true,"todowrite":true,"todoread":true}}`,
		`{"permissions":[{"action":"question","resource":"*","effect":"allow"},{"action":"todowrite","resource":"*","effect":"allow"},{"action":"todoread","resource":"*","effect":"allow"}]}`,
	} {
		for _, level := range []string{"agent", "config"} {
			own, base := jsonLayer(t, text), jsonLayer(t, "{}")
			if level == "config" {
				own, base = base, own
			}
			check := func(target string, todo bool, want string) {
				p := agentPolicy(mdsource.PolicyTargetFor(target), base, own, nil)
				all := strings.Join(p.Warnings, "\n")
				if slices.Contains(p.Tools, "ask") || slices.Contains(p.Tools, "todo") != todo || want == "" && strings.Contains(all, "question") || !strings.Contains(all, want) {
					t.Errorf("%s %s %s: %+v", target, level, text, p)
				}
			}
			check("antigravity", false, "Antigravity "+lacks)
			check("grok", true, "Grok Build cannot match `question`, so they were left out")
			check("omp", false, "")
		}
	}
	// A denial, a question or a global grant is not a request for the tool.
	for _, text := range []string{`{}`, `{"permission":"allow"}`, `{"permission":{"question":"deny","todowrite":"deny"}}`} {
		if p := agentPolicy(mdsource.PolicyTargetFor("antigravity"), jsonLayer(t, "{}"), jsonLayer(t, text), nil); strings.Contains(strings.Join(p.Warnings, "\n"), "cannot match") {
			t.Errorf("%s: %q", text, p.Warnings)
		}
	}
}
