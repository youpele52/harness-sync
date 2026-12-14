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

func TestClaudeSourceInventoryAndNoFallback(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "state")
	source := filepath.Join(root, "claude")
	for _, dir := range []string{stateDir, filepath.Join(source, "skills", "example"), filepath.Join(source, "agents")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		filepath.Join(stateDir, "preference.json"):             `{"version":1,"source":"claude-code"}`,
		filepath.Join(source, "skills", "example", "SKILL.md"): "---\nname: example\ndescription: Example\n---\nBody\n",
		filepath.Join(source, "agents", "review.md"):           "---\nname: review\ndescription: Reviewer\n---\nBody\n",
	} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, root)
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--state-dir", stateDir, "--source-root", source, "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var result preview
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Source != "claude-code" || result.Scope != "claude-code-source-inventory" || result.Claude == nil || result.Claude.PromotionEligible || len(result.Claude.Skills) != 1 || len(result.Claude.Agents) != 1 || len(result.Claude.Warnings) == 0 {
		t.Fatalf("report: %+v", result)
	}
	out.Reset()
	stderr.Reset()
	if code := Run(append(args, "--render-target", "opencode"), &out, &stderr); code != 0 {
		t.Fatalf("OpenCode render exit %d: %s %s", code, &out, &stderr)
	}
	var rendered preview
	if err := json.Unmarshal(out.Bytes(), &rendered); err != nil || rendered.RenderTarget != "opencode" || len(rendered.RenderedAgents) != 1 || !strings.Contains(rendered.RenderedAgents[0].Content, "mode: subagent") {
		t.Fatalf("render: %+v: %v", rendered, err)
	}
	out.Reset()
	stderr.Reset()
	if code := Run(append(args, "--render-target", "codex"), &out, &stderr); code != 0 {
		t.Fatalf("render exit %d: %s %s", code, &out, &stderr)
	}
	if err := json.Unmarshal(out.Bytes(), &rendered); err != nil || rendered.RenderTarget != "codex" || len(rendered.RenderedAgents) != 1 || !strings.Contains(rendered.RenderedAgents[0].Content, "developer_instructions = ") || !strings.Contains(strings.Join(rendered.RenderedAgents[0].Warnings, " "), "target defaults may differ") {
		t.Fatalf("Codex illustration %+v: %v", rendered, err)
	}
	out.Reset()
	stderr.Reset()
	if code := Run(append(args, "--render-target", "claude"), &out, &stderr); code != 3 || !strings.Contains(out.String(), "source cannot target itself") {
		t.Fatalf("self-target exit %d: %s %s", code, &out, &stderr)
	}
	if after := snapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("fixture changed: %v", after)
	}
}
