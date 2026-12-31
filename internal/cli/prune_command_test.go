package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/inspection"
	"harness-sync/internal/syncer"
)

func TestSyncShellQuoteWindowsAdvice(t *testing.T) {
	for path, safe := range map[string]bool{
		`\\server\Team State\`: false,
		`C:\Team “State”`:      false,
		`C:\Team State`:        true,
		`C:\`:                  true,
	} {
		if printableCommand(shellQuote(path, "windows"), "windows") != safe {
			t.Errorf("unexpected command advice for %q", path)
		}
	}
}

func TestSyncShellQuote(t *testing.T) {
	for _, test := range []struct{ goos, arg, want string }{
		{"darwin", "antigravity=/Users/a/.gemini/config", "antigravity=/Users/a/.gemini/config"},
		{"linux", "grok=/home/a b/it's", `'grok=/home/a b/it'\''s'`},
		{"linux", "grok=/home/$(x)`y`;é", "'grok=/home/$(x)`y`;é'"},
		{"linux", `grok=/a\b`, `'grok=/a\b'`},
		{"linux", "", "''"},
		{"windows", `grok=C:\Users\a\.grok`, `grok=C:\Users\a\.grok`},
		{"windows", `grok=C:\Users\A B\.grok`, `"grok=C:\Users\A B\.grok"`},
		{"windows", `grok=C:\Users\$a 'b`, `'grok=C:\Users\$a ''b'`},
	} {
		if got := shellQuote(test.arg, test.goos); got != test.want {
			t.Errorf("%s %q: %s", test.goos, test.arg, got)
		}
	}
}

// suggested runs the command that a warning ends with, and returns it.
func suggested(t *testing.T, warnings []string, about string) (string, []string) {
	t.Helper()
	for _, text := range warnings {
		if head, command, ok := strings.Cut(text, syncer.CleanUp); ok && strings.Contains(head, about) {
			var args []string
			args = shellWords(command)
			if len(args) < 2 || args[0] != "hs" {
				t.Fatal(command)
			}
			return command, args[1:]
		}
	}
	t.Fatalf("no command about %q in %q", about, warnings)
	return "", nil
}

func shellWords(command string) (words []string) {
	quote, word := rune(0), ""
	for _, r := range command + " " {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote == 0 && (r == '\'' || r == '"'):
			quote = r
		case quote == 0 && r == ' ':
			words, word = append(words, word), ""
		default:
			word += string(r)
		}
	}
	return words
}

// Someone who only uses the desktop app has no launcher, so nothing is ever
// selected automatically. Every message has to lead to a command that works.
func TestSyncPruneRetiredWithoutALauncher(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		for _, target := range []string{"antigravity", "grok"} {
			for _, dir := range []string{"", "my folder"} {
				base, root := oldFiles(t, old)
				if err := os.Remove(filepath.Join(base, "bin", launcherFile("codex"))); err != nil {
					t.Fatal(err)
				}
				config := filepath.Join(base, map[string]string{"antigravity": ".gemini/config", "grok": ".grok"}[target])
				args := []string{"--target", target}
				if dir != "" {
					config = filepath.Join(base, dir)
					args = append(args, "--target-root", config)
				}
				first := runSync(t, 0, args...)
				command, run := suggested(t, first.Warnings, "hs still owns 2 items in "+filepath.Join(root, "agents"))
				if !slices.Equal(run, []string{"--prune", "--target-root-for", target + "=" + config}) {
					t.Fatal(command)
				}
				// The advice stays complete when the user prunes only that harness.
				if got := runSync(t, 0, with([]string{"--prune"}, args...)...); len(cursorFiles(t, root)) != 4 {
					t.Fatalf("%+v", got)
				} else if again, _ := suggested(t, got.Warnings, "hs still owns"); again != command {
					t.Fatal(again)
				}
				got := runSync(t, 0, "--prune")
				if got.Status != "no_targets" || !mentions(got.Warnings, "nothing was cleaned") || mentions(got.Warnings, "use --target to opt in") {
					t.Fatalf("%+v", got)
				}
				if dir == "" {
					if again, _ := suggested(t, got.Warnings, "nothing was cleaned"); !strings.Contains(again, target+"=") {
						t.Fatal(again)
					}
				}
				t.Setenv("COLUMNS", "60")
				if text := plainText(t, args...); !strings.Contains(text, command) {
					t.Fatal("the command is not on one line", text)
				}
				if got := runSync(t, 0, run...); got.Status != "synced" || len(cursorFiles(t, root)) != 0 {
					t.Fatalf("%+v", got)
				}
			}
		}
	})
}

func launcherFile(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func TestSyncPruneCommandKeepsTheScope(t *testing.T) {
	base, root := oldFiles(t, retiredCase{name: "gemini", dir: ".gemini"})
	mockLauncher(t, base, "agy")
	// A harness is selected by itself, so the short command is enough.
	if got := runSync(t, 0, "--target", "antigravity"); !mentions(got.Warnings, "Run hs --prune to clean up.") || mentions(got.Warnings, "--target-root-for") {
		t.Fatal(got.Warnings)
	}
	t.Setenv("PATH", filepath.Join(base, "empty"))
	state := filepath.Dir(syncStatePath(t))
	got := runSync(t, 0, "--target", "antigravity", "--source", "claude-code", "--source-root", filepath.Join(base, ".claude"), "--state-dir", state)
	_, run := suggested(t, got.Warnings, filepath.Join(root, "agents"))
	want := []string{"--prune", "--source", "claude-code", "--source-root", filepath.Join(base, ".claude"), "--state-dir", state, "--target-root-for", "antigravity=" + filepath.Join(base, ".gemini", "config")}
	if !slices.Equal(run, want) {
		t.Fatal(run)
	}
	if got := runSync(t, 0, run...); len(got.Completed) != 4 {
		t.Fatalf("%+v", got)
	}
}

func TestSyncPruneWithoutTargetsOrFiles(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "lead", "Text")
	setSource(t, "claude-code")
	if got := runSync(t, 0, "--prune"); got.Status != "no_targets" || !mentions(got.Warnings, "nothing was cleaned. Name each harness", "--target-root-for HARNESS=ABSOLUTE_DIR") {
		t.Fatalf("%+v", got)
	}
	if got := runSync(t, 0); mentions(got.Warnings, "cleaned") || !mentions(got.Warnings, "Use --target HARNESS to select explicitly.") {
		t.Fatalf("%+v", got)
	}
}

// A plain hs --prune would use the saved source, and refuse a different one.
func TestSyncPruneCommandNamesAnotherSource(t *testing.T) {
	_, root := oldFiles(t, retiredCase{name: "gemini", dir: ".gemini"})
	got := runSync(t, 0, "--source", "opencode", "--switch-source")
	_, run := suggested(t, got.Warnings, filepath.Join(root, "agents"))
	if !slices.Equal(run, []string{"--prune", "--source", "opencode"}) {
		t.Fatal(run)
	}
	if got := runSync(t, 3, "--prune"); !mentions(got.Errors, "source changed") {
		t.Fatalf("%+v", got)
	}
	if got := runSync(t, 0, run...); len(cursorFiles(t, root)) != 0 {
		t.Fatalf("%+v", got)
	}
	base, root := oldFiles(t, retiredCase{name: "gemini", dir: ".gemini"})
	copied := filepath.Join(base, "copied")
	if err := os.CopyFS(copied, os.DirFS(filepath.Join(base, ".claude"))); err != nil {
		t.Fatal(err)
	}
	got = runSync(t, 0, "--source-root", copied, "--switch-source")
	if _, run = suggested(t, got.Warnings, filepath.Join(root, "agents")); !slices.Equal(run, []string{"--prune", "--source-root", copied}) {
		t.Fatal(run)
	}
	if got := runSync(t, 0, run...); len(cursorFiles(t, root)) != 0 {
		t.Fatalf("%+v", got)
	}
}

// Without a launcher, hs --prune itself has to say what comes first.
func TestSyncPruneWithoutTargetsWhenRefused(t *testing.T) {
	for name, test := range map[string]struct {
		block, fix func(t *testing.T, base string)
		first      string
	}{
		"skipped file": {
			func(t *testing.T, base string) {
				if err := os.WriteFile(filepath.Join(base, ".claude/agents/bad.md"), []byte("bad"), 0600); err != nil {
					t.Fatal(err)
				}
			},
			func(t *testing.T, base string) {
				if err := os.Remove(filepath.Join(base, ".claude/agents/bad.md")); err != nil {
					t.Fatal(err)
				}
			},
			"Fix the skipped source files first",
		},
		"changed source": {
			func(t *testing.T, base string) { setSource(t, "opencode") },
			func(t *testing.T, base string) { runSync(t, 0, "--target", "antigravity", "--switch-source") },
			"Sync from the new source first",
		},
		"interrupted run": {
			func(t *testing.T, base string) {
				if err := os.WriteFile(filepath.Join(filepath.Dir(syncStatePath(t)), "sync-pending.json"), []byte("{}"), 0600); err != nil {
					t.Fatal(err)
				}
			},
			func(t *testing.T, base string) {
				if err := os.Remove(filepath.Join(filepath.Dir(syncStatePath(t)), "sync-pending.json")); err != nil {
					t.Fatal(err)
				}
			},
			"interrupted",
		},
	} {
		t.Run(name, func(t *testing.T) {
			base, root := oldFiles(t, retiredCase{name: "gemini", dir: ".gemini"})
			if err := os.Remove(filepath.Join(base, "bin", launcherFile("codex"))); err != nil {
				t.Fatal(err)
			}
			runSync(t, 0, "--target", "antigravity")
			test.block(t, base)
			got := runSync(t, 0, "--prune")
			if got.Status != "no_targets" || !mentions(got.Warnings, "nothing was cleaned. hs cannot clean up yet. ", test.first) || mentions(got.Warnings, "hs --prune") {
				t.Fatalf("%+v", got)
			}
			if name == "skipped file" && !mentions(got.Warnings, "agents/bad.md: ") {
				t.Fatal(got.Warnings)
			}
			test.fix(t, base)
			_, run := suggested(t, runSync(t, 0, "--prune").Warnings, "nothing was cleaned")
			if got := runSync(t, 0, run...); len(cursorFiles(t, root)) != 0 {
				t.Fatalf("%+v", got)
			}
		})
	}
}

// The printed command has to cover a custom folder or a harness that is not
// selected automatically, even when another one is.
func TestSyncPruneCommandCoversTheFolder(t *testing.T) {
	for _, custom := range []bool{false, true} {
		base := syntheticHome(t)
		mockLauncher(t, base, "codex")
		setSource(t, "claude-code")
		claudeAgent(t, base, "writer", "Text")
		skill := claudeSkill(t, base, "code-review", "Text")
		root, args := filepath.Join(base, ".grok"), []string{"--target", "grok"}
		if custom {
			root = filepath.Join(base, "my folder")
			args = append(args, "--target-root", root)
		}
		runSync(t, 0, args...)
		if err := os.RemoveAll(skill); err != nil {
			t.Fatal(err)
		}
		got := runSync(t, 0, args...)
		_, run := suggested(t, got.Warnings, "grok still loads code-review-custom until you clean up.")
		if !slices.Equal(run, []string{"--prune", "--target-root-for", "grok=" + root}) {
			t.Fatal(run)
		}
		copied := filepath.Join(root, "skills", "code-review-custom")
		runSync(t, 0, "--prune")
		if _, err := os.Lstat(copied); err != nil {
			t.Fatal("the short command does cover it", err)
		}
		runSync(t, 0, run...)
		if _, err := os.Lstat(copied); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestSyncPruneCommandNeverPrintsControlCharacters(t *testing.T) {
	base := syntheticHome(t)
	for _, bad := range []string{"\n", "\x1b", "\u0085"} {
		target := inspection.Target{Name: "grok", Root: filepath.Join(base, "a"+bad+"b")}
		if command := (syncFlags{}).pruneTargets("claude-code", false, []inspection.Target{target}); command != "" {
			t.Fatalf("%q", command)
		}
		f := syncFlags{named: rootOverrides{"grok": target.Root}}
		retired, own := f.pruneCommand("claude-code", "claude-code", false, []inspection.Target{target})
		for _, command := range []string{retired, own} {
			if strings.Contains(command, bad) || !strings.Contains(command, "with the same options as this run") {
				t.Fatalf("%q", command)
			}
		}
	}
}
