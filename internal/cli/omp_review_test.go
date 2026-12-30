package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSyncOmpSkippedAgentKeepsItsDeclaredName(t *testing.T) {
	const good = "---\nname: reviewer\ndescription: Review\n---\nBody\n"
	const undescribed = "---\nname: reviewer-custom\n---\nBody\n"
	for _, tc := range []struct{ name, source, file, content string }{
		{"claude", "claude-code", "agents/other.md", undescribed},
		{"pi", "pi", "agents/other.md", undescribed},
		{"grok", "grok", "agents/other.md", undescribed},
		{"copilot", "copilot", "agents/other.agent.md", undescribed},
		{"antigravity", "antigravity", "agents/other.md", "---\nname: reviewer-custom\ndescription: x\nkind: remote\n---\nBody\n"},
		{"antigravity folder", "antigravity", "agents/other/agent.md", undescribed},
		{"antigravity both", "antigravity", "agents/other/agent.md", undescribed},
		{"devin", "devin-local", "agents/other/AGENT.md", undescribed},
		{"devin ambiguous", "devin-local", "agents/other/AGENT.md", undescribed},
		{"codex incomplete", "codex", "agents/other.toml", "name = 'reviewer-custom'\n"},
		{"codex malformed", "codex", "agents/other.toml", "name = \"reviewer-custom\" # note\ndescription = broken\n"},
		{"codex file name", "codex", "agents/other.toml", "name = 'reviewer-custom'\ndescription = 'x'\ndeveloper_instructions = 'x'\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := syntheticHome(t)
			root := filepath.Join(base, "authored")
			if tc.source == "codex" {
				writeFile(t, filepath.Join(root, "agents/reviewer.toml"), "name = 'reviewer'\ndescription = 'Review'\ndeveloper_instructions = 'Body'\n")
			} else {
				writeFile(t, filepath.Join(root, "agents/reviewer.md"), good)
			}
			if tc.source == "pi" {
				writeFile(t, filepath.Join(root, "settings.json"), `{"packages":["npm:pi-subagents@0.65.0"]}`)
			}
			writeFile(t, filepath.Join(root, tc.file), tc.content)
			if tc.name == "antigravity both" {
				writeFile(t, filepath.Join(root, "agents/other.md"), strings.Replace(good, "reviewer", "another", 1))
			}
			if tc.name == "devin ambiguous" {
				writeFile(t, filepath.Join(root, "agents/other/AGENTS.md"), good)
			}
			text := runText(t, 0, "--source", tc.source, "--source-root", root, "--target", "omp", "--dry-run", "--verbose")
			if !strings.Contains(text, "yours is `reviewer-custom-2` there") {
				t.Fatal(text)
			}
		})
	}
}

func TestSyncOmpSummarySaysAccessWasReduced(t *testing.T) {
	base := syntheticHome(t)
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		writeFile(t, filepath.Join(base, ".claude/agents", name+".md"), "---\nname: "+name+"\ndescription: x\npermissionMode: plan\ntools: Read, Magic, mcp__x\n---\nBody\n")
	}
	for _, name := range []string{"free", "other"} {
		writeFile(t, filepath.Join(base, ".claude/agents", name+".md"), "---\nname: "+name+"\ndescription: x\ndisallowedTools: Skill\n---\nBody\n")
	}
	args := []string{"--source", "claude-code", "--target", "omp", "--dry-run"}
	text := strings.Join(strings.Fields(runText(t, 0, args...)), " ")
	if strings.Count(text, "access reduced") != 1 || !strings.Contains(text, "omp: access reduced for `a`, `b`, `c`, `d` and 2 more agents. See --verbose.") || strings.Contains(text, "`free`") || strings.Count(text, "omp cannot deny `Skill` separately") != 1 {
		t.Fatal(text)
	}
	if text = runText(t, 0, append(args, "--verbose")...); !strings.Contains(text, "agent `f`: access reduced") {
		t.Fatal(text)
	}
}

func TestSyncOmpSharedRootAdviceProtectsPi(t *testing.T) {
	base := syntheticHome(t)
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(base, "shared"))
	mockLauncher(t, base, "pi")
	mockLauncher(t, base, "omp")
	got := runSync(t, 0, "--source", "opencode", "--dry-run")
	if text := strings.Join(got.Warnings, " "); !strings.Contains(text, "Skipped Oh My Pi") || strings.Contains(text, "--target omp") {
		t.Fatal(text)
	}
}

func TestRollbackOmpRenamedAgents(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "reviewer", "First")
	args := []string{"--source", "claude-code", "--target", "omp"}
	custom, second := ompAgentPath(base, "reviewer-custom"), ompAgentPath(base, "reviewer-custom-2")
	a := answers{t: t}
	runSync(t, 0, args...)
	first := readFile(t, custom)
	claudeAgent(t, base, "reviewer", "Second")
	runSync(t, 0, args...)
	a.run(0, "rollback", "--yes")
	if readFile(t, custom) != first {
		t.Fatal("update not restored")
	}

	// The user's own reviewer-custom moves the renamed agent to -custom-2.
	runSync(t, 0, args...)
	before := readFile(t, custom)
	own := claudeAgent(t, base, "reviewer-custom", "Own")
	runSync(t, 0, args...)
	if !strings.Contains(readFile(t, custom), "Own") || !strings.Contains(readFile(t, second), "Second") {
		t.Fatal(ompFiles(t, base))
	}
	a.run(0, "rollback", "--yes")
	if readFile(t, custom) != before || !slices.Equal(ompFiles(t, base), []string{"reviewer-custom"}) {
		t.Fatal(ompFiles(t, base))
	}
	if err := os.Remove(own); err != nil {
		t.Fatal(err)
	}
	if got := runSync(t, 0, append(args, "--status")...); got.Status != "clean" {
		t.Fatalf("%+v", got)
	}
}

func TestSyncOmpListsDepthLimitsAsReduced(t *testing.T) {
	base := syntheticHome(t)
	codex := filepath.Join(base, ".codex/agents")
	for name, limit := range map[string]string{"deep": "max_depth = 0", "threads": "max_threads = 2"} {
		writeFile(t, filepath.Join(codex, name+".toml"), "name = \""+name+"\"\ndescription = \"x\"\ndeveloper_instructions = \"Body\"\n\n[agents]\n"+limit+"\n")
	}
	args := []string{"--source", "codex", "--target", "omp"}
	if text := runText(t, 0, args...); !strings.Contains(text, "access reduced for `deep`. See --verbose.") {
		t.Fatal(text)
	}
	out := filepath.Join(base, ".omp/agent/agents")
	if deep := readFile(t, filepath.Join(out, "deep.md")); !strings.Contains(deep, "bash") || strings.Contains(deep, "task]") {
		t.Fatal(deep)
	}
	if threads := readFile(t, filepath.Join(out, "threads.md")); strings.Contains(threads, "tools:") {
		t.Fatal(threads)
	}
}
