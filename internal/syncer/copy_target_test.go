package syncer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
)

func kiroCopy(t *testing.T) (Options, string, string, string) {
	t.Helper()
	emptyHome(t)
	o := optionsFixture(t)
	q := &o.Input
	q.Source = "claude-code"
	q.Targets[0].Name = "kiro"
	q.Agents = nil
	q.Rendered[0].Target, q.Rendered[0].Agents = "kiro", nil
	q.Portability.Shared = []string{"plan"}
	source := filepath.Join(q.Skills, "plan")
	if err := os.MkdirAll(source, 0700); err != nil {
		t.Fatal(err)
	}
	writeSkill(t, source, "First")
	if err := q.PlanRoutes(); err != nil {
		t.Fatal(err)
	}
	first := mustRun(t, o)
	return o, source, filepath.Join(q.Targets[0].Root, "skills", "plan"), first.Backup
}

func TestReusedRootCannotReplaceOrPruneKiroCopy(t *testing.T) {
	for _, action := range []string{"update", "prune", "rename"} {
		t.Run(action, func(t *testing.T) {
			o, source, dest, _ := kiroCopy(t)
			q := &o.Input
			q.Targets[0].Name, q.Rendered[0].Target, q.Routes = "omp", "omp", nil
			// An intervening generation has the new target but wrote
			// nothing at the original destination.
			root := q.Targets[0].Root
			q.Targets[0].Root = t.TempDir()
			o.Copy = true
			mustRun(t, o)
			q.Targets[0].Root = root
			switch action {
			case "update":
				if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("---\nname: plan\ndescription: x\ndisable-model-invocation: true\n---\nPrivate\n"), 0600); err != nil {
					t.Fatal(err)
				}
			case "prune":
				q.Prune, q.Portability.Shared = true, nil
			case "rename":
				q.Names = agentname.Table{"omp": {agentname.Skill: {"plan": agentname.ReservedName}}}
				q.SkillNames = map[string]inspection.SkillNaming{"omp": {Names: map[string]string{"plan": "plan-custom"}}}
			}
			for _, dry := range []bool{true, false} {
				o.DryRun = dry
				r := Run(o)
				if r.Status != "conflict" || r.Backup != "" || len(r.Conflicts) != 1 || r.Conflicts[0].Destination != dest || !strings.Contains(r.Conflicts[0].Reason, "kiro") {
					t.Fatalf("allowed %s through another harness: %+v", action, r)
				}
			}
			if data, err := os.ReadFile(filepath.Join(dest, "SKILL.md")); err != nil || string(data) != "---\nname: plan\ndescription: x\n---\nFirst\n" {
				t.Fatal("changed Kiro skill", err)
			}
		})
	}
}

func TestCopyTargetRequiresOriginalEvidence(t *testing.T) {
	for _, file := range []string{"receipt.json", "changes.json"} {
		t.Run(file, func(t *testing.T) {
			o, source, dest, backup := kiroCopy(t)
			writeSkill(t, source, "Second")
			if err := o.Input.PlanRoutes(); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(backup, file)
			if err := os.Rename(path, path+".saved"); err != nil {
				t.Fatal(err)
			}
			if r := Run(o); r.Status != "conflict" || r.Backup != "" || len(r.Conflicts) != 1 || r.Conflicts[0].Destination != dest {
				t.Fatal(r)
			}
			if err := os.Rename(path+".saved", path); err != nil {
				t.Fatal(err)
			}
			mustRun(t, o)
			if data, err := os.ReadFile(filepath.Join(dest, "SKILL.md")); err != nil || !strings.Contains(string(data), "Second") {
				t.Fatal("original target could not update skill", err)
			}
		})
	}
}
