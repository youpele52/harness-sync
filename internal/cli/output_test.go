package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"harness-sync/internal/plan"
	"harness-sync/internal/syncer"
)

func checkWidth(t *testing.T, out string, width int) {
	t.Helper()
	for _, s := range strings.Split(out, "\n") {
		if utf8.RuneCountInString(s) > width || strings.ContainsAny(s, "\r\x1b") {
			t.Fatalf("unexpected line for %d columns: %q", width, s)
		}
	}
}

func TestSyncOutputDetectionFitsNarrowAndWideTerminals(t *testing.T) {
	home := syntheticHome(t)
	r := detectionReport{Harnesses: []detection{
		{Name: "claude-code", launcherFound: true, AutoTarget: true, State: "unverified", Root: filepath.Join(home, ".claude"), CheckedScope: []string{"sensitive-detail"}},
		{Name: "copilot", launcherUnknown: true, State: "unknown", Root: filepath.Join(home, strings.Repeat("long", 48))},
		{Name: "devin-local", State: "unverified", Root: filepath.Join(home, "stale-root")},
		{Name: "antigravity", State: "not_found_in_checked_locations", Root: filepath.Join(home, "absent-root")},
	}}
	for _, width := range []int{32, 40, 64, 80, 100} {
		t.Setenv("COLUMNS", fmt.Sprint(width))
		var out bytes.Buffer
		if err := printDetection(&out, r, false); err != nil {
			t.Fatal(err)
		}
		s := out.String()
		checkWidth(t, s, width)
		fields := strings.Join(strings.Fields(s), " ")
		for _, want := range []string{"Harness Installed Selection", "Claude Code Yes Automatic", "GitHub Copilot CLI Unknown Check failed", "Devin Local No Manual only", "Antigravity No Not found"} {
			if !strings.Contains(fields, want) {
				t.Fatalf("missing %q in %s", want, s)
			}
		}
		if strings.Contains(s, "stale-root") || strings.Contains(s, "absent-root") || strings.Contains(s, ".claude") != (width >= 64) {
			t.Fatal(s)
		}
		if !strings.Contains(s, "--verbose") {
			t.Fatal(s)
		}
		if strings.Contains(s, "sensitive-detail") || strings.Contains(s, home) || strings.Contains(s, "Config path") != (width >= 64) {
			t.Fatal(s)
		}
		out.Reset()
		if err := printDetection(&out, r, true); err != nil {
			t.Fatal(err)
		}
		checkWidth(t, out.String(), width)
		if !strings.Contains(out.String(), "sensitive-detail") {
			t.Fatal(out.String())
		}
	}
}

func TestSyncOutputGroupsWarningsConflictsAndShowsRemovals(t *testing.T) {
	t.Setenv("COLUMNS", "64")
	r := syncer.Report{Mode: "dry-run", Source: "opencode", Targets: []string{"claude-code", "codex"}, Status: "conflict", Exit: 3}
	for i := range 80 {
		path := fmt.Sprintf("/anonymous/skills/item-%d", i)
		r.Operations = append(r.Operations, plan.Intent{Target: "codex", Action: "create", Kind: "link", Destination: path})
		r.Conflicts = append(r.Conflicts, plan.IntentConflict{Target: "claude-code", Destination: path, Reason: "unowned file"})
		r.Warnings = append(r.Warnings, `codex: source field "tools" may differ`)
	}
	r.Operations = append(r.Operations, plan.Intent{Target: "codex", Action: "remove", Destination: "/keep-visible"})
	r.Warnings = append(r.Warnings, "Important warning\x1b[2J")
	var out bytes.Buffer
	if err := printSummary(&out, r, syncFlags{}); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	checkWidth(t, s, 64)
	if strings.Count(s, "\n") > 28 || !strings.Contains(s, "No changes applied") || !strings.Contains(s, "keep-visible") || !strings.Contains(s, "Important warning") || strings.Count(s, "unowned file") != 1 || strings.Contains(s, "item-79") {
		t.Fatal(s)
	}
	out.Reset()
	if err := printSummary(&out, r, syncFlags{verbose: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "item-79") || !strings.Contains(out.String(), "tools") {
		t.Fatal("missing verbose details")
	}
}

func TestSyncOutputJSONUnaffectedByVerbose(t *testing.T) {
	syntheticHome(t)
	for _, args := range [][]string{{"detect", "--json"}, {"inventory", "--report", "--source", "opencode"}, {"--dry-run", "--source", "opencode", "--target", "grok", "--json"}} {
		var a, b, stderr bytes.Buffer
		if Main(args, &a, &stderr) != 0 || Main(append(args, "--verbose"), &b, &stderr) != 0 || !json.Valid(a.Bytes()) || a.String() != b.String() {
			t.Fatal(args, stderr.String())
		}
	}
}

func TestSyncOutputUpToDate(t *testing.T) {
	syntheticHome(t)
	args := []string{"--source", "opencode", "--target", "claude-code"}
	runSync(t, 0, args...)
	for _, mode := range []string{"sync", "--dry-run", "--status"} {
		var out bytes.Buffer
		if Main(append([]string{mode}, args...), &out, &out) != 0 || !strings.Contains(out.String(), "Up to date") || !strings.Contains(out.String(), "No changes needed") {
			t.Fatal(mode, out.String())
		}
	}
}

func TestSyncExactForeignFilesNotClaimedOrPruned(t *testing.T) {
	base := syntheticHome(t)
	target := filepath.Join(base, ".claude")
	other := filepath.Join(base, "separate-state")
	args := []string{"--source", "opencode", "--target", "claude-code", "--copy-skills"}
	runSync(t, 0, args...)
	// Reuse the files from a different state directory. A byte match can
	// suppress an operation but cannot confer ownership of either artifact.
	args = append(args, "--state-dir", other)
	for _, mode := range []string{"--dry-run", "--status", "--prune"} {
		r := runSync(t, 0, append(args, mode)...)
		if r.Status != "clean" || len(r.Operations) > 0 || r.Backup != "" {
			t.Fatal(r)
		}
	}
	if _, err := os.Lstat(other); !os.IsNotExist(err) {
		t.Fatal("claimed foreign items", err)
	}
	if err := os.WriteFile(filepath.Join(target, "skills/example/assets/readme"), []byte("customized"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := runSync(t, 3, append(args, "--prune")...); got.Status != "conflict" {
		t.Fatal(got)
	}
}

func TestSyncOutputInventoryAndHelp(t *testing.T) {
	syntheticHome(t)
	t.Setenv("COLUMNS", "44")
	for _, args := range [][]string{{"--help"}, {"inventory", "--help"}, {"inventory", "--source", "opencode"}, {"detect", "--verbose"}} {
		var out bytes.Buffer
		if code := Main(args, &out, &out); code != 0 {
			t.Fatal(code, out.String())
		}
		checkWidth(t, out.String(), 44)
		if strings.Contains(out.String(), "Skills: [") || strings.Contains(out.String(), "Agents: [") {
			t.Fatal(out.String())
		}
	}
}

func TestSyncCommandHelpUsesSharedOptions(t *testing.T) {
	t.Setenv("COLUMNS", "44")
	for _, args := range [][]string{{"--help"}, {"detect", "--help"}, {"legacy-inspect", "--help"}, {"inventory", "--help"}, {"version", "--help"}, {"source", "--help"}, {"source", "show", "--help"}} {
		var out, stderr bytes.Buffer
		if code := Main(args, &out, &stderr); code != 0 {
			t.Fatalf("%v: exit %d: %s %s", args, code, out.String(), stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatal(stderr.String())
		}
		help := out.String()
		checkWidth(t, help, 44)
		if !strings.Contains(help, "Usage: hs") || !strings.Contains(help, "Options") || !strings.Contains(help, "--json") {
			t.Fatalf("%v: nonstandard help: %s", args, help)
		}
	}
}

func TestSyncRootOverrideHelp(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	for _, args := range [][]string{{"--help"}, {"detect", "--help"}, {"inventory", "--help"}} {
		var out, stderr bytes.Buffer
		if code := Main(args, &out, &stderr); code != 0 || !strings.Contains(out.String(), "HARNESS=ABSOLUTE_DIR") || stderr.Len() != 0 {
			t.Fatal(args, code, out.String(), stderr.String())
		}
	}
}
