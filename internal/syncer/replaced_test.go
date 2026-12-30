package syncer

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
	"harness-sync/internal/model"
	"harness-sync/internal/plan"
)

// upgraded syncs one agent and one skill as an older version did, and returns
// the options of the first run that knows the target's own names.
func upgraded(t *testing.T, copies bool) (Options, string) {
	t.Helper()
	o := optionsFixture(t)
	skill := filepath.Join(o.Input.Skills, "plan")
	if err := os.MkdirAll(skill, 0700); err != nil {
		t.Fatal(err)
	}
	writeSkill(t, skill, "First")
	o.Copy, o.Input.Portability.Shared = copies, []string{"plan"}
	if r := Run(o); r.Exit != 0 || len(r.Completed) != 2 {
		t.Fatalf("%+v", r)
	}
	o.Input.Names = agentname.Table{"claude": {agentname.Agent: {"review": agentname.NativeAgent}, agentname.Skill: {"plan": agentname.ReservedName}}}
	o.Input.Rendered = []model.RenderedTarget{{Target: "claude", Agents: []model.RenderedAgent{{Name: "review-custom", SourceName: "review", Content: "original"}}}}
	o.Input.SkillNames = map[string]inspection.SkillNaming{"claude": {Names: map[string]string{"plan": "plan-custom"}}}
	return o, o.Input.Targets[0].Root
}

func list(t *testing.T, root string) []string {
	t.Helper()
	var names []string
	for _, dir := range []string{"agents", "skills"} {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			names = append(names, dir+"/"+entry.Name())
		}
	}
	return names
}

func actions(r Report) map[string]string {
	result := map[string]string{}
	for _, op := range r.Operations {
		result[filepath.Base(op.Destination)] = op.Action
	}
	return result
}

func TestOldFilesAreReplaced(t *testing.T) {
	before, after := []string{"agents/review.md", "skills/plan"}, []string{"agents/review-custom.md", "skills/plan-custom"}
	want := map[string]string{"review.md": "remove", "review-custom.md": "create", "plan": "remove", "plan-custom": "create"}
	for _, copies := range []bool{false, true} {
		o, root := upgraded(t, copies)
		o.DryRun = true
		if r := Run(o); r.Status != "planned" || len(r.Stale) != 0 || !maps.Equal(actions(r), want) || !slices.Equal(list(t, root), before) {
			t.Fatalf("%+v", r)
		}
		o.DryRun, o.Input.Status = false, true
		if r := Run(o); r.Status != "drift" || r.Exit != 3 || !slices.Equal(list(t, root), before) {
			t.Fatalf("%+v", r)
		}
		o.Input.Status = false
		first := Run(o)
		if first.Exit != 0 || !slices.Equal(list(t, root), after) || strings.Contains(strings.Join(first.Warnings, " "), "still loads") {
			t.Fatalf("%+v", first)
		}
		if r := Run(o); r.Status != "clean" {
			t.Fatalf("%+v", r)
		}
		if err := UndoLatest(o.Input.State, filepath.Base(first.Backup)); err != nil {
			t.Fatal(err)
		}
		if got := list(t, root); !slices.Equal(got, before) {
			t.Fatal("not undone", got)
		}
		if r := Run(o); r.Exit != 0 || !slices.Equal(list(t, root), after) {
			t.Fatalf("after undo: %+v", r)
		}
	}
}

// incompleteSources leave something out, but not the items to replace. A
// prune is then refused, or cleans only folders in an empty home.
var incompleteSources = map[string]func(q *inspection.Request){
	"linked":  func(q *inspection.Request) { q.Linked = []string{filepath.Join(q.Skills, "zed")} },
	"issue":   func(q *inspection.Request) { q.Issues = []model.Issue{{Path: "agents/bad.md", Reason: "bad"}} },
	"managed": func(q *inspection.Request) { q.Managed = []string{filepath.Join(q.Skills, "copy")} },
}

func emptyHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "GEMINI_CLI_HOME"} {
		t.Setenv(name, home)
	}
}

func TestOldFilesAreReplacedFromAnIncompleteSource(t *testing.T) {
	want := map[string]string{"review.md": "remove", "review-custom.md": "create", "plan": "remove", "plan-custom": "create"}
	before := []string{"agents/lead.md", "agents/review.md", "skills/other", "skills/plan"}
	after := []string{"agents/lead.md", "agents/review-custom.md", "skills/other", "skills/plan-custom"}
	for name, leaveOut := range incompleteSources {
		for _, prune := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s prune %v", name, prune), func(t *testing.T) {
				emptyHome(t)
				o, root := upgraded(t, true)
				o.AllTargets = true
				old := o // also has two items that are gone from the source later
				old.Input.Names, old.Input.SkillNames = agentname.Table{}, nil
				old.Input.Agents, old.Input.Portability.Shared = []string{"lead", "review"}, []string{"other", "plan"}
				old.Input.Rendered = []model.RenderedTarget{{Target: "claude", Agents: []model.RenderedAgent{{Name: "lead", Content: "lead"}, {Name: "review", Content: "original"}}}}
				other := filepath.Join(o.Input.Skills, "other")
				if err := os.Mkdir(other, 0700); err != nil {
					t.Fatal(err)
				}
				writeSkill(t, other, "Other")
				if r := Run(old); r.Exit != 0 || !slices.Equal(list(t, root), before) {
					t.Fatalf("%+v", r)
				}
				if err := os.RemoveAll(other); err != nil {
					t.Fatal(err)
				}
				leaveOut(&o.Input)
				o.Input.Prune = prune
				if prune && name != "managed" {
					if r := Run(o); r.Exit != 3 || !strings.Contains(strings.Join(r.Errors, " "), "cannot prune with skipped source definitions") || !slices.Equal(list(t, root), before) {
						t.Fatalf("%+v", r)
					}
					return
				}
				o.DryRun = true
				r := Run(o)
				if r.Status != "planned" || len(r.Stale) != 0 || !maps.Equal(actions(r), want) || !slices.Equal(list(t, root), before) {
					t.Fatalf("%+v", r)
				}
				var kept []string
				if prune {
					kept = []string{filepath.Join(root, "agents", "lead.md"), filepath.Join(root, "skills", "other")}
				}
				if text := strings.Join(r.Warnings, " "); !slices.Equal(r.Kept, kept) || strings.Contains(text, "hs removes nothing else from your other harnesses") != prune {
					t.Fatalf("%+v", r)
				}
				o.DryRun = false
				first := Run(o)
				if first.Exit != 0 || !slices.Equal(list(t, root), after) {
					t.Fatalf("%+v", first)
				}
				if r = Run(o); len(r.Operations) != 0 || strings.Contains(strings.Join(r.Warnings, " "), "nothing else") {
					t.Fatalf("%+v", r)
				}
				if err := UndoLatest(o.Input.State, filepath.Base(first.Backup)); err != nil {
					t.Fatal(err)
				}
				if got := list(t, root); !slices.Equal(got, before) {
					t.Fatal("not undone", got)
				}
			})
		}
	}
}

func TestEditedOldFilesStay(t *testing.T) {
	t.Run("complete", func(t *testing.T) { editedOldFilesStay(t, nil, false, false, true) })
	t.Run("linked", func(t *testing.T) { editedOldFilesStay(t, incompleteSources["linked"], false, false) })
	t.Run("managed", func(t *testing.T) { editedOldFilesStay(t, incompleteSources["managed"], false, false, true) })
}

func editedOldFilesStay(t *testing.T, leaveOut func(*inspection.Request), prunes ...bool) {
	t.Helper()
	emptyHome(t)
	o, root := upgraded(t, true)
	o.AllTargets = true
	if leaveOut != nil {
		leaveOut(&o.Input)
	}
	agent, skill := filepath.Join(root, "agents", "review.md"), filepath.Join(root, "skills", "plan", "SKILL.md")
	for _, path := range []string{agent, skill} {
		if err := os.WriteFile(path, []byte("mine"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, prune := range prunes {
		o.Input.Prune = prune
		r := Run(o)
		if text := strings.Join(r.Warnings, "\n"); r.Exit != 0 || len(r.Conflicts) != 0 || strings.Count(text, "changed since hs wrote it, so hs keeps it") != 2 || !strings.Contains(text, "now review-custom.md") {
			t.Fatalf("%+v", r)
		}
		if got := list(t, root); len(got) != 4 {
			t.Fatal(got)
		}
		for _, path := range []string{agent, skill} {
			if data, err := os.ReadFile(path); err != nil || string(data) != "mine" {
				t.Fatalf("%q %v", data, err)
			}
		}
	}
}

func TestOldFileStaysWhenItsReplacementIsBlocked(t *testing.T) {
	for old, custom := range map[string]string{"agents/review.md": "agents/review-custom.md", "skills/plan": "skills/plan-custom/SKILL.md"} {
		for _, incomplete := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s incomplete %v", old, incomplete), func(t *testing.T) {
				o, root := upgraded(t, false)
				if incomplete {
					incompleteSources["linked"](&o.Input)
				}
				custom := filepath.Join(root, custom)
				if err := os.MkdirAll(filepath.Dir(custom), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(custom, []byte("mine"), 0600); err != nil {
					t.Fatal(err)
				}
				r := Run(o)
				if r.Status != "conflict" || len(r.Conflicts) != 1 || actions(r)[filepath.Base(old)] != "" {
					t.Fatalf("%+v", r)
				}
				// The same plan with the conflict skipped must not lose the item.
				var p Projection
				o.Projection = &p
				Run(o)
				o.Projection, o.Reviewed = nil, &p
				if r = Run(o); r.Exit != 0 || !slices.Contains(list(t, root), old) {
					t.Fatalf("%+v %v", r, list(t, root))
				}
				if data, err := os.ReadFile(custom); err != nil || string(data) != "mine" {
					t.Fatalf("%q %v", data, err)
				}
			})
		}
	}
}

func TestOnlyReplacedNamesAreRemoved(t *testing.T) {
	// Without its source agent, the old file is an ordinary stale one.
	o, root := upgraded(t, false)
	o.Input.Agents, o.Input.Rendered[0].Agents = nil, nil
	if r := Run(o); r.Exit != 0 || !slices.Equal(r.Stale, []string{filepath.Join(root, "agents", "review.md")}) {
		t.Fatalf("%+v", r)
	}
	// A file that is already gone needs nothing.
	o, root = upgraded(t, false)
	if err := os.Remove(filepath.Join(root, "agents", "review.md")); err != nil {
		t.Fatal(err)
	}
	if r := Run(o); r.Exit != 0 || len(r.Stale) != 0 || slices.ContainsFunc(r.Operations, func(op plan.Intent) bool { return strings.HasSuffix(op.Destination, "review.md") }) {
		t.Fatalf("%+v", r)
	}
	if r := Run(o); r.Status != "clean" {
		t.Fatalf("%+v", r)
	}
}

func TestOldSkillStaysWhenItCannotBeCopied(t *testing.T) {
	o, root := upgraded(t, false)
	skill := filepath.Join(o.Input.Skills, "plan")
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: >-\n  plan\ndescription: x\n---\nFirst\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		r := Run(o)
		if r.Exit != 0 || len(r.SkillRenames) != 0 || !strings.Contains(strings.Join(r.Warnings, "\n"), "skill `plan` keeps its name") {
			t.Fatalf("%+v", r)
		}
		if got := list(t, root); !slices.Equal(got, []string{"agents/review-custom.md", "skills/plan"}) {
			t.Fatal(got)
		}
	}
}
