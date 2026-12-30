//go:build darwin || linux

package cli

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/agentname"
	"harness-sync/internal/plan"
	"harness-sync/internal/syncer"
)

// The older Python tool linked an agent under a name that Codex and Pi, but
// not Claude Code, keep for themselves.
func TestSyncReplacesPythonLinkUnderNativeName(t *testing.T) {
	for _, name := range []string{"complete", "managed", "linked", "broken operating skill"} {
		t.Run(name, func(t *testing.T) { replacesPythonLink(t, name) })
	}
}

// pythonWorker links a `worker` agent as the Python tool did. present lists
// the agents in the three harnesses.
func pythonWorker(t *testing.T) (base, src, home string, present func() []string) {
	t.Helper()
	base = syntheticHome(t)
	src, home = pythonFixture(t)
	for name, dir := range map[string]string{"HOME": ".", "CLAUDE_CONFIG_DIR": ".claude", "CODEX_HOME": ".codex", "PI_CODING_AGENT_DIR": ".pi/agent"} {
		t.Setenv(name, filepath.Join(home, dir))
	}
	rename := func(text string) string { return strings.ReplaceAll(text, "example-agent", "worker") }
	record := filepath.Join(src, ".harness-sync", "manifest.json")
	manifest := readFile(t, record)
	links := map[string]string{"claude": ".claude/agents/example-agent.md", "codex": ".codex/agents/example-agent.toml", "pi": ".pi/agent/agents/example-agent.md"}
	for harness, link := range links {
		generated := filepath.Join(src, ".harness-sync", "generated", harness, "agents", filepath.Base(link))
		old := readFile(t, generated)
		writeFile(t, rename(generated), rename(old))
		hash := func(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }
		manifest = strings.ReplaceAll(manifest, hash(old), hash(rename(old)))
		for _, path := range []string{generated, filepath.Join(home, link)} {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(rename(generated), filepath.Join(home, rename(link))); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, record, rename(manifest))
	agent := filepath.Join(src, "agents", "example-agent.md")
	if err := os.Rename(agent, rename(agent)); err != nil {
		t.Fatal(err)
	}
	present = func() []string {
		var found []string
		for _, dir := range []string{".claude/agents", ".codex/agents", ".pi/agent/agents"} {
			entries, err := os.ReadDir(filepath.Join(home, dir))
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				found = append(found, dir+"/"+entry.Name())
			}
		}
		return found
	}
	return base, src, home, present
}

func replacesPythonLink(t *testing.T, source string) {
	base, src, _, present := pythonWorker(t)
	before := []string{".claude/agents/worker.md", ".codex/agents/worker.toml", ".pi/agent/agents/worker.md"}
	after := []string{".claude/agents/worker.md", ".codex/agents/worker-custom.toml", ".pi/agent/agents/worker-custom.md"}
	args := []string{"--source", "opencode", "--source-root", src, "--target", "claude-code", "--target", "pi", "--target", "codex", "--prepare-pi-agents"}
	if source == "managed" { // hs wrote a copy into the source
		writeFile(t, filepath.Join(base, "other", "skills", "report", "SKILL.md"), "---\nname: report\ndescription: x\n---\nBody\n")
		runSync(t, 0, "--source", "claude-code", "--source-root", filepath.Join(base, "other"), "--target-root-for", "opencode="+src)
		args = append(args, "--switch-source")
	}
	if source == "broken operating skill" { // hs installed it, so no inventory reads it
		path := filepath.Join(src, "skills", "harness-sync")
		writeFile(t, filepath.Join(path, "SKILL.md"), "no metadata\n")
		data, err := json.Marshal(syncer.BundleRegistry{Version: 1, Entries: []syncer.BundleRegistration{{Path: path, Root: filepath.Dir(path), RootIdentity: "x", Identity: "x", Digest: "x", Bundle: "x", Consumers: []string{"opencode"}}}})
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, statePath(t, "skill-registrations.json"), string(data))
	}
	if source == "linked" {
		if err := os.Symlink(src, filepath.Join(src, "skills", "zed")); err != nil {
			t.Fatal(err)
		}
	}
	if got := runSync(t, 0, append(args, "--dry-run")...); got.Status != "planned" || !slices.Equal(present(), before) {
		t.Fatalf("%v %+v", present(), got)
	}
	runSync(t, 0, args...)
	if got := present(); !slices.Equal(got, after) {
		t.Fatal(got)
	}
	if got := runSync(t, 0, args...); got.Status != "clean" {
		t.Fatalf("%+v", got)
	}
	runText(t, 0, "rollback", "--yes")
	if got := present(); !slices.Equal(got, before) {
		t.Fatal(got)
	}
	runSync(t, 0, args...)
	if got := present(); !slices.Equal(got, after) {
		t.Fatal(got)
	}
	readFile(t, filepath.Join(src, ".harness-sync", "generated", "pi", "agents", "worker.md"))
}

// A source that leaves something out still replaces the old files of the items
// that it does have, and keeps every other one.
func TestSyncReplacesOldNamesFromAnIncompleteSource(t *testing.T) {
	for _, reason := range []string{"linked", "issue"} {
		t.Run(reason, func(t *testing.T) {
			base := syntheticHome(t)
			root := filepath.Join(base, ".config", "opencode")
			present := func() map[string]bool {
				found := map[string]bool{}
				for _, name := range []string{"agents/explore.md", "agents/explore-custom.md", "agents/gone.md", "skills/report", "skills/report-custom", "skills/lost"} {
					if _, err := os.Lstat(filepath.Join(root, name)); err == nil {
						found[name] = true
					}
				}
				return found
			}
			claudeAgent(t, base, "explore", "Body")
			claudeSkill(t, base, "report", "Body")
			gone, lost := claudeAgent(t, base, "gone", "Body"), claudeSkill(t, base, "lost", "Body")
			args := []string{"--source", "claude-code", "--target", "opencode"}
			nameTable = agentname.Table{} // as in versions that did not know OpenCode's own names
			t.Cleanup(func() { nameTable = nil })
			runSync(t, 0, args...)
			nameTable = nil
			// Agent names do not come from that table, so give this file its old name here.
			if err := os.Rename(filepath.Join(root, "agents", "explore-custom.md"), filepath.Join(root, "agents", "explore.md")); err != nil {
				t.Fatal(err)
			}
			replaceIn(t, syncStatePath(t), "explore-custom.md", "explore.md")
			before := map[string]bool{"agents/explore.md": true, "agents/gone.md": true, "skills/report": true, "skills/lost": true}
			after := map[string]bool{"agents/explore-custom.md": true, "agents/gone.md": true, "skills/report-custom": true, "skills/lost": true}
			for _, path := range []string{gone, lost} {
				if err := os.RemoveAll(path); err != nil {
					t.Fatal(err)
				}
			}
			if reason == "issue" {
				writeFile(t, filepath.Join(base, ".claude", "agents", "bad.md"), "no metadata\n")
			} else if err := os.Symlink(t.TempDir(), filepath.Join(base, ".claude", "skills", "zed")); err != nil {
				t.Fatal(err)
			}
			if got := runSync(t, 3, append(args, "--prune")...); !strings.Contains(strings.Join(got.Errors, " "), "cannot prune with skipped source definitions") {
				t.Fatalf("%+v", got)
			}
			if got := runSync(t, 0, append(args, "--dry-run")...); len(got.Operations) != 4 || !maps.Equal(present(), before) {
				t.Fatalf("%v %+v", present(), got)
			}
			runSync(t, 0, args...)
			if got := present(); !maps.Equal(got, after) {
				t.Fatal(got)
			}
			if got := runSync(t, 0, args...); len(got.Operations) != 0 {
				t.Fatalf("%+v", got)
			}
			runText(t, 0, "rollback", "--yes")
			if got := present(); !maps.Equal(got, before) {
				t.Fatal(got)
			}
		})
	}
}

// keepsLink syncs with a link that hs cannot verify, and expects the same
// warning, or none, from the preview, the sync and every later run.
func keepsLink(t *testing.T, code int, path, warning string, args []string) {
	t.Helper()
	link, err := os.Readlink(path)
	if err != nil {
		t.Fatal(err)
	}
	drift := 3 // --status before the sync
	for i, more := range [][]string{{"--dry-run"}, {"--status"}, nil, nil, {"--status"}} {
		want := code
		if len(more) > 0 && more[0] == "--status" {
			want = max(code, drift)
			drift = 0
		}
		r := runSync(t, want, append(slices.Clone(args), more...)...)
		var got []string
		for _, text := range r.Warnings {
			if strings.Contains(text, path) {
				got = append(got, text)
			}
		}
		if warning == "" && len(got) != 0 || warning != "" && (len(got) != 1 || got[0] != warning) {
			t.Fatalf("run %d: %q", i, got)
		}
		touched := slices.ContainsFunc(r.Operations, func(op plan.Intent) bool { return op.Destination == path })
		if now, err := os.Readlink(path); err != nil || now != link || touched || len(r.Stale)+len(r.Kept) != 0 {
			t.Fatalf("run %d: %s %v %+v", i, now, err, r)
		}
	}
	if code == 0 && strings.Contains(readFile(t, syncStatePath(t)), `"`+path+`"`) {
		t.Fatal("the link was claimed")
	}
}

func TestSyncKeepsUnverifiedPythonLink(t *testing.T) {
	for name, spoil := range map[string]func(src, path string) error{
		"changed generated file beside a linked skill": func(src, _ string) error {
			err := os.Symlink(src, filepath.Join(src, "skills", "zed"))
			return errors.Join(err, os.WriteFile(filepath.Join(src, ".harness-sync/generated/codex/agents/worker.toml"), []byte("mine"), 0600))
		},
		"changed generated file": func(src, _ string) error {
			return os.WriteFile(filepath.Join(src, ".harness-sync/generated/codex/agents/worker.toml"), []byte("mine"), 0600)
		},
		"no manifest": func(src, _ string) error { return os.Remove(filepath.Join(src, ".harness-sync/manifest.json")) },
		"another generated file": func(src, path string) error {
			if err := os.Remove(path); err != nil {
				return err
			}
			return os.Symlink(filepath.Join(src, ".harness-sync/generated/pi/agents/worker.md"), path)
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, src, home, _ := pythonWorker(t)
			path := filepath.Join(home, ".codex", "agents", "worker.toml")
			if err := spoil(src, path); err != nil {
				t.Fatal(err)
			}
			if name == "another generated file" { // the migration names it in its own way
				r := runSync(t, 0, "--source", "opencode", "--source-root", src, "--target", "codex", "--migrate-python", "--dry-run")
				if text := strings.Join(r.Warnings, "\n"); strings.Count(text, path) != 1 || !strings.Contains(text, "Python conflict: "+path) {
					t.Fatal(text)
				}
			}
			keepsLink(t, 0, path, "codex: "+path+" is a link that hs cannot verify, so hs keeps it. It can hide the `worker` that codex includes. The new name for your version is worker-custom.toml. Once hs has written it, remove the link if you no longer need it.",
				[]string{"--source", "opencode", "--source-root", src, "--target", "codex"})
			readFile(t, filepath.Join(home, ".codex", "agents", "worker-custom.toml"))
		})
	}
}

func TestSyncKeepsHandMadeSkillLink(t *testing.T) {
	const hides = " It can hide the `run` that claude-code includes."
	for name, test := range map[string]struct {
		skill, link, hides string
		warns, blocked     bool
	}{
		"into the source":            {skill: "run", link: "SOURCE/skills/run", hides: hides, warns: true},
		"relative":                   {skill: "run", link: "../../.config/opencode/skills/run", hides: hides, warns: true},
		"blocked":                    {skill: "run", link: "SOURCE/skills/run", hides: hides, warns: true, blocked: true},
		"reserved name":              {skill: "ship", link: "SOURCE/skills/ship", warns: true},
		"elsewhere":                  {skill: "run", link: "SOURCE-old/skills/run"},
		"relative elsewhere":         {skill: "run", link: "../run"},
		"linked folder":              {skill: "run", link: "DOTS/skills/run", hides: hides, warns: true},
		"linked folder, dangling":    {skill: "run", link: "DOTS/skills/gone/run", hides: hides, warns: true},
		"linked folder, out of it":   {skill: "run", link: "DOTS/../other"},
		"linked folder to elsewhere": {skill: "run", link: "OTHER/skills/run"},
		"system alias":               {skill: "run", link: "REAL/skills/run", hides: hides, warns: true},
	} {
		t.Run(name, func(t *testing.T) {
			base := syntheticHome(t)
			source := filepath.Join(base, ".config", "opencode")
			writeFile(t, filepath.Join(source, "skills", test.skill, "SKILL.md"), "---\nname: "+test.skill+"\ndescription: x\n---\nBody\n")
			path := filepath.Join(base, ".claude", "skills", test.skill)
			code := 0
			if test.blocked {
				writeFile(t, filepath.Join(path+"-custom", "SKILL.md"), "mine")
				code = 3
			}
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			// DOTS and OTHER are links to the source and to another folder. REAL
			// has no system alias, such as /var on macOS.
			dots, other := filepath.Join(base, "links", "dots"), filepath.Join(base, "links", "other")
			writeFile(t, filepath.Join(base, "elsewhere", "skills", "run", "SKILL.md"), "mine")
			writeFile(t, filepath.Join(base, "links", "readme"), "")
			resolved, err := filepath.EvalSymlinks(source)
			if err := errors.Join(err, os.Symlink(source, dots), os.Symlink(filepath.Join(base, "elsewhere"), other)); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(strings.NewReplacer("SOURCE", source, "DOTS", dots, "OTHER", other, "REAL", resolved).Replace(test.link), path); err != nil {
				t.Fatal(err)
			}
			warning := ""
			if test.warns {
				warning = "claude-code: " + path + " is a link that hs cannot verify, so hs keeps it." + test.hides + " The new name for your version is " + test.skill + "-custom. Once hs has written it, remove the link if you no longer need it."
			}
			keepsLink(t, code, path, warning, []string{"--source", "opencode", "--target", "claude-code"})
		})
	}
}
