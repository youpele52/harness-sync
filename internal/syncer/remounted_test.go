package syncer

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/inspection"
	"harness-sync/internal/model"
	"harness-sync/internal/plan"
)

var savedDevice = regexp.MustCompile(`"(darwin|linux:\d+):(\d+):`)

// otherDevice gives every identity a device number that it did not have yet.
func otherDevice(data []byte) []byte { return savedDevice.ReplaceAll(data, []byte(`"$1:9$2:`)) }

func skipWithoutDevices(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows records the volume serial number, which does not change")
	}
}

// changeDevice rewrites every saved record as if the volume had another device
// number at that time. Digests of the changed manifests are rewritten too.
func changeDevice(t *testing.T, stateDir string) {
	t.Helper()
	files, digests := map[string]string{}, []string{}
	err := filepath.WalkDir(stateDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() || filepath.Ext(path) != ".json" {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		changed := otherDevice(data)
		if filepath.Base(path) == "manifest.json" {
			digests = append(digests, digest(data), digest(changed))
		}
		files[path] = string(changed)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(digests) == 0 {
		t.Fatal("no saved manifest")
	}
	replacer := strings.NewReplacer(digests...)
	for path, text := range files {
		if err := os.WriteFile(path, []byte(replacer.Replace(text)), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func remountedFixture(t *testing.T) string {
	t.Helper()
	skipWithoutDevices(t)
	base := t.TempDir()
	for _, name := range []string{"kept", "dropped"} {
		writeFixture(t, filepath.Join(base, "source", "skills", name, "SKILL.md"))
	}
	return base
}

func mustRun(t *testing.T, o Options) Report {
	t.Helper()
	r := Run(o)
	if r.Exit != 0 || r.Status != "synced" {
		t.Fatalf("%+v", r)
	}
	return r
}

// checkRemounted edits, creates and prunes items after a device change, then
// takes that back after another one.
func checkRemounted(t *testing.T, base string, copies bool, remount func()) {
	t.Helper()
	stateDir := filepath.Join(base, "state")
	mustRun(t, interruptedOptions(base, true, copies))
	original := outputs(t, base)
	remount()
	if r := Run(interruptedOptions(base, true, copies)); r.Exit != 0 || r.Status != "clean" {
		t.Fatalf("%+v", r)
	}
	second := mustRun(t, interruptedOptions(base, false, copies))
	edited := outputs(t, base)
	if maps.Equal(edited, original) || edited[filepath.Join("agents", "review.md")] != "new" || edited[filepath.Join("agents", "gone.md")] != "" {
		t.Fatal(edited)
	}
	remount()
	if err := UndoLatest(stateDir, filepath.Base(second.Backup)); err != nil {
		t.Fatal(err)
	}
	if now := outputs(t, base); !maps.Equal(now, original) {
		t.Fatal(now)
	}
}

func TestDeviceChangeKeepsSyncPruneAndRollbackWorking(t *testing.T) {
	for _, copies := range []bool{false, true} {
		t.Run(map[bool]string{false: "links", true: "copies"}[copies], func(t *testing.T) {
			base := remountedFixture(t)
			stateDir := filepath.Join(base, "state")
			remount := func() { changeDevice(t, stateDir) }
			checkRemounted(t, base, copies, remount)
			remount()

			// Rollback --to crosses two runs from before a device change.
			start := mustRun(t, interruptedOptions(base, false, copies))
			want := outputs(t, base)
			for _, text := range []string{"third", "fourth"} {
				o := interruptedOptions(base, false, copies)
				o.Input.Rendered[0].Agents[0].Content = text
				mustRun(t, o)
				remount()
			}
			reviewed, err := PlanRollbackRange(stateDir, filepath.Base(start.Backup))
			if err != nil || len(reviewed.RunIDs) != 2 {
				t.Fatal(reviewed.RunIDs, err)
			}
			if err = ApplyRollbackRange(stateDir, reviewed); err != nil {
				t.Fatal(err)
			}
			if now := outputs(t, base); !maps.Equal(now, want) {
				t.Fatal(now)
			}
			remount()
			if r := Run(interruptedOptions(base, false, copies)); r.Exit != 0 || r.Status != "clean" {
				t.Fatalf("%+v", r)
			}
		})
	}
}

// replaceSame puts another file with the same content at path.
func replaceSame(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err == nil {
		err = os.WriteFile(path+".tmp", data, 0600)
	}
	if err == nil {
		err = os.Rename(path+".tmp", path)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func edit(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("mine"), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDeviceChangeStillProtectsReplacedAndEditedFiles(t *testing.T) {
	for name, damage := range map[string]func(*testing.T, string){"replaced": replaceSame, "edited": edit} {
		// The next run would update review.md and prune gone.md.
		for _, agent := range []string{"review.md", "gone.md"} {
			t.Run(name+" "+agent, func(t *testing.T) {
				base := remountedFixture(t)
				first := mustRun(t, interruptedOptions(base, true, false))
				path := filepath.Join(base, "dest", "agents", agent)
				damage(t, path)
				before := outputs(t, base)
				changeDevice(t, filepath.Join(base, "state"))
				r := Run(interruptedOptions(base, false, false))
				if r.Exit != 3 || !slices.ContainsFunc(r.Conflicts, func(c plan.IntentConflict) bool { return c.Destination == path }) {
					t.Fatalf("%+v", r)
				}
				if err := UndoLatest(filepath.Join(base, "state"), filepath.Base(first.Backup)); err == nil {
					t.Fatal("undo accepted a foreign file")
				}
				if now := outputs(t, base); !maps.Equal(now, before) {
					t.Fatal(now)
				}
			})
		}
	}
}

// A sample of the steps in TestInterruptedSync, each followed by a restart.
func TestDeviceChangeDuringAnInterruptedSync(t *testing.T) {
	skipWithoutDevices(t)
	for _, copies := range []bool{false, true} {
		last := complete(t, interruptedFixture(t, copies), "second", copies)
		for step := last / 3; step < last; step += last / 7 {
			t.Run(fmt.Sprintf("copies=%v/%d", copies, step), func(t *testing.T) {
				t.Parallel()
				base := interruptedFixture(t, copies)
				before := outputs(t, base)
				if !interrupted(t, base, "second", copies, step) {
					t.Fatal("not interrupted")
				}
				if _, err := os.Lstat(filepath.Join(base, "state", "sync-pending.json")); err != nil {
					t.Fatalf("step %d of %d: %v", step, last, err)
				}
				changeDevice(t, filepath.Join(base, "state"))
				checkRecovered(t, base, copies, before)
			})
		}
	}
}

func TestDeviceChangeKeepsImportWorking(t *testing.T) {
	const marker = "<!-- harness-sync:managed version=1 target=opencode source=codex -->\n"
	for _, replaced := range []bool{false, true} {
		t.Run(map[bool]string{false: "same", true: "replaced"}[replaced], func(t *testing.T) {
			base := remountedFixture(t)
			stateDir, source, other := filepath.Join(base, "state"), filepath.Join(base, "source"), filepath.Join(base, "other")
			mustRun(t, interruptedOptions(base, true, false))
			writeFixture(t, filepath.Join(other, "skills", "imported", "SKILL.md"))
			if replaced {
				if err := os.Rename(source, source+"-old"); err != nil {
					t.Fatal(err)
				}
				if err := os.CopyFS(source, os.DirFS(source+"-old")); err != nil {
					t.Fatal(err)
				}
			}
			changeDevice(t, stateDir)
			o := Options{Workers: 1, Copy: true, ImportInto: "opencode", ImportRoots: []string{source}, Input: inspection.Request{Source: "codex", Roots: []string{other}, Skills: filepath.Join(other, "skills"), State: stateDir,
				Targets: []inspection.Target{{Name: "opencode", Root: source}}, Agents: []string{"added"}, Rendered: []model.RenderedTarget{{Target: "opencode", Agents: []model.RenderedAgent{{Name: "added", Content: marker + "added"}}}}}}
			o.Input.Portability.Shared = []string{"imported"}
			added := filepath.Join(source, "agents", "added.md")
			if replaced {
				if r := Run(o); r.Exit != 3 || !strings.Contains(strings.Join(r.Errors, " "), "source root changed: "+source) {
					t.Fatalf("%+v", r)
				}
				if _, err := os.Lstat(added); !os.IsNotExist(err) {
					t.Fatal("imported into another source:", err)
				}
				return
			}
			r := mustRun(t, o)
			if data, err := os.ReadFile(added); err != nil || string(data) != "added" || len(r.Completed) != 2 {
				t.Fatalf("%q %v %+v", data, err, r)
			}
			changeDevice(t, stateDir)
			if err := UndoLatest(stateDir, filepath.Base(r.Backup)); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(added); !os.IsNotExist(err) {
				t.Fatal("import not undone:", err)
			}
		})
	}
}

func TestDeviceChangeKeepsUpdatesWorking(t *testing.T) {
	skipWithoutDevices(t)
	for name, c := range map[string]struct {
		damage func(*testing.T, string)
		want   bool
	}{
		"same":     {func(*testing.T, string) {}, true},
		"replaced": {replaceSame, false},
		"edited":   {edit, false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path, receipt := filepath.Join(dir, "hs"), filepath.Join(dir, "receipt.json")
			if err := writeNew(path, []byte("binary")); err != nil {
				t.Fatal(err)
			}
			old, err := observeRelease(path)
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(installReceipt{"v0.1.3", path, old.Object.Identity, old.Object.ContentSHA256, dir})
			if err != nil {
				t.Fatal(err)
			}
			if err = writeNew(receipt, otherDevice(data)); err != nil {
				t.Fatal(err)
			}
			c.damage(t, path)
			var prior plan.ObservedOutput
			if old, err = observeRelease(path); err == nil {
				prior, err = observe(receipt, false)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err = checkInstalled(path, receipt, dir, "v0.1.4", old, prior); (err == nil) != c.want {
				t.Fatal(err)
			}
		})
	}
}
