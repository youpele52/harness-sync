package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func offlineView(t *testing.T, code int, source, target, root string, flags ...string) preview {
	t.Helper()
	var out, stderr bytes.Buffer
	args := append([]string{"--source", source, "--inspect-target", target, "--target-root", root, "--report"}, flags...)
	var result preview
	if got := Run(args, &out, &stderr); got != code || json.Unmarshal(out.Bytes(), &result) != nil || result.TargetInspection == nil {
		t.Fatalf("exit %d: %s %s", got, &out, &stderr)
	}
	return result
}

func checkProtectedAlias(t *testing.T, source, target, root, path string) {
	t.Helper()
	view := offlineView(t, 3, source, target, root, "--dry-run").TargetInspection.Intents
	if !view.Blocked || len(view.Conflicts) != 1 || view.Conflicts[0].Destination != path || len(view.Operations) != 0 {
		t.Fatalf("inspection proposed replacing a withheld alias: %+v", view)
	}
}

func TestOfflineWithheldAgentAlias(t *testing.T) {
	for _, c := range []struct{ source, target, original, alias string }{
		{"kiro", "muse", "review-1", "review-one"},
		{"claude-code", "droid", "worker", "worker-custom"},
	} {
		t.Run(c.target, func(t *testing.T) {
			base := syntheticHome(t)
			root := filepath.Join(base, "target")
			agentDir, destDir := ".kiro/agents", "agents"
			if c.source == "claude-code" {
				agentDir, destDir = ".claude/agents", "droids"
			}
			write := func(name, fields string) {
				writeFile(t, filepath.Join(base, agentDir, name+".md"), "---\nname: "+name+"\ndescription: Check\n"+fields+"---\nPrompt for "+name+"\n")
			}
			write(c.original, "")
			args := []string{"--source", c.source, "--target-root-for", c.target + "=" + root}
			runSync(t, 0, args...)
			path := filepath.Join(root, destDir, c.alias+".md")
			before := readFile(t, path)
			write(c.original, "tools: []\n")
			write(c.alias, "")
			checkProtectedAlias(t, c.source, c.target, root, path)
			r := runSync(t, 3, args...)
			if len(r.Conflicts) != 1 || r.Conflicts[0].Destination != path || readFile(t, path) != before {
				t.Fatal(r)
			}
		})
	}
}

func TestOfflineDroidSkillReverseImport(t *testing.T) {
	base := syntheticHome(t)
	if err := os.MkdirAll(filepath.Join(base, ".claude/skills"), 0700); err != nil {
		t.Fatal(err)
	}
	setSource(t, "claude-code")
	path := filepath.Join(base, ".factory/skills/verify/SKILL.md")
	const body = "---\nname: verify\ndescription: Example\n---\nBody\n"
	writeFile(t, path, body)
	runSync(t, 0, "--import-from", "droid")
	readFile(t, filepath.Join(base, ".claude/skills/verify-custom/SKILL.md"))
	r := runSync(t, 0, "--target", "droid", "--dry-run")
	if len(r.Operations) != 0 || !mentions(r.Warnings, "preserved original", "verify-custom") || mentions(r.Warnings, "verify-custom", "withheld") || readFile(t, path) != body {
		t.Fatal(r)
	}
	runSync(t, 3, "--target-root-for", "droid="+filepath.Join(base, "other"), "--dry-run")
}
