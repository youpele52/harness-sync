//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// Exercise the report contract only. This does not claim that a native
// harness recognizes a rendered file, or that a user-scope write is safe.
func TestAllRestrictedInspectionDirections(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", base)
	harnesses := []string{"opencode", "claude-code", "codex", "pi", "grok", "antigravity", "muse", "copilot", "devin-local", "omp"}
	mkdir := func(dir string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, content string) {
		t.Helper()
		mkdir(filepath.Dir(name))
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(base, "empty")
	shared := filepath.Join(base, "destination-skills")
	mkdir(filepath.Join(target, "agents"))
	mkdir(shared)
	for _, name := range harnesses {
		source := filepath.Join(base, name)
		skills := filepath.Join(source, "skills")
		if name == "codex" {
			skills = filepath.Join(base, ".agents/skills")
			write(filepath.Join(source, "agents/review.toml"), "name='review'\ndescription='Review'\ndeveloper_instructions='Prompt'\n")
		} else {
			write(filepath.Join(source, "agents/review.md"), "---\nname: review\ndescription: Review\n---\nPrompt\n")
		}
		write(filepath.Join(skills, "example/SKILL.md"), "---\nname: example\ndescription: Example\n---\nBody\n")
		write(filepath.Join(skills, "example/scripts/example"), "asset")
	}
	write(filepath.Join(base, "opencode/opencode.json"), "{}")
	before := snapshotFilteredFixture(t, base)
	for _, src := range harnesses {
		for _, dst := range harnesses {
			if src == dst {
				continue
			}
			t.Run(src+"-to-"+dst, func(t *testing.T) {
				args := []string{"--dry-run", "--report", "--source", src, "--source-root", filepath.Join(base, src), "--state-dir", filepath.Join(base, "missing"), "--inspect-target", dst, "--target-root", target}
				if dst == "codex" {
					args = append(args, "--target-skills-root", shared)
				}
				var out, stderr bytes.Buffer
				code := Run(args, &out, &stderr)
				var result preview
				if err := json.Unmarshal(out.Bytes(), &result); err != nil || code != 0 {
					t.Fatalf("%d %v %s %s", code, err, out.String(), stderr.String())
				}
				p := result.TargetInspection
				if p == nil || p.Target != dst || p.ReadyForApply || p.SkillSnapshot == nil || p.SkillSnapshot.Entries != 4 || len(p.PublicationBlockers) == 0 || result.Status != "incomplete" {
					t.Fatalf("incomplete safety output: %s", out.String())
				}
				found := map[string]bool{}
				for _, b := range p.PublicationBlockers {
					if b.OS != runtime.GOOS || b.Reason == "" {
						t.Fatal(b)
					}
					found[b.Kind] = true
				}
				if !found["state"] || dst == "pi" && !found["pi_settings"] || dst != "pi" && !found["link"] {
					t.Fatal(found)
				}
				if found["file"] != (src != "pi" && dst != "pi" && !(src == "antigravity" && dst == "grok")) {
					t.Fatal("wrong agent publication blocker", found)
				}
			})
		}
	}
	if !reflect.DeepEqual(before, snapshotFilteredFixture(t, base)) {
		t.Fatal("preview changed fixture")
	}
}
