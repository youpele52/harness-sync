package cli

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"harness-sync/internal/inspection"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

var activeFolders = map[string]string{
	"opencode": ".config/opencode", "claude-code": ".claude", "codex": ".codex", "pi": ".pi/agent", "copilot": ".copilot",
	"devin-local": ".config/devin", "omp": ".omp/agent", "grok": ".grok", "antigravity": ".gemini/config", "muse": ".config/muse",
}

// newItem adds a skill of the user's own to a harness.
func newItem(t *testing.T, base, harness string) {
	t.Helper()
	folder := activeFolders[harness]
	if harness == "devin-local" && runtime.GOOS == "windows" {
		folder = "appdata/devin"
	}
	skills, _, _, err := inspection.OutputPaths(inspection.Target{Name: harness, Root: filepath.Join(base, folder)})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(skills, "own", "SKILL.md"), "---\nname: own\ndescription: Mine\n---\nText\n")
}

// upgraded leaves what v0.1.2 did with old as the default source: files in the
// other retired folder and in seven harnesses that hs still supports.
func upgraded(t *testing.T, old retiredCase, args ...string) (base, left, other string) {
	t.Helper()
	base = syntheticHome(t)
	for _, name := range []string{"agents/review.md", "skills/example"} {
		if err := os.RemoveAll(filepath.Join(base, ".config/opencode", name)); err != nil {
			t.Fatal(err)
		}
	}
	other, reader := "gemini", "grok"
	if old.name == "gemini" {
		other, reader = "cursor", "antigravity"
	}
	root := filepath.Join(base, old.dir)
	left = filepath.Join(base, "."+other)
	writeFile(t, filepath.Join(root, "agents", "lead.md"), "---\nname: lead\ndescription: Mine\n---\nText\n")
	writeFile(t, filepath.Join(root, "skills", "notes", "SKILL.md"), "---\nname: notes\ndescription: Mine\n---\nText\n")
	writeFile(t, filepath.Join(base, ".pi/agent/settings.json"), `{"packages":["npm:pi-subagents"]}`)
	from := with(args, "--source", reader, "--source-root", root)
	runSync(t, 0, with(from, "--target-root-for", "omp="+left)...)
	markOwner(t, left, "omp", other)
	for _, name := range []string{"opencode", "claude-code", "codex", "pi", "copilot", "devin-local", "omp"} {
		from = append(from, "--target", name)
	}
	runSync(t, 0, from...)
	path := syncStatePath(t)
	replaceIn(t, path, `"last_applied_source":"`+reader+`"`, `"last_applied_source":"`+old.name+`"`)
	mockLauncher(t, base, "codex")
	mockLauncher(t, base, "copilot")
	return base, left, other
}

// activeFiles is everything except the state and one folder.
func activeFiles(t *testing.T, base, without string) map[string]string {
	t.Helper()
	return tree(t, base, without, filepath.Dir(syncStatePath(t)))
}

const (
	pruneLimited = "hs removes nothing from your other harnesses here, because the source also holds copies that hs wrote earlier. Only the old "
	pruneKept    = "cannot tell whether"
)

// The way that the README describes: choose another default, sync, clean up.
func TestSyncPruneRetiredAfterMovingTheDefault(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		for _, next := range slices.Sorted(maps.Keys(activeFolders)) {
			t.Run(next, func(t *testing.T) {
				base, left, other := upgraded(t, old)
				newItem(t, base, next)
				setSource(t, next)
				moved := runSync(t, 0, "--switch-source")
				if !mentions(moved.Warnings, "hs still owns", left, "Run hs --prune to clean up.") {
					t.Fatalf("%+v", moved)
				}
				managed := !slices.Contains([]string{"grok", "antigravity", "muse"}, next)
				if status := runSync(t, map[bool]int{true: 0, false: 3}[managed], "--status"); len(status.Operations) != 0 || mentions(status.Warnings, pruneKept) != managed {
					t.Fatalf("%+v", status)
				}
				before, all := activeFiles(t, base, left), cursorFiles(t, left)
				if len(all) != 2 {
					t.Fatal(all)
				}
				preview := runSync(t, 0, "--prune", "--dry-run")
				if mentions(preview.Warnings, pruneLimited) != managed || (len(preview.Kept) > 0) != managed {
					t.Fatalf("%+v", preview)
				}
				got := runSync(t, 0, "--prune")
				if got.Status != "synced" || len(cursorFiles(t, left)) != 0 || ownedUnder(t, left) != 0 || !slices.Equal(got.Kept, preview.Kept) {
					t.Fatalf("%+v", got)
				}
				if !managed {
					return // an ordinary prune
				}
				for _, op := range got.Operations {
					if op.Target != other || op.Action != "remove" {
						t.Fatalf("%+v", op)
					}
				}
				for _, path := range got.Kept {
					if _, err := os.Lstat(path); err != nil || strings.HasPrefix(path, left) {
						t.Fatal(path, err)
					}
				}
				if !maps.Equal(before, activeFiles(t, base, left)) {
					t.Fatal("changed an active harness")
				}
				if again := runSync(t, 0, "--prune"); again.Status != "stale" || len(again.Operations) != 0 || !slices.Equal(again.Kept, got.Kept) {
					t.Fatalf("%+v", again)
				}
				if text := plainText(t, "--prune"); !strings.Contains(text, "Stale items retained") || !strings.Contains(text, "Kept") {
					t.Fatal(text)
				}
				runText(t, 0, "rollback", "--yes")
				if !slices.Equal(all, cursorFiles(t, left)) || ownedUnder(t, left) != 2 || !maps.Equal(before, activeFiles(t, base, left)) {
					t.Fatal("rollback did not restore the old folder alone")
				}
			})
		}
	})
}

// Switching to another source and back leaves copies in both of them.
func TestSyncPruneRetiredThereAndBack(t *testing.T) {
	eachRetired(t, func(t *testing.T, old retiredCase) {
		for _, back := range []bool{false, true} {
			base, root := oldFiles(t, old)
			mockLauncher(t, base, "grok")
			mockLauncher(t, base, "claude")
			runSync(t, 0)
			newItem(t, base, "grok")
			setSource(t, "grok")
			runSync(t, 0, "--switch-source")
			if back {
				setSource(t, "claude-code")
				runSync(t, 0, "--switch-source")
			}
			before := activeFiles(t, base, root)
			got := runSync(t, 0, "--prune")
			if got.Status != "synced" || len(got.Completed) != 4 || len(cursorFiles(t, root)) != 0 || !mentions(got.Warnings, pruneLimited) || !maps.Equal(before, activeFiles(t, base, root)) {
				t.Fatalf("%v %+v", back, got)
			}
		}
	})
}

// managedSource is a default that also holds copies hs wrote, and old files.
func managedSource(t *testing.T, args ...string) (base, cursor string) {
	t.Helper()
	base, cursor, _ = upgraded(t, retiredCase{name: "gemini", dir: ".gemini"}, args...)
	newItem(t, base, "claude-code")
	setSource(t, "claude-code")
	runSync(t, 0, "--switch-source")
	return base, cursor
}

func TestSyncPruneManagedSourceStillRefuses(t *testing.T) {
	for name, test := range map[string]struct {
		change       func(t *testing.T, base string)
		args         []string
		says, advice string
	}{
		"broken file": {func(t *testing.T, base string) { writeFile(t, filepath.Join(base, ".claude/agents/bad.md"), "bad") }, nil, "cannot prune with skipped source definitions", "Fix the skipped source files first"},
		"foreign link": {func(t *testing.T, base string) {
			writeFile(t, filepath.Join(base, "elsewhere", "SKILL.md"), "---\nname: linked\ndescription: d\n---\nText\n")
			if err := os.Symlink(filepath.Join(base, "elsewhere"), filepath.Join(base, ".claude/skills/linked")); err != nil {
				t.Skip(err)
			}
		}, nil, "cannot prune with skipped source definitions", "linked"},
		"generated elsewhere": {func(t *testing.T, base string) {
			text := readFile(t, filepath.Join(base, ".claude/agents/lead.md"))
			writeFile(t, filepath.Join(base, ".claude/agents/copied.md"), text)
		}, nil, "cannot prune with skipped source definitions", "copied.md"},
		"one harness": {func(*testing.T, string) {}, []string{"--target", "codex"}, "hs removes nothing from your other harnesses here, because the source also holds copies that hs wrote earlier. hs --prune without --target cleans up the old Cursor folder.", ""},
	} {
		t.Run(name, func(t *testing.T) {
			base, cursor := managedSource(t)
			test.change(t, base)
			if got := runSync(t, 3, with(test.args, "--prune")...); !mentions(got.Errors, test.says) || len(cursorFiles(t, cursor)) != 2 {
				t.Fatalf("%+v", got)
			}
			got := runSync(t, 0, test.args...)
			if refused := mentions(got.Warnings, "hs cannot clean up yet.", test.advice); refused != (test.advice != "") || refused == mentions(got.Warnings, "Run hs --prune to clean up.") {
				t.Fatalf("%+v", got)
			}
		})
	}
}

// Someone who never used Cursor or Gemini CLI hears nothing about them.
func TestSyncPruneManagedSourceWithoutRetiredFiles(t *testing.T) {
	base := syntheticHome(t)
	mockLauncher(t, base, "codex")
	setSource(t, "opencode")
	runSync(t, 0, "--target", "claude-code", "--target", "codex")
	newItem(t, base, "claude-code")
	setSource(t, "claude-code")
	runSync(t, 0, "--switch-source")
	const why = "hs removes nothing from your other harnesses here, because the source also holds copies that hs wrote earlier."
	before := activeFiles(t, base, "none")
	got := runSync(t, 0, "--prune")
	if got.Status != "stale" || len(got.Kept) != 2 || !slices.Contains(got.Warnings, why) || len(got.Operations) != 0 {
		t.Fatalf("%+v", got)
	}
	limited := runSync(t, 3, "--prune", "--target", "codex")
	if !slices.Equal(limited.Errors, []string{why}) || !maps.Equal(before, activeFiles(t, base, "none")) {
		t.Fatalf("%+v", limited)
	}
	for _, text := range append(got.Warnings, limited.Warnings...) {
		if strings.Contains(text, "Cursor") || strings.Contains(text, "Gemini") {
			t.Fatal(text)
		}
	}
}

// The lock is held while the source is read again, so this is seen in time.
func TestSyncPruneManagedSourceBreaksAfterThePreview(t *testing.T) {
	base, cursor := managedSource(t)
	f := syncFlags{prune: true, machine: true, workers: 1}
	f.guard = func(inspection.Request) error {
		writeFile(t, filepath.Join(base, ".claude/agents/bad.md"), "bad")
		return nil
	}
	got, err := f.run()
	if err != nil || !mentions(got.Errors, "source definitions changed") || len(got.Completed) != 0 || len(cursorFiles(t, cursor)) != 2 {
		t.Fatalf("%v %+v", err, got)
	}
}

// A run that fails after the files are gone puts them back.
func TestSyncPruneManagedSourceFailsBeforeTheEnd(t *testing.T) {
	t.Run("default", func(t *testing.T) { checkFailedPrune(t) })
	// Copies are the Windows default. On other systems also exercise the
	// receipt chain needed to prove ownership of a restored copy.
	if runtime.GOOS != "windows" {
		t.Run("copies", func(t *testing.T) { checkFailedPrune(t, "--copy-skills") })
	}
}

func checkFailedPrune(t *testing.T, args ...string) {
	base, cursor := managedSource(t, args...)
	before, all, removed := activeFiles(t, base, cursor), cursorFiles(t, cursor), false
	f := syncFlags{prune: true, machine: true, workers: 1}
	f.guard = func(inspection.Request) error {
		if removed = len(cursorFiles(t, cursor)) == 0; removed {
			return errors.New("stopped")
		}
		return nil
	}
	got, err := f.run()
	if err != nil || !removed || got.Status != "rolled_back" || got.Exit != 3 || !slices.Equal(all, cursorFiles(t, cursor)) || !maps.Equal(before, activeFiles(t, base, cursor)) {
		t.Fatalf("%v %+v", err, got)
	}
	if got := runSync(t, 0, "--prune"); len(got.Completed) != 2 || len(cursorFiles(t, cursor)) != 0 || ownedUnder(t, cursor) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestSyncPruneNeverCleansTheSourceFolder(t *testing.T) {
	base, cursor := oldCursor(t)
	writeFile(t, filepath.Join(cursor, "skills", "own", "SKILL.md"), "---\nname: own\ndescription: Mine\n---\nText\n")
	args := []string{"--source", "grok", "--source-root", cursor}
	runSync(t, 0, with(args, "--switch-source")...)
	all := cursorFiles(t, cursor)
	got := runSync(t, 0, with(args, "--prune")...)
	if len(got.Operations) != 0 || !slices.Equal(all, cursorFiles(t, cursor)) || ownedUnder(t, cursor) != 4 {
		t.Fatalf("%s %+v", base, got)
	}
}

func TestSyncPruneManagedSourceKeepsProtections(t *testing.T) {
	base, cursor := managedSource(t)
	edited := filepath.Join(cursor, "agents", "lead.md")
	writeFile(t, edited, "edited")
	got := runSync(t, 0, "--prune")
	if len(got.Completed) != 1 || readFile(t, edited) != "edited" || !mentions(got.Warnings, "kept old Cursor file "+edited) {
		t.Fatalf("%+v", got)
	}

	// An interrupted run stops the next one until it is recovered.
	changes := readFile(t, filepath.Join(got.Backup, "changes.json"))
	marker := filepath.Join(filepath.Dir(syncStatePath(t)), "sync-pending.json")
	if err := os.WriteFile(marker, []byte(changes), 0600); err != nil {
		t.Fatal(err)
	}
	before := activeFiles(t, base, cursor)
	if got := runSync(t, 3, "--prune"); len(got.Completed) != 0 {
		t.Fatalf("%+v", got)
	}
	runText(t, 0, "rollback", "--recover", "--yes")
	if got := runSync(t, 0, "--prune"); got.Status != "stale" || !maps.Equal(before, activeFiles(t, base, cursor)) {
		t.Fatalf("%+v", got)
	}
}

func TestSyncPruneStateNamesTheRetiredHarness(t *testing.T) {
	_, cursor := managedSource(t)
	runSync(t, 0, "--prune")
	text := strings.Join(strings.Fields(runText(t, 0, "rollback", "--dry-run")), " ")
	if !strings.Contains(text, "This restores 2 files for "+state.RetiredDisplayName("cursor")+", which hs no longer supports. You can remove them again with hs --prune once it is allowed.") {
		t.Fatal(cursor, text)
	}
}

func TestSyncWatchWithManagedSourceRemovesNothing(t *testing.T) {
	base, cursor := managedSource(t)
	before := activeFiles(t, base, "none")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	output, done := make(watchOutput, 16), make(chan error, 1)
	go func() {
		done <- runWatch(ctx, filepath.Dir(syncStatePath(t)), syncFlags{targets: targetNames{"codex"}, workers: 1, machine: true}, output)
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	for _, name := range []string{"", "second"} {
		if name != "" {
			claudeSkill(t, base, name, "Text")
		}
		var r syncer.Report
		select {
		case msg := <-output:
			if err := json.Unmarshal(msg, &r); err != nil || r.Exit != 0 || len(r.Kept) != 0 || !mentions(r.Warnings, "hs still owns", cursor) {
				t.Fatalf("%v %s", err, msg)
			}
		case <-ctx.Done():
			t.Fatal("watch timeout")
		}
		for _, op := range r.Operations {
			if op.Action == "remove" {
				t.Fatalf("%+v", op)
			}
		}
	}
	after := activeFiles(t, base, "none")
	for path, text := range before {
		if after[path] != text {
			t.Fatal("changed", path)
		}
	}
}
