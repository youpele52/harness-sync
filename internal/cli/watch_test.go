package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"harness-sync/internal/syncer"
)

type watchOutput chan []byte

func (w watchOutput) Write(p []byte) (int, error) { w <- append([]byte(nil), p...); return len(p), nil }

func TestSyncWatchBurst(t *testing.T) {
	for _, dry := range []bool{false, true} {
		name := "apply"
		if dry {
			name = "preview"
		}
		t.Run(name, func(t *testing.T) {
			home := syntheticHome(t)
			dir := filepath.Join(home, "state")
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			output := make(watchOutput, 16)
			done := make(chan error, 1)
			go func() {
				done <- runWatch(ctx, dir, syncFlags{source: "opencode", targets: targetNames{"claude-code"}, workers: 1, machine: true, dry: dry}, output)
			}()
			t.Cleanup(func() {
				cancel()
				if err := <-done; err != nil {
					t.Error(err)
				}
			})
			next := func() {
				t.Helper()
				select {
				case msg := <-output:
					var r syncer.Report
					if json.Unmarshal(msg, &r) != nil || r.Exit != 0 {
						t.Fatal(string(msg))
					}
				case err := <-done:
					done <- nil
					t.Fatalf("watch returned: %v", err)
				case <-ctx.Done():
					t.Fatal("watch timeout")
				}
			}
			next()
			src := filepath.Join(home, ".config/opencode/agents/review.md")
			dest := filepath.Join(home, ".claude/agents/review.md")
			if !dry {
				status, err := syncer.ReadWatchStatus(dir)
				if err != nil || status.Status != "watching" {
					t.Fatal(status, err)
				}
				if duplicate, err := syncer.AcquireWatch(dir); err == nil {
					duplicate.Close()
					t.Fatal("duplicate watcher")
				}
			}
			for _, s := range []string{"first", "second", "final"} {
				if err := os.WriteFile(src, []byte("---\ndescription: Review\nmode: subagent\n---\n"+s+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			next()
			if dry {
				for _, path := range []string{dest, dir} {
					if _, err := os.Stat(path); !os.IsNotExist(err) {
						t.Fatal("preview wrote", path)
					}
				}
			} else {
				data, err := os.ReadFile(dest)
				if err != nil || !strings.Contains(string(data), "final") {
					t.Fatal(err, string(data))
				}
			}
			cancel()
		})
	}
}

func TestWatchPausesOnInvalidSourceAndResumes(t *testing.T) {
	home := syntheticHome(t)
	dir := filepath.Join(home, "state")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	output := make(watchOutput, 16)
	done := make(chan error, 1)
	go func() {
		done <- runWatch(ctx, dir, syncFlags{source: "opencode", targets: targetNames{"claude-code"}, workers: 1, machine: true}, output)
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	next := func(want string) {
		t.Helper()
		select {
		case msg := <-output:
			var r syncer.Report
			if json.Unmarshal(msg, &r) != nil || r.Status != want {
				t.Fatal(string(msg))
			}
		case err := <-done:
			done <- nil
			t.Fatalf("watch returned: %v", err)
		case <-ctx.Done():
			t.Fatal("watch timeout")
		}
	}
	next("synced")
	src := filepath.Join(home, ".config/opencode/agents/review.md")
	dest := filepath.Join(home, ".claude/agents/review.md")
	write := func(text string) {
		if err := os.WriteFile(src, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("---\nmalformed")
	next("paused")
	if data, err := os.ReadFile(dest); err != nil || !strings.Contains(string(data), "Prompt") {
		t.Fatal("invalid input modified destination")
	}
	write("---\ndescription: Review\nmode: subagent\n---\nRepaired\n")
	next("synced")
	if data, err := os.ReadFile(dest); err != nil || !strings.Contains(string(data), "Repaired") {
		t.Fatal("valid edit not applied")
	}
	cancel()
}

func TestWatchUpdatesARenamedSkill(t *testing.T) {
	home := useSkillNames(t)
	claudeSkill(t, home, "plan", "First")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	output := make(watchOutput, 16)
	done := make(chan error, 1)
	go func() {
		done <- runWatch(ctx, filepath.Join(home, "state"), syncFlags{source: "claude-code", targets: targetNames{"cursor"}, workers: 1, machine: true}, output)
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	copied := filepath.Join(home, ".cursor", "skills", "plan-custom", "SKILL.md")
	for _, body := range []string{"First", "Second"} {
		if body != "First" {
			claudeSkill(t, home, "plan", body)
		}
		select {
		case msg := <-output:
			var r syncer.Report
			if json.Unmarshal(msg, &r) != nil || r.Status != "synced" || len(r.SkillRenames) != 1 {
				t.Fatal(string(msg))
			}
		case err := <-done:
			done <- nil
			t.Fatalf("watch returned: %v", err)
		case <-ctx.Done():
			t.Fatal("watch timeout")
		}
		if text := readFile(t, copied); !strings.Contains(text, body) || !strings.Contains(text, "'plan-custom'") {
			t.Fatal(text)
		}
	}
}
