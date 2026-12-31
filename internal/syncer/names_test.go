package syncer

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
	"harness-sync/internal/model"
	"harness-sync/internal/state"
)

func TestRenderedAndSkippedAgentsMustMatchTheSource(t *testing.T) {
	agent := func(name, source string) model.RenderedAgent {
		return model.RenderedAgent{Name: name, SourceName: source, Content: "x"}
	}
	for _, test := range []struct {
		name    string
		agents  []model.RenderedAgent
		skipped []string
		problem string
	}{
		{"all rendered", []model.RenderedAgent{agent("lead", ""), agent("review-custom", "review")}, nil, ""},
		{"one skipped", []model.RenderedAgent{agent("lead", "")}, []string{"review"}, ""},
		{"all skipped", nil, []string{"review", "lead"}, ""},
		{"missing", []model.RenderedAgent{agent("lead", "")}, nil, `"review" is missing`},
		{"missing beside a skip", nil, []string{"review"}, `"lead" is missing`},
		{"rendered and skipped", []model.RenderedAgent{agent("lead", ""), agent("review", "")}, []string{"review"}, `"review" appears twice`},
		{"skipped twice", []model.RenderedAgent{agent("lead", "")}, []string{"review", "review"}, `"review" appears twice`},
		{"rendered twice", []model.RenderedAgent{agent("lead", ""), agent("lead-custom", "lead")}, []string{"review"}, `"lead" appears twice`},
		{"unknown agent", []model.RenderedAgent{agent("lead", ""), agent("review", ""), agent("extra", "")}, nil, `"extra" is not in the source`},
		{"unknown skip", []model.RenderedAgent{agent("lead", ""), agent("review", "")}, []string{"extra"}, `"extra" is not in the source`},
	} {
		t.Run(test.name, func(t *testing.T) {
			o := optionsFixture(t)
			o.DryRun = true
			o.Input.Agents = []string{"lead", "review"}
			o.Input.Rendered[0].Agents, o.Input.Rendered[0].Skipped = test.agents, test.skipped
			r := Run(o)
			if test.problem == "" {
				if r.Exit != 0 || len(r.Operations) != len(test.agents) {
					t.Fatalf("%+v", r)
				}
			} else if r.Exit != 3 || !strings.Contains(strings.Join(r.Errors, ""), test.problem) {
				t.Fatalf("%+v", r)
			}
		})
	}
	o := optionsFixture(t)
	o.Input.Rendered = append(o.Input.Rendered, o.Input.Rendered[0])
	if r := Run(o); r.Exit != 3 || !strings.Contains(strings.Join(r.Errors, ""), "rendered twice") {
		t.Fatalf("%+v", r)
	}
	o.Input.Rendered = nil
	if r := Run(o); r.Exit != 3 || !strings.Contains(strings.Join(r.Errors, ""), "incomplete rendered agents") {
		t.Fatalf("%+v", r)
	}
}

func TestSkippedAgentKeepsItsOlderFileUntilPrune(t *testing.T) {
	for _, file := range []string{"review", "review-custom"} {
		t.Run(file, func(t *testing.T) {
			o := optionsFixture(t)
			o.Input.Names = agentname.Table{"claude": {agentname.Agent: {"review": agentname.NativeAgent}}}
			o.Input.Rendered[0].Agents[0] = model.RenderedAgent{Name: file, SourceName: "review", Content: "original"}
			if r := Run(o); r.Exit != 0 {
				t.Fatal(r)
			}
			o.Input.Rendered[0].Agents, o.Input.Rendered[0].Skipped = nil, []string{"review"}
			path := filepath.Join(o.Input.Targets[0].Root, "agents", file+".md")
			r := Run(o)
			want := "claude-code: agent `review` is not synced there; an older copy stays at " + path + " until you run hs --prune"
			if r.Exit != 0 || !slices.Contains(r.Warnings, want) || strings.Contains(strings.Join(r.Warnings, "\n"), "still loads") {
				t.Fatalf("%+v", r)
			}
			if _, err := os.Lstat(path); err != nil {
				t.Fatal(err)
			}
			o.Input.Prune = true
			if r = Run(o); r.Exit != 0 || !slices.Contains(r.Warnings, "claude-code: agent `review` is not synced there") {
				t.Fatalf("%+v", r)
			}
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatal("not pruned", err)
			}
		})
	}
}

// renamedSkill plans one skill under another name.
func renamedSkill(t *testing.T) (o Options, source, copied string) {
	t.Helper()
	o = optionsFixture(t)
	source = filepath.Join(o.Input.Skills, "plan")
	if err := os.MkdirAll(source, 0700); err != nil {
		t.Fatal(err)
	}
	writeSkill(t, source, "First")
	o.Input.Portability.Shared = []string{"plan"}
	o.Input.SkillNames = map[string]inspection.SkillNaming{"claude": {Names: map[string]string{"plan": "plan-custom"}}}
	return o, source, filepath.Join(o.Input.Targets[0].Root, "skills", "plan-custom", "SKILL.md")
}

func writeSkill(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: plan\ndescription: x\n---\n"+body+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
}

func expectSkill(t *testing.T, path, body string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "---\nname: plan-custom\ndescription: x\n---\n"+body+"\n" {
		t.Fatalf("%q %v", data, err)
	}
}

func TestFailedRunRestoresARenamedSkill(t *testing.T) {
	o, source, copied := renamedSkill(t)
	if r := Run(o); r.Exit != 0 {
		t.Fatal(r)
	}
	expectSkill(t, copied, "First")
	writeSkill(t, source, "Second")
	o.Revalidate = func() error {
		if data, _ := os.ReadFile(copied); strings.Contains(string(data), "Second") {
			return errors.New("changed during sync")
		}
		return nil
	}
	failed := Run(o)
	if failed.Status != "rolled_back" {
		t.Fatalf("%+v", failed)
	}
	expectSkill(t, copied, "First")
	o.Revalidate = nil
	// Retrying must still verify the link back to the original writer.
	parent := filepath.Join(failed.Backup, "manifest.json")
	if err := os.Rename(parent, parent+".saved"); err != nil {
		t.Fatal(err)
	}
	if r := Run(o); r.Status != "conflict" || r.Backup != "" || len(r.Conflicts) != 1 || r.Conflicts[0].Destination != filepath.Dir(copied) {
		t.Fatalf("accepted a broken ownership chain: %+v", r)
	}
	expectSkill(t, copied, "First")
	if err := os.Rename(parent+".saved", parent); err != nil {
		t.Fatal(err)
	}
	if r := Run(o); r.Status != "synced" {
		t.Fatalf("%+v", r)
	}
	expectSkill(t, copied, "Second")
}

func TestInterruptedRunRecoversARenamedSkill(t *testing.T) {
	o, source, copied := renamedSkill(t)
	if r := Run(o); r.Exit != 0 {
		t.Fatal(r)
	}
	writeSkill(t, source, "Second")
	// Stop as a crash would: after publishing, with no cleanup.
	o.Revalidate = func() error {
		if data, _ := os.ReadFile(copied); strings.Contains(string(data), "Second") {
			panic("crash")
		}
		return nil
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("the run was not interrupted")
			}
		}()
		Run(o)
	}()
	o.Revalidate = nil
	if r := Run(o); r.Exit != 3 || !strings.Contains(strings.Join(r.Errors, ""), "interrupted sync") {
		t.Fatalf("%+v", r)
	}
	pending, err := PendingRecovery(o.Input.State)
	if err != nil || pending == nil {
		t.Fatal(pending, err)
	}
	if err = RecoverPending(o.Input.State, *pending); err != nil {
		t.Fatal(pending.Eligibility, err)
	}
	expectSkill(t, copied, "First")
	if r := Run(o); r.Status != "synced" {
		t.Fatalf("%+v", r)
	}
	expectSkill(t, copied, "Second")
}

func TestSkippedAgentFindsTheFileOfItsOriginalName(t *testing.T) {
	o := optionsFixture(t)
	if r := Run(o); r.Exit != 0 {
		t.Fatal(r)
	}
	dir := filepath.Join(o.Input.Targets[0].Root, "agents")
	path := filepath.Join(dir, "review.md")
	record := state.ImportRecord{From: "claude-code", Into: "opencode", Name: "imported", OriginalName: "review", Output: state.OwnedEntry{Kind: "file", Destination: filepath.Join(o.Input.Roots[0], "agents", "imported.md")}}
	for into, want := range map[string]bool{"opencode": true, "codex": false} {
		record.Into = into
		b := &batch{Options: o, report: &Report{}, owned: map[string]state.OwnedEntry{path: {Kind: "file"}}, imports: map[string]state.ImportRecord{"imported": record}}
		old, err := b.warnSkipped(o.Input.Targets[0], dir, ".md", []string{"imported"})
		b.warnLeft()
		if err != nil || old[path] != want || strings.Contains(b.report.Warnings[0], path) != want {
			t.Fatal(into, old, b.report.Warnings, err)
		}
	}
}
