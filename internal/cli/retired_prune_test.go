package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/state"
)

// oldFiles leaves what an earlier version would have written to old: two
// skills and two agents, from Claude Code. The run also writes to Codex.
func oldFiles(t *testing.T, old retiredCase, args ...string) (base, root string) {
	t.Helper()
	base = syntheticHome(t)
	root = filepath.Join(base, old.dir)
	for _, name := range []string{"alpha", "beta"} {
		claudeSkill(t, base, name, "Text")
		claudeAgent(t, base, name, "Text")
	}
	setSource(t, "claude-code")
	runSync(t, 0, with(args, "--target-root-for", "grok="+root)...)
	markOwner(t, root, "grok", old.name)
	mockLauncher(t, base, "codex")
	runSync(t, 0)
	return base, root
}

func oldCursor(t *testing.T, args ...string) (base, cursor string) {
	return oldFiles(t, retiredCursor, args...)
}

// markOwner simulates the original writer in agent markers and, for copies
// with no embedded marker, in the original run's two operation records.
func markOwner(t *testing.T, root, from, to string) {
	t.Helper()
	path := syncStatePath(t)
	m, err := state.ParseManifest([]byte(readFile(t, path)))
	if err != nil {
		t.Fatal(err)
	}
	if state.Retired(to) && slices.ContainsFunc(m.Entries, func(e state.OwnedEntry) bool {
		return e.Kind == "copy" && filepath.Dir(e.Destination) == filepath.Join(root, "skills")
	}) {
		for _, file := range []string{"receipt.json", "changes.json"} {
			replaceIn(t, filepath.Join(filepath.Dir(path), "backups", m.Generation, file), `"`+from+`"`, `"`+to+`"`)
		}
	}
	for i, entry := range m.Entries {
		if entry.Kind == "file" && filepath.Dir(entry.Destination) == filepath.Join(root, "agents") {
			replaceIn(t, entry.Destination, "target="+from+" ", "target="+to+" ")
			sum := sha256.Sum256([]byte(readFile(t, entry.Destination)))
			m.Entries[i].ContentSHA256 = hex.EncodeToString(sum[:])
		}
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

// tree records every file and link target without following links or opening
// the skipped folders: Windows refuses to read a lock that hs holds.
func tree(t *testing.T, root string, skip ...string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err == nil && entry.IsDir() && slices.Contains(skip, path) {
			return filepath.SkipDir
		}
		if err != nil || entry.IsDir() {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			files[path], err = os.Readlink(path)
			return err
		}
		files[path] = readFile(t, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func cursorFiles(t *testing.T, cursor string) []string {
	t.Helper()
	files := []string{}
	for _, dir := range []string{"skills", "agents"} {
		entries, err := os.ReadDir(filepath.Join(cursor, dir))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		for _, entry := range entries {
			files = append(files, dir+"/"+entry.Name())
		}
	}
	return files
}

func ownedUnder(t *testing.T, dir string) int {
	t.Helper()
	m, err := state.ParseManifest([]byte(readFile(t, syncStatePath(t))))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, entry := range m.Entries {
		if strings.HasPrefix(entry.Destination, dir+string(filepath.Separator)) {
			n++
		}
	}
	return n
}

func mentions(warnings []string, parts ...string) bool {
	return slices.ContainsFunc(warnings, func(text string) bool {
		return !slices.ContainsFunc(parts, func(part string) bool { return !strings.Contains(text, part) })
	})
}

func TestSyncPruneRetiredFilesAndUndo(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		for _, args := range [][]string{nil, {"--copy-skills"}} {
			base, cursor := oldFiles(t, old, args...)
			mine := filepath.Join(cursor, "agents", "mine.md")
			writeFile(t, mine, "my own")
			writeFile(t, filepath.Join(cursor, "skills", "own", "SKILL.md"), "my own")
			before := tree(t, base)
			all := cursorFiles(t, cursor)

			// Without --prune the files are only reported, and the status is clean.
			for _, mode := range [][]string{{"--status"}, {"--dry-run"}, {}} {
				got := runSync(t, 0, mode...)
				if got.Status != "clean" || len(got.Stale)+len(got.Operations) != 0 || !mentions(got.Warnings, "still owns 2 items in "+filepath.Join(cursor, "skills"), "hs --prune") || !mentions(got.Warnings, "still owns 2 items in "+filepath.Join(cursor, "agents")) {
					t.Fatalf("%v: %+v", mode, got)
				}
			}
			limited := runSync(t, 0, "--target", "codex", "--prune")
			if limited.Status != "clean" || !mentions(limited.Warnings, "hs --prune without --target") {
				t.Fatalf("%+v", limited)
			}
			preview := runSync(t, 0, "--prune", "--dry-run")
			if len(preview.Operations) != 4 || preview.Operations[0].Target != old.name || preview.Operations[0].Action != "remove" || !slices.Equal(preview.Targets, []string{"codex"}) {
				t.Fatalf("%+v", preview)
			}
			if text := strings.Join(strings.Fields(runText(t, 0, "--prune", "--dry-run")), " "); !strings.Contains(text, old.display+" 4 remove") || !strings.Contains(text, "Codex No changes") {
				t.Fatal(text)
			}
			if d := readDiagnostic(t, 0, "diff", "--prune", "--full"); len(d.Operations) != 4 || len(d.Details) != 4 {
				t.Fatalf("%+v", d)
			}
			if !reflect.DeepEqual(before, tree(t, base)) || !slices.Equal(all, cursorFiles(t, cursor)) {
				t.Fatal("a preview or a limited run changed files")
			}

			if got := runSync(t, 0, "--prune"); got.Status != "synced" || len(got.Completed) != 4 || got.Backup == "" {
				t.Fatalf("%+v", got)
			}
			if left := cursorFiles(t, cursor); !slices.Equal(left, []string{"skills/own", "agents/mine.md"}) || readFile(t, mine) != "my own" || ownedUnder(t, cursor) != 0 {
				t.Fatal(left)
			}
			if got := runSync(t, 0, "--prune"); got.Status != "clean" || mentions(got.Warnings, old.display) {
				t.Fatalf("%+v", got)
			}

			note := "This restores 4 files for " + old.display + ", which hs no longer supports."
			for _, undo := range [][]string{{"rollback", "--dry-run"}, {"rollback", "--yes"}} {
				if text := strings.Join(strings.Fields(runText(t, 0, undo...)), " "); !strings.Contains(text, note) {
					t.Fatal(text)
				}
			}
			if !slices.Equal(all, cursorFiles(t, cursor)) || ownedUnder(t, cursor) != 4 {
				t.Fatal(cursorFiles(t, cursor))
			}
			runSync(t, 0, "--prune")
			if ownedUnder(t, cursor) != 0 {
				t.Fatal("restored files cannot be pruned again")
			}
		}
	})
}

func TestSyncPruneRetiredKeepsChangedFiles(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		base, cursor := oldFiles(t, old, "--copy-skills")
		agent, skill := filepath.Join(cursor, "agents", "alpha.md"), filepath.Join(cursor, "skills", "alpha")
		writeFile(t, agent, "edited")
		writeFile(t, filepath.Join(skill, "notes.md"), "added")
		if err := os.Remove(filepath.Join(cursor, "agents", "beta.md")); err != nil {
			t.Fatal(err)
		}
		claudeAgent(t, base, "gamma", "New")
		got := runSync(t, 0, "--prune")
		if got.Status != "synced" || len(got.Conflicts) != 0 || !mentions(got.Warnings, agent, "changed") || !mentions(got.Warnings, skill, "changed") {
			t.Fatalf("%+v", got)
		}
		// The other harness still got its new agent, and only hs's own copy went.
		readFile(t, filepath.Join(base, ".codex", "agents", "gamma.toml"))
		if left := cursorFiles(t, cursor); !slices.Equal(left, []string{"skills/alpha", "agents/alpha.md"}) || ownedUnder(t, cursor) != 2 || readFile(t, agent) != "edited" {
			t.Fatal(left)
		}
		if got := runSync(t, 0, "--prune"); got.Status != "clean" {
			t.Fatalf("%+v", got)
		}
		// Pruning cannot help any more, so the plain run does not suggest it.
		if got := runSync(t, 0); got.Status != "clean" || !mentions(got.Warnings, "keeps its changed files (1 item in "+filepath.Join(cursor, "agents")) || mentions(got.Warnings, "Run hs --prune") {
			t.Fatalf("%+v", got)
		}
	})
}

func TestSyncPruneRetiredForgetsMissingFiles(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		_, cursor := oldFiles(t, old)
		if err := os.RemoveAll(cursor); err != nil {
			t.Fatal(err)
		}
		if got := runSync(t, 0); got.Status != "clean" || mentions(got.Warnings, old.display) || ownedUnder(t, cursor) != 4 {
			t.Fatalf("%+v", got)
		}
		if got := runSync(t, 0, "--prune"); len(got.Operations) != 0 || got.Status != "synced" || ownedUnder(t, cursor) != 0 {
			t.Fatalf("%+v", got)
		}
	})
}

func TestSyncPruneRetiredSkipsAFolderInUse(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		type use struct {
			name string
			args func(base, cursor string) []string
		}
		grokAt := func(path string) []string { return []string{"--target-root-for", "grok=" + path} }
		for _, test := range []use{
			{"the folder above", func(_, cursor string) []string { return grokAt(cursor) }},
			{"a folder inside", func(_, cursor string) []string { return grokAt(filepath.Join(cursor, "skills", "nested")) }},
			{"the same folder", func(_, cursor string) []string {
				t.Setenv("CODEX_HOME", filepath.Join(cursor, "skills"))
				return nil
			}},
			{"a link", func(base, cursor string) []string {
				// The target is a real folder; the old location is a link to it.
				moved := filepath.Join(base, "moved")
				if err := os.Rename(cursor, moved); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(moved, cursor); err != nil {
					t.Skip(err)
				}
				return grokAt(moved)
			}},
		} {
			t.Run(test.name, func(t *testing.T) {
				base, cursor := oldFiles(t, old)
				args := test.args(base, cursor)
				whole := test.name == "the folder above" || test.name == "a link" // both old folders are in use
				var out strings.Builder
				_ = Main(append(args, "--prune", "--dry-run", "--json"), &out, &out)
				var got struct {
					Operations []struct{ Target, Action, Destination string }
					Warnings   []string
				}
				if err := json.Unmarshal([]byte(out.String()), &got); err != nil {
					t.Fatal(err, &out)
				}
				for _, op := range got.Operations {
					if op.Target == old.name && (whole || strings.HasPrefix(op.Destination, filepath.Join(cursor, "skills"))) {
						t.Fatalf("would remove %s", op.Destination)
					}
				}
				if !whole && len(got.Operations) == 0 {
					t.Fatal("the other folder should still be cleaned", &out)
				}
			})
		}
	})
}

func TestSyncPruneRetiredRecognisesAnEarlierCustomRoot(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		_, cursor := oldFiles(t, old)
		markOwner(t, cursor, old.name, "grok")
		all := cursorFiles(t, cursor)
		got := runSync(t, 0, "--prune")
		if got.Status != "clean" || !mentions(got.Warnings, "kept "+filepath.Join(cursor, "skills"), "alpha.md was written for grok") || !mentions(got.Warnings, "kept "+filepath.Join(cursor, "agents")) || !slices.Equal(all, cursorFiles(t, cursor)) {
			t.Fatalf("%+v", got)
		}
		if got := runSync(t, 0); mentions(got.Warnings, "hs --prune") {
			t.Fatalf("suggested a command that would do nothing: %+v", got)
		}
	})
}

func TestSyncPruneRetiredNeverFollowsALinkedFolder(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		base, cursor := oldFiles(t, old)
		moved := filepath.Join(base, "elsewhere")
		if err := os.Rename(filepath.Join(cursor, "agents"), moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(moved, filepath.Join(cursor, "agents")); err != nil {
			t.Skip(err)
		}
		claudeAgent(t, base, "gamma", "New")
		got := runSync(t, 0, "--prune")
		if got.Status != "synced" || !mentions(got.Warnings, "kept old "+old.display+" files in "+filepath.Join(cursor, "agents")) {
			t.Fatalf("%+v", got)
		}
		if entries, err := os.ReadDir(moved); err != nil || len(entries) != 2 || ownedUnder(t, cursor) != 2 {
			t.Fatal(entries, err)
		}
		readFile(t, filepath.Join(base, ".codex", "agents", "gamma.toml"))
	})
}

func TestSyncPruneRetiredWhenTheOldSourceIsGone(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		base, cursor := oldFiles(t, old)
		from, _ := json.Marshal(filepath.Join(base, ".claude"))
		gone, _ := json.Marshal(filepath.Join(base, "gone"))
		replaceIn(t, syncStatePath(t), `"last_applied_source":"claude-code","last_applied_roots":[{"path":`+string(from), `"last_applied_source":"`+old.name+`","last_applied_roots":[{"path":`+string(gone))
		if got := runSync(t, 3, "--prune"); !strings.Contains(got.Errors[0], "--switch-source") || len(cursorFiles(t, cursor)) != 4 {
			t.Fatalf("%+v", got)
		}
		if got := runSync(t, 0, "--prune", "--switch-source"); got.Status != "synced" || len(cursorFiles(t, cursor)) != 0 {
			t.Fatalf("%+v", got)
		}
	})
}

// Every harness names its agent files in its own way.
func TestSyncPruneRetiredRecognisesEveryHarness(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		for _, harness := range []string{"opencode", "claude-code", "codex", "pi", "antigravity", "copilot", "devin-local", "grok", "omp"} {
			for _, args := range [][]string{nil, {"--copy-skills"}} {
				t.Run(harness+strings.Join(args, ""), func(t *testing.T) {
					base := syntheticHome(t)
					cursor := filepath.Join(base, old.dir)
					source, launcher := "claude-code", "grok"
					if harness == "claude-code" {
						source = "copilot"
					} else if harness == "grok" {
						launcher = "codex"
					}
					root := map[string]string{"claude-code": ".claude", "copilot": ".copilot"}[source]
					writeFile(t, filepath.Join(base, root, "skills", "alpha", "SKILL.md"), "---\nname: alpha\ndescription: Alpha\n---\nText\n")
					name := map[string]string{"claude-code": "alpha.md", "copilot": "alpha.agent.md"}[source]
					writeFile(t, filepath.Join(base, root, "agents", name), "---\nname: alpha\ndescription: Alpha\n---\nText\n")
					setSource(t, source)
					earlier := with(args, "--target", harness, "--target-root", cursor)
					if harness == "pi" {
						earlier = append(earlier, "--prepare-pi-agents")
					}
					runSync(t, 0, earlier...)
					if harness == "codex" { // its two folders cannot share a root in one run
						runSync(t, 0, with(args, "--target", harness, "--target-root", filepath.Join(base, "codex"), "--target-skills-root", filepath.Join(cursor, "skills"))...)
					}
					before, all := tree(t, cursor), cursorFiles(t, cursor)
					if len(all) != 2 {
						t.Fatal(all)
					}
					mockLauncher(t, base, launcher)
					for range 2 {
						got := runSync(t, 0, "--prune")
						if !reflect.DeepEqual(before, tree(t, cursor)) || ownedUnder(t, cursor) != 2 || !mentions(got.Warnings, "kept "+filepath.Join(cursor, "skills")) {
							t.Fatalf("%v %+v", cursorFiles(t, cursor), got)
						}
					}
					// The name of the file is proof enough when its content is gone.
					if !strings.HasSuffix(all[1], "alpha.md") {
						writeFile(t, filepath.Join(cursor, all[1]), "edited")
						if runSync(t, 0, "--prune"); !slices.Equal(all, cursorFiles(t, cursor)) {
							t.Fatal(cursorFiles(t, cursor))
						}
					}
				})
			}
		}
	})
}
