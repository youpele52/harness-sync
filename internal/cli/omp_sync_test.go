package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var ompNames = []string{"scout", "reviewer", "security-reviewer", "task", "sonic", "main", "sub"}

func claudeAgent(t *testing.T, base, name, body string) string {
	t.Helper()
	path := filepath.Join(base, ".claude", "agents", name+".md")
	writeFile(t, path, "---\nname: "+name+"\ndescription: "+name+"\n---\n"+body+"\n")
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func ompFiles(t *testing.T, base string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(base, ".omp", "agent", "agents"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, strings.TrimSuffix(entry.Name(), ".md"))
	}
	return names
}

func runText(t *testing.T, code int, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if got := Main(args, &out, &out); got != code {
		t.Fatalf("%v: exit %d: %s", args, got, &out)
	}
	return out.String()
}

func TestSyncOmpRenamesOnlyInOmp(t *testing.T) {
	base := syntheticHome(t)
	for _, name := range append(slices.Clone(ompNames), "writer") {
		claudeAgent(t, base, name, "Prompt")
	}
	args := []string{"--source", "claude-code", "--target", "omp", "--target", "codex"}
	text := runText(t, 0, append(args, "--dry-run")...)
	for _, want := range []string{"Renamed agents", "omp has its own `reviewer`; yours is `reviewer-custom` there.", "omp reserves `main`; yours is `main-custom` there."} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q: %s", want, text)
		}
	}
	got := runSync(t, 0, args...)
	var renamed []string
	for _, rename := range got.AgentRenames {
		reason := "native_agent"
		if rename.SourceName == "main" || rename.SourceName == "sub" {
			reason = "reserved_name"
		}
		if rename.Target != "omp" || rename.Name != rename.SourceName+"-custom" || rename.Reason != reason || !strings.Contains(readFile(t, rename.Destination), `name: "`+rename.Name+`"`) {
			t.Fatalf("%+v", rename)
		}
		renamed = append(renamed, rename.SourceName)
	}
	want := slices.Sorted(slices.Values(ompNames))
	if !slices.Equal(renamed, want) {
		t.Fatalf("got %v, want %v", renamed, want)
	}
	files := ompFiles(t, base)
	if len(files) != 8 || !slices.Contains(files, "writer") {
		t.Fatal(files)
	}
	for _, name := range ompNames {
		readFile(t, filepath.Join(base, ".codex", "agents", name+".toml"))
	}
	again := runSync(t, 0, args...)
	if again.Status != "clean" || len(again.AgentRenames) != 7 {
		t.Fatalf("%+v", again)
	}
	if text := runText(t, 0, args...); strings.Contains(text, "yours is") {
		t.Fatal(text)
	}
	if text := runText(t, 0, append(args, "--verbose")...); !strings.Contains(text, "yours is") {
		t.Fatal(text)
	}
	d := readDiagnostic(t, 0, "validate", "--source", "claude-code", "--target", "omp")
	if count := len(slices.DeleteFunc(slices.Clone(d.Issues), func(f finding) bool { return f.Code != "renamed_agent" || f.Severity != "info" })); count != 7 {
		t.Fatalf("%d renames in %+v", count, d.Issues)
	}
}

func TestSyncOmpOwnershipFollowsTheRenamedFile(t *testing.T) {
	base := syntheticHome(t)
	source := claudeAgent(t, base, "reviewer", "First")
	custom := filepath.Join(base, ".omp", "agent", "agents", "reviewer-custom.md")
	args := []string{"--source", "claude-code", "--target", "omp"}
	runSync(t, 0, args...)
	claudeAgent(t, base, "reviewer", "Second")
	runSync(t, 0, args...)
	if !strings.Contains(readFile(t, custom), "Second") {
		t.Fatal("not updated")
	}

	// The user's own reviewer-custom takes its natural file.
	own := claudeAgent(t, base, "reviewer-custom", "Own")
	got := runSync(t, 0, args...)
	if !slices.Equal(ompFiles(t, base), []string{"reviewer-custom-2", "reviewer-custom"}) && !slices.Equal(ompFiles(t, base), []string{"reviewer-custom", "reviewer-custom-2"}) {
		t.Fatal(ompFiles(t, base))
	}
	if !strings.Contains(readFile(t, custom), "Own") || len(got.AgentRenames) != 1 || got.AgentRenames[0].Name != "reviewer-custom-2" {
		t.Fatalf("%+v", got)
	}
	if err := os.Remove(own); err != nil {
		t.Fatal(err)
	}
	got = runSync(t, 0, append(args, "--prune")...)
	if !slices.Equal(ompFiles(t, base), []string{"reviewer-custom"}) || !strings.Contains(readFile(t, custom), "Second") {
		t.Fatalf("%v %+v", ompFiles(t, base), got)
	}

	claudeAgent(t, base, "writer", "Keep")
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	mockLauncher(t, base, "omp") // hs --prune selects it, and the saved source
	setSource(t, "claude-code")
	const loads = "omp still loads reviewer-custom until you run hs --prune."
	if got = runSync(t, 0, args...); !slices.Contains(got.Warnings, loads) || !slices.Contains(got.Stale, custom) {
		t.Fatalf("%+v", got)
	}
	if got = runSync(t, 0, append(args, "--prune")...); slices.Contains(got.Warnings, loads) || !slices.Equal(ompFiles(t, base), []string{"writer"}) {
		t.Fatalf("%+v %v", got, ompFiles(t, base))
	}
}

func TestSyncOmpUnownedFileStaysAConflict(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "reviewer", "Prompt")
	custom := filepath.Join(base, ".omp", "agent", "agents", "reviewer-custom.md")
	native := filepath.Join(filepath.Dir(custom), "reviewer.md")
	writeFile(t, custom, "mine")
	writeFile(t, native, "also mine")
	got := runSync(t, 3, "--source", "claude-code", "--target", "omp")
	if len(got.Conflicts) != 1 || got.Conflicts[0].Destination != custom || len(got.AgentRenames) != 1 || readFile(t, custom) != "mine" || readFile(t, native) != "also mine" {
		t.Fatalf("%+v", got)
	}
}

func TestDiffOmpFindsRenamedAgents(t *testing.T) {
	base := syntheticHome(t)
	source := claudeAgent(t, base, "reviewer", "First")
	claudeAgent(t, base, "writer", "Other")
	scope := []string{"--source", "claude-code", "--target", "omp"}
	custom := filepath.Join(base, ".omp", "agent", "agents", "reviewer-custom.md")
	diff := func(name string) diagnostic {
		t.Helper()
		return readDiagnostic(t, 0, append([]string{"diff", "--agent", name}, scope...)...)
	}
	for _, name := range []string{"reviewer", "reviewer-custom"} {
		if d := diff(name); len(d.Operations) != 1 || d.Operations[0].Destination != custom {
			t.Fatalf("%s: %+v", name, d)
		}
	}
	runSync(t, 0, scope...)
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	if d := diff("reviewer"); len(d.Operations) != 0 || !slices.Equal(d.Stale, []string{custom}) {
		t.Fatalf("%+v", d)
	}
	if d := diff("writer"); len(d.Stale) != 0 || d.Status != "clean" {
		t.Fatalf("%+v", d)
	}
}

func TestSyncOmpAsSourceSkipsManagedFiles(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "reviewer", "Prompt")
	runSync(t, 0, "--source", "claude-code", "--target", "omp")
	writeFile(t, filepath.Join(base, ".omp", "agent", "agents", "local.md"), "---\nname: local\ndescription: Local\n---\nBody\n")
	a := answers{t: t}
	a.run(0, "source", "set", "opencode")
	a.run(0, "--import-from", "omp", "--json")
	for name, want := range map[string]bool{"local": true, "reviewer": false, "reviewer-custom": false} {
		_, err := os.Stat(filepath.Join(base, ".config", "opencode", "agents", name+".md"))
		if (err == nil) != want {
			t.Fatalf("%s: %v", name, err)
		}
	}
}
