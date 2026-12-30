package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"harness-sync/internal/syncer"
)

const sharedRoots = "Pi and Oh My Pi "

func TestSyncOmpAndPiSharedRootsAreRefused(t *testing.T) {
	base := syntheticHome(t)
	shared := filepath.Join(base, "shared")
	writeFile(t, filepath.Join(shared, "agents", "review.md"), "---\nname: review\ndescription: Review\n---\nBody\n")
	nested := filepath.Join(shared, "inner")
	refused := func(where string, args ...string) {
		t.Helper()
		if got := runSync(t, 3, args...); !strings.Contains(strings.Join(got.Errors, " "), sharedRoots) || !strings.Contains(strings.Join(got.Errors, " "), where) || !strings.Contains(strings.Join(got.Errors, " "), "OMP_PROFILE") {
			t.Fatalf("%v: %+v", args, got)
		}
	}
	both := func(pi, omp string) []string {
		return []string{"--source", "opencode", "--prepare-pi-agents", "--target-root-for", "pi=" + pi, "--target-root-for", "omp=" + omp}
	}
	refused("both use "+shared, both(shared, shared)...)
	refused("overlapping folders ("+shared+" and "+nested+")", both(shared, nested)...)
	refused("overlapping folders", both(nested, shared)...)
	refused("both use "+shared, "--source", "omp", "--source-root", shared, "--prepare-pi-agents", "--target-root-for", "pi="+shared)
	refused("both use "+shared, "--source", "pi", "--source-root", shared, "--target-root-for", "omp="+shared)
	link := filepath.Join(base, "link")
	if err := os.Symlink(shared, link); err == nil {
		refused("overlapping folders", both(shared, link)...)
	}
	runSync(t, 0, append(both(filepath.Join(base, "a"), filepath.Join(base, "b")), "--dry-run")...)
	runSync(t, 0, "--source", "opencode", "--target-root-for", "omp="+nested, "--dry-run")
}

func TestSyncOmpSharedRootIsSkippedAutomatically(t *testing.T) {
	base := syntheticHome(t)
	shared := filepath.Join(base, "shared")
	t.Setenv("PI_CODING_AGENT_DIR", shared)
	for _, name := range []string{"pi", "omp", "claude"} {
		mockLauncher(t, base, name)
	}
	warning := "Skipped Oh My Pi: it shares " + shared + " with Pi. Give omp its own folder with OMP_PROFILE."
	args := []string{"--source", "opencode", "--prepare-pi-agents"}
	d := readDiagnostic(t, 0, append([]string{"diff"}, args...)...)
	if !slices.Contains(d.Warnings, warning) || len(d.Operations) == 0 {
		t.Fatalf("%+v", d)
	}
	got := runSync(t, 0, args...)
	if !slices.Contains(got.Warnings, warning) || slices.Contains(got.Targets, "omp") || !slices.Contains(got.Targets, "pi") || !slices.Contains(got.Targets, "claude-code") {
		t.Fatalf("%+v", got)
	}
	readFile(t, filepath.Join(base, ".claude", "agents", "review.md"))
	if got = runSync(t, 0, append(args, "--status")...); got.Status != "clean" || !slices.Contains(got.Warnings, warning) {
		t.Fatalf("%+v", got)
	}
	t.Setenv("OMP_PROFILE", "work")
	if got = runSync(t, 0, append(args, "--dry-run")...); !slices.Contains(got.Targets, "omp") || slices.Contains(got.Warnings, warning) {
		t.Fatalf("%+v", got)
	}
}

func TestSyncOmpSharedRootWithPiSource(t *testing.T) {
	base := syntheticHome(t)
	shared := filepath.Join(base, "shared")
	writeFile(t, filepath.Join(shared, "agents", "review.md"), "---\nname: review\ndescription: Review\n---\nBody\n")
	mockLauncher(t, base, "omp")
	mockLauncher(t, base, "claude")
	const suggestion = "sync only omp"
	for _, explicit := range []bool{false, true} {
		args := []string{"--source", "pi", "--dry-run"}
		if explicit {
			t.Setenv("PI_CODING_AGENT_DIR", "")
			t.Setenv("PI_CONFIG_DIR", "shared-config")
			root := filepath.Join(base, "shared-config")
			writeFile(t, filepath.Join(root, "agents", "review.md"), "---\nname: review\ndescription: Review\n---\nBody\n")
			args = append(args, "--source-root", root)
		} else {
			t.Setenv("PI_CODING_AGENT_DIR", shared)
		}
		got := runSync(t, 0, args...)
		text := strings.Join(got.Warnings, " ")
		if !strings.Contains(text, "Skipped Oh My Pi: it shares ") || strings.Contains(text, suggestion) || !slices.Equal(got.Targets, []string{"claude-code"}) {
			t.Fatalf("%+v", got)
		}
	}
}

func TestSyncOmpSharedRootWatchWarnsOnce(t *testing.T) {
	base := syntheticHome(t)
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(base, "shared"))
	for _, name := range []string{"pi", "omp", "claude"} {
		mockLauncher(t, base, name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	output := make(watchOutput, 16)
	done := make(chan error, 1)
	go func() {
		done <- runWatch(ctx, filepath.Join(base, "state"), syncFlags{source: "opencode", workers: 1, machine: true, prepare: true}, output)
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	for i, want := range []int{1, 0} {
		if i == 1 {
			writeFile(t, filepath.Join(base, ".config", "opencode", "agents", "review.md"), "---\ndescription: Review\nmode: subagent\n---\nChanged\n")
		}
		select {
		case msg := <-output:
			var got syncer.Report
			if err := json.Unmarshal(msg, &got); err != nil || got.Exit != 0 || strings.Count(strings.Join(got.Warnings, " "), "Skipped Oh My Pi") != want {
				t.Fatalf("report %d: %s", i, msg)
			}
		case err := <-done:
			done <- nil
			t.Fatalf("watch returned: %v", err)
		case <-ctx.Done():
			t.Fatal("watch timeout")
		}
	}
	readFile(t, filepath.Join(base, ".claude", "agents", "review.md"))
}
