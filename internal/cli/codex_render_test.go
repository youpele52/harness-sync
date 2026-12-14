package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCodexSourceRendersOpenCodeWithoutWriting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	config := filepath.Join(home, "codex")
	if err := os.MkdirAll(filepath.Join(config, "agents"), 0700); err != nil {
		t.Fatal(err)
	}
	body := "name = \"review\"\ndescription = \"Review\"\ndeveloper_instructions = \"\"\"\nInspect code\nwith care\n\"\"\"\nmodel = \"custom\"\n"
	if err := os.WriteFile(filepath.Join(config, "agents", "review.toml"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, home)
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source", "codex", "--source-root", config, "--state-dir", filepath.Join(home, "state"), "--render-target", "opencode", "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.CodexSource == nil || report.CodexSource.PromotionEligible || len(report.RenderedAgents) != 1 || !strings.Contains(report.RenderedAgents[0].Content, "mode: subagent") || !strings.Contains(report.RenderedAgents[0].Content, "Inspect code\nwith care") || !strings.Contains(strings.Join(report.RenderedAgents[0].Warnings, " "), "model") {
		t.Fatalf("report: %+v", report)
	}
	out.Reset()
	stderr.Reset()
	args[len(args)-2] = "cursor"
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("Cursor render exit %d: %s %s", code, &out, &stderr)
	}
	report = preview{}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.RenderTarget != "cursor" || len(report.RenderedAgents) != 1 || !strings.Contains(strings.Join(report.RenderedAgents[0].Warnings, " "), "target defaults may differ") {
		t.Fatalf("Cursor illustration %+v: %v", report, err)
	}
	if after := snapshot(t, home); !reflect.DeepEqual(before, after) {
		t.Fatalf("fixture changed: %v", after)
	}
}
