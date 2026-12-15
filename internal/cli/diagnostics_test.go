package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func readDiagnostic(t *testing.T, code int, args ...string) diagnostic {
	t.Helper()
	var out, stderr bytes.Buffer
	var result diagnostic
	got := Main(append(args, "--json"), &out, &stderr)
	if got != code || json.Unmarshal(out.Bytes(), &result) != nil || result.Exit != code || result.Command != args[0] {
		t.Fatalf("%v: got %d: %s %s", args, got, &out, &stderr)
	}
	return result
}

func TestSyncDiagnosticsReadOnly(t *testing.T) {
	home := syntheticHome(t)
	before := snapshot(t, home)
	d := readDiagnostic(t, 3, "doctor")
	if len(d.Harnesses) != 8 || len(d.Issues) == 0 {
		t.Fatal(d)
	}
	d = readDiagnostic(t, 0, "validate", "--source", "opencode")
	if d.Skills != 1 || d.Agents != 1 {
		t.Fatal(d)
	}
	readDiagnostic(t, 3, "validate", "--source", "opencode", "--target", "codex", "--strict")
	d = readDiagnostic(t, 3, "doctor", "--deep", "--source", "opencode", "--target", "claude-code")
	if d.Status != "planned" || len(d.Operations) != 2 {
		t.Fatal(d)
	}
	d = readDiagnostic(t, 0, "diff", "--source", "opencode", "--target", "codex", "--agent", "review", "--full")
	if len(d.Operations) != 1 || len(d.Details) != 1 || !strings.Contains(d.Details[0].Text, "developer_instructions") {
		t.Fatal(d)
	}
	d = readDiagnostic(t, 3, "diff", "--source", "opencode", "--target", "cursor", "--copy-skills", "--skill", "example", "--exit-code", "--full")
	if len(d.Details) != 1 || !strings.Contains(d.Details[0].Text, "assets/readme") {
		t.Fatal(d)
	}
	if !reflect.DeepEqual(before, snapshot(t, home)) {
		t.Fatal("read-only diagnostics wrote files")
	}
}

func TestSyncDiffParity(t *testing.T) {
	home := syntheticHome(t)
	args := []string{"--source", "opencode", "--target", "claude-code"}
	r := runSync(t, 0, append(args, "--dry-run")...)
	d := readDiagnostic(t, 0, append([]string{"diff"}, args...)...)
	if !reflect.DeepEqual(r.Operations, d.Operations) || len(d.Details) != 0 {
		t.Fatal(d)
	}
	runSync(t, 0, args...)
	d = readDiagnostic(t, 0, append([]string{"diff", "--exit-code"}, args...)...)
	if len(d.Unchanged) != 2 {
		t.Fatal(d)
	}
	readDiagnostic(t, 0, append([]string{"doctor"}, args...)...)
	if err := os.WriteFile(filepath.Join(home, ".config/opencode/agents/review.md"), []byte("---\ndescription: Review\nmode: subagent\n---\nNew text\n"), 0600); err != nil {
		t.Fatal(err)
	}
	d = readDiagnostic(t, 0, append([]string{"diff", "--full"}, args...)...)
	if len(d.Details) != 1 || !strings.Contains(d.Details[0].Text, "-Prompt") || !strings.Contains(d.Details[0].Text, "+New text") {
		t.Fatal(d)
	}
}

func TestSyncResolveKeepsLocal(t *testing.T) {
	home := syntheticHome(t)
	dir := filepath.Join(home, ".claude/agents")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "review.md")
	if err := os.WriteFile(path, []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"sync", "--resolve", "--source", "opencode", "--target", "claude-code"}
	a := answers{t: t, keys: []string{"cancel"}}
	a.run(130, args...)
	a.keys = []string{"Inspect", "Keep local"}
	a.yes = true
	out := a.run(3, args...)
	if !strings.Contains(out, "Local conflicts skipped") {
		t.Fatal(out)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "local" {
		t.Fatal(err, string(data))
	}
	if _, err := os.Stat(filepath.Join(home, ".claude/skills/example/SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func TestSyncDoctorNativeListing(t *testing.T) {
	names := listedAgents("User agents (/test)\n  test-one · default\n  test-two · inherited\nBuilt-in agents\n  ignored · default\n")
	if !reflect.DeepEqual(names, []string{"test-one", "test-two"}) {
		t.Fatal(names)
	}
	home := syntheticHome(t)
	bin := filepath.Join(home, "bin", "claude")
	if err := os.WriteFile(bin, []byte("not trusted"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := probeClaude(home, strings.Repeat("0", 64)); err == nil {
		t.Fatal("unchecked launcher")
	}
}

func TestSyncReadOnlyFlagsCannotApply(t *testing.T) {
	home := syntheticHome(t)
	before := snapshot(t, home)
	for _, args := range [][]string{{"diff", "--dry-run=false"}, {"doctor", "--bootstrap"}, {"validate", "--prune"}, {"diff", "--skill", "a", "--agent", "b"}, {"watch", "--status", "--source", "opencode"}, {"sync", "--resolve", "--json"}} {
		var out, stderr bytes.Buffer
		if code := Main(args, &out, &stderr); code != 2 {
			t.Fatal(args, code, out.String(), stderr.String())
		}
	}
	if !reflect.DeepEqual(before, snapshot(t, home)) {
		t.Fatal("invalid commands changed home")
	}
}

func TestSyncValidateMissingLocalReference(t *testing.T) {
	home := syntheticHome(t)
	path := filepath.Join(home, ".config/opencode/skills/example/SKILL.md")
	if err := os.WriteFile(path, []byte("---\nname: example\ndescription: Example\n---\n[Guide](references/missing.md)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	d := readDiagnostic(t, 3, "validate", "--source", "opencode")
	if len(d.Issues) == 0 || d.Issues[0].Code != "asset_reference" {
		t.Fatal(d)
	}
}
