package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Real filesystem round trips, not native harness activation tests.
func TestSyncEverySourceAndDestination(t *testing.T) {
	harnesses := []string{"opencode", "claude-code", "codex", "pi", "grok", "antigravity", "muse", "copilot", "devin-local", "omp", "droid", "kiro"}
	for _, src := range harnesses {
		t.Run(src, func(t *testing.T) {
			base := syntheticHome(t)
			source := filepath.Join(base, "authored")
			skills := filepath.Join(source, "skills")
			if src == "codex" {
				skills = filepath.Join(base, ".agents/skills")
			}
			write := func(path, value string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(value), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(filepath.Join(skills, "example/SKILL.md"), "---\nname: example\ndescription: Example\n---\nBody\n")
			write(filepath.Join(skills, "example/assets/data"), "example asset")
			if src == "opencode" {
				write(filepath.Join(source, "opencode.json"), "{}")
			}
			if src == "pi" {
				write(filepath.Join(source, "settings.json"), `{"packages":["npm:pi-subagents@0.65.0"]}`)
			}
			if src == "codex" {
				write(filepath.Join(source, "agents/review.toml"), "name='review'\ndescription='Review'\ndeveloper_instructions='Prompt'\n")
			} else if src == "opencode" {
				write(filepath.Join(source, "agents/review.md"), "---\nmode: subagent\ndescription: Review\n---\nPrompt\n")
			} else {
				dir := "agents"
				if src == "droid" {
					dir = "droids"
				}
				write(filepath.Join(source, dir, "review.md"), "---\nname: review\ndescription: Review\n---\nPrompt\n")
			}
			args := []string{"--source", src, "--source-root", source}
			if src != "pi" {
				args = append(args, "--prepare-pi-agents")
			}
			if src != "codex" {
				args = append(args, "--target-skills-root", filepath.Join(base, "custom-shared"))
			}
			for _, dst := range harnesses {
				if dst != src {
					args = append(args, "--target-root-for", dst+"="+filepath.Join(base, "targets", dst))
				}
			}
			want := 2 * (len(harnesses) - 1)
			if src == "antigravity" {
				want -= 3 // Grok, Droid and Kiro cannot verify the implicit MCP limit.
			}
			if src == "droid" {
				want -= len(harnesses) - 3 // Only omp and Antigravity can remove Task and AskUser.
			}
			before := snapshot(t, source)
			d := readDiagnostic(t, 0, append([]string{"diff"}, args...)...)
			if len(d.Operations) != want {
				t.Fatal(d)
			}
			validation := append([]string{"validate"}, args[:4]...)
			for _, dst := range harnesses {
				if dst != src {
					validation = append(validation, "--target", dst)
				}
			}
			readDiagnostic(t, 0, validation...)
			preview := runSync(t, 0, append(args, "--dry-run")...)
			if len(preview.Operations) != want {
				t.Fatal(preview)
			}
			applied := runSync(t, 0, args...)
			if len(applied.Completed) != want {
				t.Fatal(applied)
			}
			for _, dst := range harnesses {
				if src == dst {
					continue
				}
				skills := filepath.Join(base, "targets", dst, "skills")
				if dst == "codex" {
					skills = filepath.Join(base, "custom-shared")
				}
				if readFile(t, filepath.Join(skills, "example/assets/data")) != "example asset" {
					t.Fatalf("%s: wrong asset", dst)
				}
				if src == "droid" || src == "kiro" || dst == "droid" || dst == "kiro" {
					if info, err := os.Lstat(filepath.Join(skills, "example")); err != nil || !info.IsDir() {
						t.Fatalf("%s: expected independent copy: %v", dst, err)
					}
				}
			}
			for _, path := range applied.Completed {
				if _, err := os.Stat(path); err != nil {
					t.Fatal(err)
				}
			}
			if got := runSync(t, 0, append(args, "--status")...); got.Status != "clean" || len(got.Operations) != 0 {
				t.Fatal(got)
			}
			after := snapshot(t, source)
			if len(before) != len(after) {
				t.Fatal("source changed")
			}
			for key, value := range before {
				if after[key] != value {
					t.Fatal("modified", key)
				}
			}
		})
	}
}
