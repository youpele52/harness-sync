package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/prompt"
	"harness-sync/internal/state"
)

type answers struct {
	t         *testing.T
	keys      []string
	yes       bool
	labels    []string
	questions int
}

func (a *answers) Choose(title string, list []prompt.Choice, initial int) (int, error) {
	a.t.Helper()
	if len(a.keys) == 0 {
		a.t.Fatalf("unexpected prompt: %s", title)
	}
	key := a.keys[0]
	a.keys = a.keys[1:]
	idx := -1
	for i, c := range list {
		a.labels = append(a.labels, c.Label)
		if !c.Disabled && strings.HasPrefix(c.Label, key) {
			idx = i
		}
	}
	if key == "cancel" {
		return -1, prompt.ErrCanceled
	}
	if key == "enter" {
		return initial, nil
	}
	if idx < 0 {
		a.t.Fatalf("missing choice %q in %v", key, list)
	}
	return idx, nil
}

func (a *answers) Confirm(q string) (bool, error) { a.questions++; return a.yes, nil }

func (a *answers) run(want int, args ...string) string {
	a.t.Helper()
	var out bytes.Buffer
	code := mainWithUI(args, &out, &out, a)
	if code != want || len(a.keys) > 0 {
		a.t.Fatalf("%v: exit %d (want %d), unused %v: %s", args, code, want, a.keys, &out)
	}
	return out.String()
}

func saved(t *testing.T, want string) {
	t.Helper()
	dir, err := preferenceDir("")
	if err != nil {
		t.Fatal(err)
	}
	pref, err := state.ReadPreference(dir)
	if err != nil || pref.Source != want {
		t.Fatalf("preference=%+v: %v", pref, err)
	}
}

func TestSyncPickerFirstAndRepeat(t *testing.T) {
	base := syntheticHome(t)
	args := []string{"--target", "claude-code"}
	a := answers{t: t, keys: []string{"cancel"}}
	a.run(130, args...)
	saved(t, "")
	a.keys = []string{"enter"}
	a.run(130, args...)
	saved(t, "")
	if _, err := os.Stat(filepath.Join(base, ".claude")); !os.IsNotExist(err) {
		t.Fatal("cancellation wrote target")
	}
	a.keys = []string{"OpenCode"}
	a.run(0, append(args, "--dry-run")...)
	saved(t, "")
	if a.questions != 1 {
		t.Fatal("dry run requested confirmation")
	}
	a.keys = []string{"OpenCode"}
	a.yes = true
	out := a.run(0, args...)
	if !strings.Contains(out, "Claude Code") || a.questions != 2 {
		t.Fatal(out)
	}
	saved(t, "opencode")
	a.keys = []string{"enter"}
	a.run(0, args...)
	if a.questions != 2 {
		t.Fatal("repeated confirmation")
	}
	a.run(0, "source", "reset")
	saved(t, "")
	a.keys = []string{"OpenCode"}
	a.run(0, "source", "set")
	saved(t, "opencode")
	if !strings.Contains(strings.Join(a.labels, " "), "Unavailable: managed or linked") {
		t.Fatal(a.labels)
	}
}

func TestSyncAutomationNeverGuessesOrPrompts(t *testing.T) {
	syntheticHome(t)
	a := answers{t: t}
	for _, flag := range []string{"--json", "--report"} {
		out := a.run(3, flag)
		if !json.Valid([]byte(out)) || !strings.Contains(out, "no default source") {
			t.Fatal(out)
		}
	}
	a.run(3, "source", "set", "--json")
	a.keys = []string{"Exit"}
	a.run(3, "--status")
	a.run(0, "--source", "opencode", "--target", "cursor")
	saved(t, "")
	var out bytes.Buffer
	if code := Main([]string{"--dry-run"}, &out, &out); code != 3 || !strings.Contains(out.String(), "--source") {
		t.Fatal(code, out.String())
	}
	a.run(0, "source", "set", "claude-code")
	a.keys = []string{"Exit"}
	a.run(3, "--status", "--target", "cursor")
	saved(t, "claude-code")
}

func TestSyncPickerOneOff(t *testing.T) {
	base := syntheticHome(t)
	writeAuthored(t, base, "first")
	a := answers{t: t, yes: true}
	a.run(0, "source", "set", "opencode")
	a.keys = []string{"Use another", "Claude Code"}
	a.run(0, "--target", "cursor")
	saved(t, "opencode")
	if _, err := os.Stat(filepath.Join(base, ".cursor/agents/extra.md")); err != nil {
		t.Fatal(err)
	}
	a.keys = []string{"enter"}
	a.run(0, "--target", "cursor")
	saved(t, "opencode")
	a.keys = []string{"Change my", "Claude Code"}
	a.run(0, "--target", "cursor")
	saved(t, "claude-code")
}

func writeAuthored(t *testing.T, base, value string) {
	t.Helper()
	for path, text := range map[string]string{"agents/extra.md": "---\nname: extra\ndescription: Extra\n---\n" + value + "\n", "skills/new/SKILL.md": "---\nname: new\ndescription: New\n---\nBody\n", "skills/new/asset": value} {
		name := filepath.Join(base, ".claude", path)
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSyncPickerImportRoundTrip(t *testing.T) {
	base := syntheticHome(t)
	a := answers{t: t}
	a.run(0, "source", "set", "opencode")
	a.run(0, "--target", "claude-code", "--copy-skills", "--json")
	writeAuthored(t, base, "first")
	target := filepath.Join(base, ".config/opencode")
	agent := filepath.Join(target, "agents/extra.md")
	asset := filepath.Join(target, "skills/new/asset")
	a.keys = []string{"Import", "Claude Code"}
	a.run(130)
	a.run(0, "--import-from", "claude-code", "--dry-run")
	if _, err := os.Lstat(agent); !os.IsNotExist(err) {
		t.Fatal("wrote during preview or cancellation")
	}
	a.keys = []string{"Import", "Claude Code"}
	a.yes = true
	a.run(0)
	saved(t, "opencode")
	for _, path := range []string{agent, asset} {
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(data), "first") || strings.Contains(string(data), "harness-sync:managed") {
			t.Fatal(path, string(data), err)
		}
	}
	if info, err := os.Lstat(filepath.Join(target, "skills/new")); err != nil || !info.IsDir() {
		t.Fatal("import is not an independent copy")
	}
	a.run(0, "--target", "claude-code", "--target", "cursor", "--json")
	writeAuthored(t, base, "updated")
	a.run(0, "--import-from", "claude-code", "--json")
	for _, path := range []string{agent, asset} {
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(data), "updated") {
			t.Fatal(path, string(data), err)
		}
	}
	if err := os.WriteFile(asset, []byte("local edit"), 0600); err != nil {
		t.Fatal(err)
	}
	writeAuthored(t, base, "third")
	a.run(3, "--import-from", "claude-code", "--json")
	data, _ := os.ReadFile(asset)
	if string(data) != "local edit" {
		t.Fatal("lost local changes")
	}
	if body, _ := os.ReadFile(agent); !strings.Contains(string(body), "updated") {
		t.Fatal("partial write on conflict")
	}
}

func TestSyncPickerNoSourceOrEmpty(t *testing.T) {
	base := syntheticHome(t)
	if err := os.Rename(filepath.Join(base, ".config/opencode"), filepath.Join(base, "elsewhere")); err != nil {
		t.Fatal(err)
	}
	a := answers{t: t}
	a.keys = []string{"Exit"}
	if out := a.run(3); !strings.Contains(out, "--source-root") {
		t.Fatal(out)
	}
	if err := os.MkdirAll(filepath.Join(base, ".claude"), 0700); err != nil {
		t.Fatal(err)
	}
	a.keys = []string{"Exit"}
	if out := a.run(3); !strings.Contains(out, "empty or unsupported") {
		t.Fatal(out)
	}
	a.run(0, "--source", "opencode", "--source-root", filepath.Join(base, "elsewhere"), "--target", "cursor", "--dry-run")
	saved(t, "")
}

func TestSyncImportProtectsUnrelatedNames(t *testing.T) {
	base := syntheticHome(t)
	writeAuthored(t, base, "remote")
	a := answers{t: t}
	a.run(0, "source", "set", "opencode")
	agent := filepath.Join(base, ".config/opencode/agents/extra.md")
	if err := os.WriteFile(agent, []byte("---\ndescription: Private\n---\nPrivate\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out := a.run(3, "--import-from", "claude-code", "--json")
	if !strings.Contains(out, "refusing to overwrite") {
		t.Fatal(out)
	}
	if _, err := os.Lstat(filepath.Join(base, ".config/opencode/skills/new")); !os.IsNotExist(err) {
		t.Fatal("partial write")
	}
	a.run(3, "--import-from", "claude-code", "--prune", "--json")
}

func TestSyncPickerMixedSourceDoesNotEchoManagedOutputs(t *testing.T) {
	base := syntheticHome(t)
	a := answers{t: t, yes: true}
	a.run(0, "source", "set", "opencode")
	a.run(0, "--target", "claude-code", "--copy-skills", "--json")
	writeAuthored(t, base, "mixed")
	a.keys = []string{"Use another", "Claude Code"}
	a.run(0, "--target", "cursor")
	saved(t, "opencode")
	if !strings.Contains(strings.Join(a.labels, " "), "2 skipped") {
		t.Fatal(a.labels)
	}
	for _, name := range []string{"agents/extra.md", "skills/new/asset"} {
		if _, err := os.Stat(filepath.Join(base, ".cursor", name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"agents/review.md", "skills/example"} {
		if _, err := os.Lstat(filepath.Join(base, ".cursor", name)); !os.IsNotExist(err) {
			t.Fatal("echoed managed output", name)
		}
	}
	a.run(3, "--source", "claude-code", "--target", "cursor", "--prune", "--json")
}

func TestSyncPickerMixedDefaultCanReceiveNewItems(t *testing.T) {
	base := syntheticHome(t)
	a := answers{t: t, yes: true}
	a.run(0, "--source", "opencode", "--target", "claude-code", "--json")
	writeAuthored(t, base, "mixed")
	a.keys = []string{"Claude Code"}
	a.run(0, "source", "set")
	path := filepath.Join(base, ".cursor/agents/another.md")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("---\nname: another\ndescription: Another\n---\nBody\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.run(0, "--import-from", "cursor", "--json")
	saved(t, "claude-code")
	if _, err := os.Stat(filepath.Join(base, ".claude/agents/another.md")); err != nil {
		t.Fatal(err)
	}
}

func TestSyncPickerSourceLabels(t *testing.T) {
	full := sourceOption{name: "opencode", skills: 25, agents: 18}.choice("", 80)
	mixed := sourceOption{name: "claude-code", skills: 1, skipped: 44}.choice("", 80)
	if strings.Index(full.Label, "18 agents") != strings.Index(mixed.Label, "0 agents") || !strings.Contains(mixed.Label, "44 skipped") || mixed.Disabled {
		t.Fatal(full, mixed)
	}
	blocked := sourceOption{name: "pi", reason: "managed or linked"}.choice("", 46)
	if !blocked.Disabled || blocked.Label != "Pi  Unavailable: managed or linked" {
		t.Fatal(blocked)
	}
}
