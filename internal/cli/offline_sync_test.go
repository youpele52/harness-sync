package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"harness-sync/internal/syncer"
)

func TestSyncOfflinePartialAndAllWithheld(t *testing.T) {
	for _, target := range []string{"droid", "kiro"} {
		t.Run(target, func(t *testing.T) {
			base := syntheticHome(t)
			root := filepath.Join(base, "offline")
			args := []string{"--source", "claude-code", "--target-root-for", target + "=" + root}
			file := claudeAgent(t, base, "check", "Inspect")
			writeFile(t, file, "---\nname: check\ndescription: Check\ntools: Read\n---\nReview\n")
			for _, flags := range [][]string{{"--dry-run"}, {"--status"}, {"--prune"}, {}, {"--target-root-for", "omp=" + filepath.Join(base, "other")}} {
				r := runSync(t, 3, with(args, flags...)...)
				if !mentions(r.Warnings, "check", "withheld") || len(r.Completed) != 0 {
					t.Fatal(r)
				}
			}
			readDiagnostic(t, 3, append([]string{"validate"}, args...)...)
			readDiagnostic(t, 3, append([]string{"diff"}, args...)...)
			for _, path := range []string{root, filepath.Join(base, "other"), syncStatePath(t)} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("blocked batch wrote %s", path)
				}
			}
			dir := claudeSkill(t, base, "plain", "Before")
			bad := claudeSkill(t, base, "nested", "Outer")
			writeFile(t, filepath.Join(bad, "inner/SKILL.md"), "Inner")
			claudeSkill(t, base, "command", "!`never-run`")
			r := runSync(t, 0, args...)
			if len(r.Completed) != 1 || !mentions(r.Warnings, "nested", "withheld") || !mentions(r.Warnings, "command", "withheld") {
				t.Fatal(r)
			}
			out := filepath.Join(root, "skills/plain/SKILL.md")
			before := readFile(t, out)
			writeFile(t, filepath.Join(dir, "SKILL.md"), "---\nname: plain\ndescription: Example\ndisable-model-invocation: true\n---\nPrivate\n")
			runSync(t, 3, args...)
			claudeSkill(t, base, "safe", "Another")
			runSync(t, 3, with(args, "--prune")...)
			runSync(t, 0, args...)
			if readFile(t, out) != before {
				t.Fatal("withheld skill changed")
			}
		})
	}
}

func TestSourceDroidDisabledOnlyDoesNotReplaceDefault(t *testing.T) {
	base := syntheticHome(t)
	setSource(t, "opencode")
	root := filepath.Join(base, ".factory")
	writeFile(t, filepath.Join(root, "skills/hidden/SKILL.md"), "---\nname: hidden\ndescription: Hidden\n---\nBody\n")
	writeFile(t, filepath.Join(root, "settings.json"), `{"disabledSkills":["hidden"]}`)
	runText(t, 3, "source", "set", "droid")
	if out := runText(t, 0, "source", "show"); !strings.Contains(out, "OpenCode") {
		t.Fatal(out)
	}
	readDiagnostic(t, 3, "validate", "--source", "droid")
	runSync(t, 3, "--import-from", "droid")
}

func TestSyncDroidUserOverridesAndAlias(t *testing.T) {
	base := syntheticHome(t)
	args := []string{"--source", "claude-code", "--target", "droid"}
	root := filepath.Join(base, ".factory")
	settings := filepath.Join(root, "settings.json")
	local := filepath.Join(root, "settings.local.json")
	const config = `{"disabledSkills":["off"],"apiKey":"private-value"}`
	writeFile(t, settings, config)
	writeFile(t, local, `{"disabledSkills":["local"]}`)
	for _, name := range []string{"plain", "off", "local"} {
		claudeSkill(t, base, name, "Skill")
	}
	worker := claudeAgent(t, base, "worker", "Mine")
	r := runSync(t, 0, args...)
	if len(r.Completed) != 2 || !mentions(r.Warnings, "off", "disabled") || !mentions(r.Warnings, "local", "disabled") || readFile(t, settings) != config {
		t.Fatal(r)
	}
	out := filepath.Join(root, "droids/worker-custom.md")
	before := readFile(t, out)
	for _, bad := range []string{`{"disabledSkills":null}`, `{"disabledSkills":[],"disabledSkills":[]}`, `{"disabledSkills":["private-value!" ]}`} {
		writeFile(t, local, bad)
		r := runSync(t, 0, args...)
		if len(r.Completed) != 0 || strings.Contains(strings.Join(r.Warnings, " "), "private-value") || !mentions(r.Warnings, "plain", "disabledSkills") {
			t.Fatal(r)
		}
	}
	writeFile(t, local, `{"disabledSkills":["local"]}`)
	writeFile(t, worker, "---\nname: worker\ndescription: Check\ntools: Read\n---\nRestricted\n")
	claudeAgent(t, base, "worker-custom", "Different")
	runSync(t, 3, args...)
	if readFile(t, out) != before {
		t.Fatal("partial inventory reassigned the old alias")
	}
}

func TestSyncOfflineImportAndOrigin(t *testing.T) {
	for _, source := range []string{"kiro", "droid"} {
		t.Run(source, func(t *testing.T) {
			base := syntheticHome(t)
			root, into := filepath.Join(base, ".kiro"), "claude-code"
			if source == "droid" {
				root, into = filepath.Join(base, ".factory"), "omp"
				writeFile(t, filepath.Join(root, "droids/sample.md"), "---\nname: sample\ndescription: Test\n---\nPrompt\n")
				writeFile(t, ompAgentPath(base, "own"), "---\nname: own\ndescription: Mine\n---\nOwn\n")
			} else {
				writeFile(t, filepath.Join(root, "agents/sample.json"), `{"name":"sample","description":"Test","prompt":"Prompt"}`)
				claudeAgent(t, base, "own", "Own")
			}
			writeFile(t, filepath.Join(root, "skills/simple/SKILL.md"), "---\nname: simple\ndescription: Test\n---\nBody\n")
			writeFile(t, filepath.Join(root, "skills/grant/SKILL.md"), "---\nname: grant\ndescription: Test\nallowed-tools: Bash\n---\nHidden\n")
			setSource(t, into)
			args := []string{"--import-from", source}
			r := runSync(t, 0, with(args, "--dry-run")...)
			if len(r.Operations) != 2 || !mentions(r.Warnings, "grant", "withheld") {
				t.Fatal(r)
			}
			r = runSync(t, 0, args...)
			if len(r.Completed) != 2 || len(runSync(t, 0, args...).Completed) != 0 {
				t.Fatal(r)
			}
			back := runSync(t, 0, "--target", source, "--dry-run")
			for _, op := range back.Operations {
				if strings.Contains(op.Destination, "sample") || filepath.Base(op.Destination) == "simple" {
					t.Fatal("import bounced", op)
				}
			}
			for _, path := range r.Completed {
				if filepath.Ext(path) == ".md" {
					writeFile(t, path, readFile(t, path)+"User edit\n")
					runSync(t, 3, args...)
					if !strings.Contains(readFile(t, path), "User edit") {
						t.Fatal("edited import overwritten")
					}
				}
			}
		})
	}
}

func TestWatchDroidLedgerOnly(t *testing.T) {
	base := syntheticHome(t)
	root := filepath.Join(base, ".factory")
	settings := filepath.Join(root, "settings.json")
	writeFile(t, settings, `{"disabledSkills":["example"]}`)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, done := make(watchOutput, 16), make(chan error, 1)
	go func() {
		done <- runWatch(ctx, filepath.Join(base, "state"), syncFlags{source: "opencode", targets: targetNames{"droid"}, workers: 1, machine: true}, output)
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	next := func(disabled bool) {
		t.Helper()
		select {
		case data := <-output:
			var report syncer.Report
			if json.Unmarshal(data, &report) != nil || report.Exit != 0 || mentions(report.Warnings, "example", "withheld") != disabled {
				t.Fatal(string(data))
			}
		case err := <-done:
			done <- nil
			t.Fatal(err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	next(true)
	if err := os.Remove(settings); err != nil {
		t.Fatal(err)
	}
	next(false)
	readFile(t, filepath.Join(root, "skills/example/SKILL.md"))
	writeFile(t, settings+".tmp", `{"disabledSkills":["example"]}`)
	if err := os.Rename(settings+".tmp", settings); err != nil {
		t.Fatal(err)
	}
	next(true)
}

func TestSyncDroidNoLinkedOverrides(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires symlink support")
	}
	base := syntheticHome(t)
	root := filepath.Join(base, ".factory")
	writeFile(t, filepath.Join(root, "user"), `{}`)
	settings := filepath.Join(root, "settings.json")
	if err := os.Symlink("user", settings); err != nil {
		t.Fatal(err)
	}
	args := []string{"--source", "opencode", "--target", "droid"}
	r := runSync(t, 0, args...)
	if len(r.Completed) != 1 || r.Completed[0] != filepath.Join(root, "droids/review.md") || !mentions(r.Warnings, "example", "disabledSkills") {
		t.Fatal(r)
	}
}

func TestSyncDroidRejectsLinkedSkill(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires symlink support")
	}
	base := syntheticHome(t)
	root := filepath.Join(base, ".factory")
	if err := os.MkdirAll(filepath.Join(root, "skills"), 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "skills/example")
	if err := os.Symlink(filepath.Join(base, ".config/opencode/skills/example"), link); err != nil {
		t.Fatal(err)
	}
	runSync(t, 3, "--source", "opencode", "--target", "droid")
	if _, err := os.Readlink(link); err != nil {
		t.Fatal(err)
	}
}
