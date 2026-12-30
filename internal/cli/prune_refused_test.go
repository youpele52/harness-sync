package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Advice to clean up must lead somewhere: hs refuses --prune in these cases,
// so it has to name what comes first instead.
func TestSyncPruneRetiredAdviceWhenRefused(t *testing.T) {
	write := func(t *testing.T, path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for name, test := range map[string]struct {
		prepare     func(t *testing.T, base string)
		fix         func(t *testing.T, base string)
		args        []string
		code        int
		first, says string
	}{
		"skipped file": {
			prepare: func(t *testing.T, base string) { write(t, filepath.Join(base, ".claude/agents/bad.md"), "bad") },
			fix: func(t *testing.T, base string) {
				if err := os.Remove(filepath.Join(base, ".claude/agents/bad.md")); err != nil {
					t.Fatal(err)
				}
			},
			first: "Fix the skipped source files first", says: "cannot prune with skipped source definitions",
		},
		"Pi agents": {
			prepare: func(t *testing.T, base string) {
				write(t, filepath.Join(base, ".pi/agent/agents/gamma.md"), "---\nname: gamma\ndescription: d\n---\nText\n")
				setSource(t, "pi")
			},
			fix: func(t *testing.T, base string) {
				write(t, filepath.Join(base, ".pi/agent/settings.json"), `{"packages":["npm:pi-subagents"]}`)
			},
			args:  []string{"--switch-source"},
			first: "Add pi-subagents to Pi's settings, or choose another source, first", says: "cannot prune while Pi source agents are unverified",
		},
		"conflict": {
			prepare: func(t *testing.T, base string) {
				claudeAgent(t, base, "gamma", "Text")
				write(t, filepath.Join(base, ".codex/agents/gamma.toml"), "mine")
			},
			fix: func(t *testing.T, base string) {
				if err := os.Remove(filepath.Join(base, ".codex/agents/gamma.toml")); err != nil {
					t.Fatal(err)
				}
			},
			code: 3, first: "Resolve the conflicts first",
		},
		"source switch preview": {
			prepare: func(t *testing.T, base string) { setSource(t, "opencode") },
			fix:     func(t *testing.T, base string) { runSync(t, 0, "--switch-source") },
			args:    []string{"--switch-source", "--dry-run"},
			first:   "Sync from the new source first", says: "source changed; inspect first",
		},
	} {
		t.Run(name, func(t *testing.T) {
			base, cursor := oldCursor(t)
			test.prepare(t, base)
			got := runSync(t, test.code, test.args...)
			if !mentions(got.Warnings, "hs still owns 2 items in "+filepath.Join(cursor, "agents"), "hs cannot clean up yet. "+test.first) || mentions(got.Warnings, "hs --prune") {
				t.Fatalf("%+v", got)
			}
			refused := runSync(t, 3, "--prune")
			if test.says != "" && !mentions(refused.Errors, test.says) || len(cursorFiles(t, cursor)) != 4 {
				t.Fatalf("%+v", refused)
			}
			test.fix(t, base)
			if got := runSync(t, 0); !mentions(got.Warnings, "hs still owns", "hs --prune") {
				t.Fatalf("%+v", got)
			}
			runSync(t, 0, "--prune")
			if left := cursorFiles(t, cursor); len(left) != 0 {
				t.Fatal(left)
			}
		})
	}
}

// An import never cleans up and takes no --prune, so it gives no such advice.
func TestSyncPruneRetiredAdviceDuringImport(t *testing.T) {
	_, cursor := oldCursor(t)
	for _, args := range [][]string{{"--dry-run"}, {}} {
		if got := runSync(t, 0, with(args, "--import-from", "opencode")...); mentions(got.Warnings, "--prune") || mentions(got.Warnings, "still owns") {
			t.Fatalf("%+v", got)
		}
	}
	if got := runSync(t, 3, "--import-from", "opencode", "--prune"); !mentions(got.Errors, "no sync, prune or switch options") || len(cursorFiles(t, cursor)) != 4 {
		t.Fatalf("%+v", got)
	}
}
