package syncer

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"harness-sync/internal/inspection"
	"harness-sync/internal/model"
)

const killed = 9

// interruptedOptions is a sync that has every kind of change. Before it, the
// first run has written the older items.
func interruptedOptions(base string, first, copies bool) Options {
	source, agents, skills := filepath.Join(base, "source"), []model.RenderedAgent{{Name: "review", Content: "new"}, {Name: "fresh", Content: "fresh"}}, []string{"kept"}
	if first {
		agents, skills = []model.RenderedAgent{{Name: "review", Content: "original"}, {Name: "gone", Content: "gone"}}, []string{"kept", "dropped"}
	}
	var names []string
	for _, agent := range agents {
		names = append(names, agent.Name)
	}
	input := inspection.Request{Source: "opencode", Roots: []string{source}, Skills: filepath.Join(source, "skills"), State: filepath.Join(base, "state"), Prune: true,
		Targets: []inspection.Target{{Name: "claude-code", Root: filepath.Join(base, "dest")}}, Agents: names, Rendered: []model.RenderedTarget{{Target: "claude", Agents: agents}}}
	input.Portability.Shared = skills
	return Options{Workers: 1, Copy: copies, Input: input}
}

// TestInterruptedChild runs one command and exits at a checkpoint. It never
// waits for the disk: a killed process, unlike a power cut, loses no writes.
func TestInterruptedChild(t *testing.T) {
	base := os.Getenv("HS_TEST_BASE")
	if base == "" {
		t.Skip("only for the interrupted runs")
	}
	limit, err := strconv.Atoi(os.Getenv("HS_TEST_STEPS"))
	if err != nil {
		t.Fatal(err)
	}
	flush = func(*os.File) error { return nil }
	steps := 0
	checkpoint = func() {
		if steps++; steps > limit {
			os.Exit(killed)
		}
	}
	copies, stateDir := os.Getenv("HS_TEST_COPY") != "", filepath.Join(base, "state")
	switch mode := os.Getenv("HS_TEST_MODE"); mode {
	case "recover":
		pending, err := PendingRecovery(stateDir)
		if err == nil && pending != nil {
			err = RecoverPending(stateDir, *pending)
		}
		if err == nil {
			_, err = ListRecovery(stateDir)
		}
		if err != nil {
			t.Fatal(err)
		}
	default:
		if r := Run(interruptedOptions(base, mode == "first", copies)); r.Exit != 0 {
			t.Fatal(r.Errors)
		}
	}
	if err := os.WriteFile(filepath.Join(base, "steps"), []byte(strconv.Itoa(steps)), 0600); err != nil {
		t.Fatal(err)
	}
}

// interrupted runs a child and reports whether it was killed before the end.
func interrupted(t *testing.T, base, mode string, copies bool, steps int) bool {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestInterruptedChild$")
	cmd.Env = append(os.Environ(), "GORACE=atexit_sleep_ms=0", "HS_TEST_BASE="+base, "HS_TEST_MODE="+mode, "HS_TEST_STEPS="+strconv.Itoa(steps))
	if copies {
		cmd.Env = append(cmd.Env, "HS_TEST_COPY=1")
	}
	out, err := cmd.CombinedOutput()
	if err != nil && cmd.ProcessState.ExitCode() != killed {
		t.Fatalf("%s: %v %s", mode, err, out)
	}
	return err != nil
}

// complete runs a child to its end and returns its number of checkpoints.
func complete(t *testing.T, base, mode string, copies bool) int {
	t.Helper()
	if interrupted(t, base, mode, copies, 1<<30) {
		t.Fatal(mode, "was killed")
	}
	data, err := os.ReadFile(filepath.Join(base, "steps"))
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(string(data))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func interruptedFixture(t *testing.T, copies bool) string {
	t.Helper()
	base := t.TempDir()
	for _, name := range []string{"kept", "dropped"} {
		writeFixture(t, filepath.Join(base, "source", "skills", name, "SKILL.md"))
	}
	complete(t, base, "first", copies)
	return base
}

// outputs lists what a harness could load.
func outputs(t *testing.T, base string) map[string]string {
	t.Helper()
	files, root := map[string]string{}, filepath.Join(base, "dest")
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		name, _ := filepath.Rel(root, path)
		if entry.Type()&os.ModeSymlink != 0 {
			files[name] = "link"
			return nil
		}
		data, err := os.ReadFile(path)
		files[name] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func withoutStages(files map[string]string) map[string]string {
	result := maps.Clone(files)
	maps.DeleteFunc(result, func(name, _ string) bool { return strings.Contains(name, ".hs-") })
	return result
}

// checkRecovered accepts only the complete old or the complete new state, and
// a next sync that works.
func checkRecovered(t *testing.T, base string, copies bool, before map[string]string) {
	t.Helper()
	complete(t, base, "recover", copies)
	now := withoutStages(outputs(t, base))
	if !maps.Equal(now, before) && (now[filepath.Join("agents", "review.md")] != "new" || len(now) != 3) {
		t.Fatalf("neither old nor new: %v", now)
	}
	complete(t, base, "second", copies)
}

func TestInterruptedSync(t *testing.T) {
	for _, copies := range []bool{false, true} {
		for step := range complete(t, interruptedFixture(t, copies), "second", copies) {
			t.Run(fmt.Sprintf("copies=%v/%d", copies, step), func(t *testing.T) {
				t.Parallel()
				base := interruptedFixture(t, copies)
				before := outputs(t, base)
				if !interrupted(t, base, "second", copies, step) {
					t.Fatal("not interrupted")
				}
				checkRecovered(t, base, copies, before)
			})
		}
	}
}

// Recovery can be killed too, so it is stopped at every step as well.
func TestInterruptedRecovery(t *testing.T) {
	every := 20
	if os.Getenv("HS_TEST_ALL") != "" {
		every = 1
	}
	for _, copies := range []bool{false, true} {
		last := complete(t, interruptedFixture(t, copies), "second", copies)
		for step := last - 1; step > 0; step -= every {
			t.Run(fmt.Sprintf("copies=%v/%d", copies, step), func(t *testing.T) {
				t.Parallel()
				for again := 0; ; again++ {
					base := interruptedFixture(t, copies)
					before := outputs(t, base)
					interrupted(t, base, "second", copies, step)
					if !interrupted(t, base, "recover", copies, again) {
						return
					}
					t.Log("recovery stopped at", again)
					checkRecovered(t, base, copies, before)
				}
			})
		}
	}
}
