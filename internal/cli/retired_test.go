package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"harness-sync/internal/syncer"
)

type retiredCase struct{ name, dir, display, message string }

var retiredCursor = retiredCase{"cursor", ".cursor", "Cursor", "Cursor is no longer supported. Use grok instead."}

func eachRetired(t *testing.T, run func(t *testing.T, old retiredCase)) {
	for _, old := range []retiredCase{retiredCursor, {"gemini", ".gemini", "Gemini CLI", "Gemini CLI is no longer supported. Use antigravity or muse instead."}} {
		t.Run(old.name, func(t *testing.T) { run(t, old) })
	}
}

func statePath(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join(filepath.Dir(syncStatePath(t)), filepath.FromSlash(name))
}

// replaceIn edits a file in place, so its identity stays the same.
func replaceIn(t *testing.T, path, old, next string) {
	t.Helper()
	text := readFile(t, path)
	if !strings.Contains(text, old) {
		t.Fatalf("no %q in %s: %s", old, path, text)
	}
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(text, old, next)), 0600); err != nil {
		t.Fatal(err)
	}
}

// oldDefault saves a default that an earlier version would have written.
func oldDefault(t *testing.T, old retiredCase) {
	t.Helper()
	setSource(t, "codex")
	replaceIn(t, statePath(t, "preference.json"), "codex", old.name)
}

func TestHarnessRetiredNamesGiveTheReplacement(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		base := syntheticHome(t)
		setSource(t, "opencode")
		root := filepath.Join(base, old.dir)
		before := snapshot(t, base)
		for _, args := range [][]string{
			{"--source", old.name}, {"--source", old.name, "--dry-run"}, {"--target", old.name}, {"--target-root-for", old.name + "=" + root},
			{"--target", old.name, "--target-root", root}, {"--import-from", old.name}, {"--import-from", old.name, "--source-root", root},
			{"source", "set", old.name}, {"harness", "set", old.name}, {"skill", "install", "--target", old.name}, {"skill", "update", "--target", old.name},
			{"assist", "--harness", old.name}, {"detect", "--root", old.name + "=" + root}, {"watch", "--source", old.name}, {"watch", "--target", old.name},
			{"diff", "--source", old.name}, {"diff", "--target", old.name}, {"validate", "--source", old.name}, {"doctor", "--target", old.name},
			{"inventory", "--source", old.name}, {"inventory", "--render-target", old.name}, {"--status", "--inspect-target", old.name, "--target-root", root},
		} {
			var out bytes.Buffer
			if code := Main(args, &out, &out); code == 0 {
				t.Errorf("%v succeeded: %s", args, &out)
			}
			if text := strings.Join(strings.Fields(out.String()), " "); !strings.Contains(text, old.message) {
				t.Errorf("%v: %s", args, text)
			}
		}
		saved(t, "opencode")
		after := snapshot(t, base)
		for path := range after {
			if strings.Contains(path, ".assist") { // reports of the failed runs
				delete(after, path)
			}
		}
		if !reflect.DeepEqual(before, after) {
			t.Fatal("a refused command wrote files")
		}
	})
}

func TestSyncRetiredDefaultStopsAutomationOnly(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		base := syntheticHome(t)
		claudeAgent(t, base, "review", "Text")
		oldDefault(t, old)
		before := snapshot(t, base)
		for _, args := range [][]string{{"--dry-run"}, {"--status"}, {"--dry-run", "--import-from", "claude-code"}} {
			if got := runSync(t, 3, args...); len(got.Errors) != 1 || got.Errors[0] != old.message {
				t.Fatalf("%v: %+v", args, got)
			}
		}
		for _, args := range [][]string{{"doctor"}, {"diff"}, {"validate"}} {
			if d := readDiagnostic(t, 3, args...); !strings.Contains(d.Issues[len(d.Issues)-1].Message, old.message) {
				t.Fatalf("%v: %+v", args, d)
			}
		}
		if text := runText(t, 0, "source", "show"); !strings.Contains(text, "Default source: "+old.display) || !strings.Contains(text, old.message) {
			t.Fatal(text)
		}
		var shown struct{ Source, Note string }
		if err := json.Unmarshal([]byte(runText(t, 0, "source", "show", "--json")), &shown); err != nil || shown.Source != old.name || !strings.Contains(shown.Note, old.message) {
			t.Fatal(shown, err)
		}
		if got := runSync(t, 0, "--dry-run", "--source", "claude-code", "--target", "grok"); got.Status != "planned" {
			t.Fatalf("%+v", got)
		}
		if after := snapshot(t, base); !reflect.DeepEqual(before, after) {
			t.Fatal("a read-only command changed files")
		}
		runSync(t, 0, "--source", "claude-code", "--target", "grok")
		saved(t, old.name)

		// An interactive run asks for a new default instead.
		a := answers{t: t, keys: []string{"Claude Code"}, yes: true}
		if text := a.run(0, "--target", "grok"); !strings.Contains(text, old.message) {
			t.Fatal(text)
		}
		saved(t, "claude-code")

		replaceIn(t, statePath(t, "preference.json"), "claude-code", old.name)
		a = answers{t: t, keys: []string{"Claude Code"}}
		a.run(0, "source", "set")
		saved(t, "claude-code")
		replaceIn(t, statePath(t, "preference.json"), "claude-code", old.name)
		runText(t, 0, "source", "reset")
		saved(t, "")
	})
}

func TestSyncRetiredLastSourceIsAnOrdinaryChange(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		base := syntheticHome(t)
		setSource(t, "claude-code")
		claudeAgent(t, base, "review", "Text")
		writeFile(t, filepath.Join(base, ".grok", "agents", "mine.md"), "---\nname: mine\ndescription: Mine\n---\nHand written\n")
		runSync(t, 0, "--import-from", "grok")
		runSync(t, 0, "--target", "copilot")
		manifest := syncStatePath(t)
		gone, _ := json.Marshal(filepath.Join(base, old.dir))
		from, _ := json.Marshal(filepath.Join(base, ".claude"))
		replaceIn(t, manifest, `"last_applied_source":"claude-code","last_applied_roots":[{"path":`+string(from), `"last_applied_source":"`+old.name+`","last_applied_roots":[{"path":`+string(gone))
		replaceIn(t, manifest, `"from":"grok"`, `"from":"`+old.name+`"`)
		before := readFile(t, manifest)
		if got := runSync(t, 3, "--target", "copilot"); !strings.Contains(got.Errors[0], "--switch-source") {
			t.Fatalf("%+v", got)
		}
		runSync(t, 3, "--target", "copilot", "--status")
		runText(t, 0, "rollback", "--list")
		if readFile(t, manifest) != before {
			t.Fatal("a read-only command rewrote old state")
		}
		if got := runSync(t, 0, "--target", "copilot", "--switch-source", "--prune"); !got.SourceChanged || got.Status != "synced" {
			t.Fatalf("%+v", got)
		}
		if after := readFile(t, manifest); !strings.Contains(after, `"last_applied_source":"claude-code"`) || !strings.Contains(after, `"from":"`+old.name+`"`) {
			t.Fatal(after)
		}
		runSync(t, 0, "--target", "copilot")
	})
}

func TestHarnessRetiredAssistanceFollowsTheDefault(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		base := syntheticHome(t)
		setSource(t, "claude-code")
		runText(t, 0, "harness", "set", "codex")
		assistanceJSON(t, 3, "--source", "opencode", "--target", "claude-code", "--target-skills-root", filepath.Join(base, "x"))
		settings, history := statePath(t, ".assist/settings.json"), statePath(t, ".assist/history.json")
		replaceIn(t, settings, "codex", old.name)
		replaceIn(t, history, `"source":"opencode"`, `"source":"`+old.name+`"`)
		replaceIn(t, history, `"targets":null`, `"targets":["`+old.name+`"]`)
		before := snapshot(t, base)
		var r harnessReport
		if err := json.Unmarshal([]byte(runText(t, 0, "harness", "show", "--json")), &r); err != nil || r.Harness != "claude-code" || !r.Follows || !strings.Contains(r.Note, old.message) || !strings.Contains(r.Note, "Claude Code") {
			t.Fatal(r, err)
		}
		if _, harness, err := assistPreference(filepath.Dir(syncStatePath(t)), ""); err != nil || harness != "claude-code" {
			t.Fatal(harness, err)
		}
		a := answers{t: t, keys: []string{"Exit"}}
		if text := a.run(0, "assist"); !strings.Contains(strings.Join(strings.Fields(text), " "), old.message) || !strings.Contains(text, "Targets: "+old.name) {
			t.Fatal(text)
		}
		if text := runText(t, 0, "assist", "--list", "--json"); !strings.Contains(text, `"targets":["`+old.name+`"]`) {
			t.Fatal(text)
		}
		if !reflect.DeepEqual(before, snapshot(t, base)) {
			t.Fatal("a read-only command changed files")
		}
		if err := syncer.ConfigureAssist(filepath.Dir(syncStatePath(t)), syncer.AssistSettings{Harness: old.name}); err == nil || err.Error() != old.message {
			t.Fatal(err)
		}
		runText(t, 0, "harness", "reset")
		if text := readFile(t, settings); strings.Contains(text, old.name) {
			t.Fatal(text)
		}
	})
}

func TestSkillRetiredCopyCanBeListedAndRemoved(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		base := syntheticHome(t)
		t.Setenv("GROK_HOME", filepath.Join(base, old.dir))
		mockLauncher(t, base, "grok")
		runText(t, 0, "skill", "install", "--target", "grok", "--yes")
		t.Setenv("GROK_HOME", "")
		replaceIn(t, statePath(t, "skill-registrations.json"), `"grok"`, `"`+old.name+`"`)
		copied := filepath.Join(base, old.dir, "skills", "harness-sync")
		for _, args := range [][]string{{"skill", "status"}, {"skill", "status", "--target", old.name}} {
			if text := runText(t, 0, args...); !strings.Contains(text, old.display) || !strings.Contains(text, "current") {
				t.Fatal(text)
			}
		}
		// It is not a leftover of a sync, so --prune leaves it to `skill uninstall`.
		runSync(t, 0, "--source", "opencode", "--target-root-for", "copilot="+filepath.Join(base, ".copilot"), "--prune")
		if _, err := os.Stat(filepath.Join(copied, "SKILL.md")); err != nil {
			t.Fatal(err)
		}
		runText(t, 0, "skill", "uninstall", "--target", old.name, "--yes")
		if _, err := os.Lstat(copied); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	})
}
