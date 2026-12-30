package syncer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
	"harness-sync/internal/model"
)

// Both warnings about old files name what works, for the same reasons.
func TestAdviceForOldFilesInActiveHarnesses(t *testing.T) {
	const stays = "; an older copy stays at "
	for name, test := range map[string]struct {
		change func(t *testing.T, o *Options)
		code   int
		end    string
		noLoad bool // hs cannot tell that the skill is stale
	}{
		"plain":   {end: " until you run hs --prune"},
		"command": {change: func(_ *testing.T, o *Options) { o.TargetCommand = "hs --prune --target-root-for x=/y" }, end: " until you clean up. To clean up, run: hs --prune --target-root-for x=/y"},
		"conflict": {change: func(t *testing.T, o *Options) {
			path := filepath.Join(o.Input.Targets[0].Root, "agents", "lead.md")
			if err := os.WriteFile(path, []byte("mine"), 0600); err != nil {
				t.Fatal(err)
			}
			o.Input.Agents = []string{"review", "lead"}
			o.Input.Rendered[0].Agents = []model.RenderedAgent{{Name: "lead", Content: "x"}}
		}, code: 3, end: ". hs cannot clean up yet. Resolve the conflicts first."},
		"agents not synced": {change: func(_ *testing.T, o *Options) {
			o.Input.Unsynced = []model.Issue{{Path: "agents/a.md", Reason: "Not yet.", Names: []string{"a"}}}
		}, end: ". hs cannot clean up yet. Muse Code agents are not synced yet, so choose a source that has your agents first."},
		"skipped file": {change: func(_ *testing.T, o *Options) {
			o.Input.Issues = []model.Issue{{Path: "agents/bad.md", Reason: "bad"}}
		}, end: ". hs cannot clean up yet. Fix the skipped source files first; the warnings name them.", noLoad: true},
		"managed source": {change: func(_ *testing.T, o *Options) {
			o.Input.Managed = []string{filepath.Join(o.Input.Roots[0], "agents", "old.md")}
		}, end: ". hs --prune does not cover it, because the source also holds copies that hs wrote earlier.", noLoad: true},
	} {
		t.Run(name, func(t *testing.T) {
			o, source, _ := renamedSkill(t)
			o.Input.Names = agentname.Table{"claude": {agentname.Skill: {"plan": agentname.NativeSkill}}}
			if r := Run(o); r.Exit != 0 {
				t.Fatalf("%+v", r)
			}
			if err := os.RemoveAll(source); err != nil {
				t.Fatal(err)
			}
			o.Input.Portability.Shared, o.Input.SkillNames = nil, nil
			o.Input.Rendered[0].Agents, o.Input.Rendered[0].Skipped = nil, []string{"review"}
			if test.change != nil {
				test.change(t, &o)
			}
			r := Run(o)
			copied := "claude-code: agent `review` is not synced there" + stays + filepath.Join(o.Input.Targets[0].Root, "agents", "review.md") + test.end
			loads := "claude-code still loads plan-custom" + test.end
			if name == "plain" {
				loads += "."
			}
			text := strings.Join(r.Warnings, "\n") + "\n"
			if r.Exit != test.code || !strings.Contains(text, copied+"\n") || strings.Contains(text, "still loads") == test.noLoad || !test.noLoad && !strings.Contains(text, loads+"\n") {
				t.Fatalf("%+v", r)
			}
		})
	}
}

// A file with its own warning is not reported twice, and only folders that
// come first for the target can replace what hs writes.
func TestSharedFoldersThatReplaceFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, dir := range []string{".gemini", ".agents"} {
		if err := os.MkdirAll(filepath.Join(home, dir, "skills", "notes"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	first := filepath.Join(home, ".gemini", "skills", "notes")
	b := &batch{report: &Report{}, leftovers: map[string]bool{}}
	b.Input = inspection.Request{Targets: []inspection.Target{{Name: "antigravity", Root: filepath.Join(home, ".gemini", "config")}}}
	b.Input.Portability.Shared = []string{"notes"}
	if err := b.warnShared(); err != nil || len(b.report.Warnings) != 1 || !strings.Contains(b.report.Warnings[0], "can use "+first+" instead") {
		t.Fatal(err, b.report.Warnings)
	}
	b.report.Warnings, b.leftovers[key(first)] = nil, true
	if err := b.warnShared(); err != nil || len(b.report.Warnings) != 0 {
		t.Fatal(err, b.report.Warnings)
	}
}

func TestLinkedSourceFilesAreNamed(t *testing.T) {
	q := inspection.Request{Source: "claude-code", Managed: []string{"/m"}, Linked: []string{"/a", "/b", "/c", "/d"}}
	if reason, first := sourceRefusal(q); reason == "" || !strings.HasSuffix(first, ": /a, /b, /c and 1 more.") {
		t.Fatal(reason, first)
	}
	q.Linked = nil
	if reason, first := sourceRefusal(q); reason+first != "" {
		t.Fatal(reason, first)
	}
}
