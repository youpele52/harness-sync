//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"harness-sync/internal/legacy"
)

// Materialize the pinned Python snapshot only in a new test home.
func pythonFixture(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	source := filepath.Join(base, "source")
	home := filepath.Join(base, "home")
	data, err := os.ReadFile("../opencode/testdata/python-applied-snapshot.json")
	if err != nil {
		t.Fatal(err)
	}
	var entries map[string]struct{ Kind, Content, Target string }
	if err = json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	expand := func(name string) string { return strings.ReplaceAll(name, "<FIXTURE>", base) }
	write := func(name, value string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for name, item := range entries {
		path := expand(name)
		if !strings.HasPrefix(filepath.Clean(path), base+"/") {
			t.Fatal("fixture escaped home")
		}
		switch item.Kind {
		case "file":
			write(path, expand(item.Content))
		case "directory":
			if err := os.MkdirAll(path, 0700); err != nil {
				t.Fatal(err)
			}
		case "link":
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(expand(item.Target), path); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatal(item.Kind)
		}
	}
	write(filepath.Join(source, "opencode.json"), "{}\n")
	write(filepath.Join(source, "skills/example/SKILL.md"), "---\nname: example\ndescription: Example skill\n---\nFixture body.\n")
	write(filepath.Join(source, "agents/example-agent.md"), "---\ndescription: Example agent\nmode: subagent\n---\nFixture prompt.\n")
	return source, home
}

func inspectPython(t *testing.T, source, home string, want int) legacy.Report {
	t.Helper()
	before := snapshotFilteredFixture(t, filepath.Dir(home))
	var out, stderr bytes.Buffer
	args := []string{"legacy-inspect", "--source-root", source, "--home", home, "--json"}
	if got := Run(args, &out, &stderr); got != want {
		t.Fatalf("exit %d %s %s", got, out.String(), stderr.String())
	}
	var report legacy.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Ready || report.ExitCode != want || report.Scope != "python-v2-reconciliation" {
		t.Fatal(report)
	}
	if !reflect.DeepEqual(before, snapshotFilteredFixture(t, filepath.Dir(home))) {
		t.Fatal("legacy inspection wrote files")
	}
	var repeat bytes.Buffer
	if Run(args, &repeat, &stderr) != want || repeat.String() != out.String() {
		t.Fatal("nondeterministic report")
	}
	return report
}

func TestLegacyInventoryPreservesMatchingLinksAndSeparatesStale(t *testing.T) {
	source, home := pythonFixture(t)
	report := inspectPython(t, source, home, 0)
	if len(report.Entries) != 8 {
		t.Fatal(report)
	}
	for _, item := range report.Entries {
		if item.Status != "candidate" {
			t.Fatal(item)
		}
		if item.Kind == "skill_link" && item.Harness == "codex" && item.Destination != filepath.Join(home, ".agents/skills/example") {
			t.Fatal(item)
		}
	}
	if err := os.Rename(filepath.Join(source, "agents/example-agent.md"), filepath.Join(source, "previous")); err != nil {
		t.Fatal(err)
	}
	report = inspectPython(t, source, home, 3)
	stale := map[string]int{}
	for _, e := range report.Entries {
		if e.Status == "stale" {
			stale[e.Kind]++
		}
	}
	if stale["agent_link"] != 3 || stale["generated"] != 3 {
		t.Fatal(report)
	}
}

func TestLegacyForeignObjectsAndExposure(t *testing.T) {
	source, home := pythonFixture(t)
	path := filepath.Join(home, ".claude/skills/example")
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("elsewhere", path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, ".harness-sync/generated/codex/agents/example-agent.toml"), []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".pi/agent/settings.json"), []byte(`{"skills":["~/../source/skills","~/../source/skills"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	report := inspectPython(t, source, home, 3)
	conflicts := map[string]int{}
	for _, e := range report.Entries {
		if e.Status == "conflict" {
			conflicts[e.Kind]++
		}
	}
	if conflicts["generated"] != 1 || conflicts["skill_link"] != 1 || conflicts["settings"] != 1 {
		t.Fatal(report)
	}
}

func TestLegacyRejectsAmbiguousAndRedirectedManifest(t *testing.T) {
	for _, key := range []string{"version", "Version", "extra"} {
		t.Run(key, func(t *testing.T) {
			source, home := pythonFixture(t)
			path := filepath.Join(source, ".harness-sync/manifest.json")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(path, []byte(`{"`+key+`":2,`+string(data[1:])), 0600); err != nil {
				t.Fatal(err)
			}
			if len(inspectPython(t, source, home, 3).Errors) != 1 {
				t.Fatal("accepted ambiguous manifest")
			}
		})
	}
	source, home := pythonFixture(t)
	path := filepath.Join(source, ".harness-sync/manifest.json")
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".saved", path); err != nil {
		t.Fatal(err)
	}
	if len(inspectPython(t, source, home, 3).Errors) != 1 {
		t.Fatal("followed symlink")
	}
}

func TestLegacyUnrecordedDestinationsAreNotAdopted(t *testing.T) {
	source, home := pythonFixture(t)
	if err := os.WriteFile(filepath.Join(source, "agents/new.md"), []byte("---\ndescription: New\nmode: subagent\n---\nPrompt\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude/agents/new.md"), []byte("personal"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".agents/skills"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(source, "skills/example"), filepath.Join(home, ".agents/skills/example")); err != nil {
		t.Fatal(err)
	}
	r := inspectPython(t, source, home, 3)
	var found int
	for _, e := range r.Entries {
		if e.Status == "conflict" && (e.Kind == "shared_skill" || e.Name == "new") {
			found++
		}
	}
	if found != 2 {
		t.Fatal(r)
	}
}

func TestSyncRecordsNameLeftOutItems(t *testing.T) {
	const one = "1 linked or generated source item was left out. Any records of it are listed as stale."
	const two = "2 linked or generated source items were left out. Any records of them are listed as stale."
	generated := "---\ndescription: x\n---\n<!-- harness-sync:managed version=2 target=claude source=agents/x.md -->\n"
	for name, test := range map[string]struct {
		linked, generated, recorded bool
		note                        string
		code                        int
	}{
		"none":     {},
		"one":      {linked: true, note: one},
		"two":      {linked: true, generated: true, note: two},
		"recorded": {recorded: true, note: one, code: 3}, // because of the stale records, not the note
	} {
		t.Run(name, func(t *testing.T) {
			source, home := pythonFixture(t)
			agent := filepath.Join(source, "agents", "example-agent.md")
			if test.linked {
				if err := os.Symlink(home, filepath.Join(source, "skills", "zed")); err != nil {
					t.Fatal(err)
				}
			}
			if test.generated {
				writeFile(t, filepath.Join(source, "agents", "copied.md"), generated)
			}
			if test.recorded {
				if err := errors.Join(os.Rename(agent, filepath.Join(source, "mine.md")), os.Symlink("../mine.md", agent)); err != nil {
					t.Fatal(err)
				}
			}
			report := inspectPython(t, source, home, test.code)
			if notes := strings.Join(report.Notes[2:], "\n"); len(report.Errors) != 0 || notes != test.note {
				t.Fatalf("%q %+v", notes, report)
			}
			for _, more := range [][]string{nil, {"--verbose"}} {
				text := runText(t, test.code, append([]string{"legacy-inspect", "--source-root", source, "--home", home}, more...)...)
				text = strings.Join(strings.Fields(text), " ") // lines can wrap
				want := 0
				if test.note != "" {
					want = 1
				}
				if strings.Count(text, "left out") != want || !strings.Contains(text, test.note) {
					t.Fatal(text)
				}
			}
		})
	}
}
