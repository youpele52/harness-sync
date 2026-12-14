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

func TestPiIllustrationSkipsUnverifiedAgentsAndKeepsSkills(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	piRoot := filepath.Join(root, "pi")
	for _, dir := range []string{filepath.Join(source, "skills", "example"), filepath.Join(source, "agents"), piRoot} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range map[string]string{
		filepath.Join(source, "opencode.json"):                 `{}`,
		filepath.Join(source, "skills", "example", "SKILL.md"): "---\ndescription: Example skill\n---\nBody\n",
		filepath.Join(source, "agents", "example.md"):          "---\ndescription: Example agent\n---\nBody\n",
		filepath.Join(piRoot, "settings.json"):                 `{"packages":["npm:pi-subagents@0.65.0"],"other":true}`,
	} {
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, root)
	args := []string{"--dry-run", "--source-root", source, "--state-dir", filepath.Join(root, "state"), "--preview-pi", "--pi-root", piRoot, "--report"}
	for _, prepare := range []bool{false, true} {
		var out, stderr bytes.Buffer
		invocation := append([]string{}, args...)
		if prepare {
			invocation = append(invocation, "--prepare-pi-agents")
		}
		if code := Run(invocation, &out, &stderr); code != 0 {
			t.Fatalf("exit %d: %s %s", code, &out, &stderr)
		}
		var report preview
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		if report.PiPreview == nil {
			t.Fatal("missing Pi illustration")
		}
		p := report.PiPreview
		want := "skipped"
		if prepare {
			want = "prepare_unverified"
		}
		if p.Agents.Status != want || len(p.PortableSkills) != 1 || p.PortableSkills[0] != "example" || p.Agents.Destination != filepath.Join(piRoot, "agents") || !strings.Contains(p.Warning, "Not an ownership-aware plan") {
			t.Fatalf("preview: %+v", p)
		}
		if p.Settings.Action != "insert" || p.Settings.After != filepath.Join(source, "skills") || !reflect.DeepEqual(p.Settings.UntouchedFields, []string{"other", "packages"}) || !strings.Contains(p.Settings.Reason, "no ownership records were inspected") {
			t.Fatalf("settings illustration: %+v", p.Settings)
		}
		if !strings.Contains(p.Agents.Reason, "extension not verified") {
			t.Fatal(p.Agents.Reason)
		}
		if guidance := strings.Join(p.Agents.SetupGuidance, " "); !strings.Contains(guidance, "pi-subagents") || !strings.Contains(guidance, "separately opt-in") {
			t.Fatalf("guidance %q", guidance)
		}
	}
	var human, humanErr bytes.Buffer
	if code := Run(args[:len(args)-1], &human, &humanErr); code != 0 || !strings.Contains(human.String(), "Pi setup guidance:") || !strings.Contains(human.String(), "separately opt-in") {
		t.Fatalf("human guidance exit %d: %s %s", code, &human, &humanErr)
	}
	if after := snapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("fixture changed: %v", after)
	}
}

func TestPiIllustrationRequiresExplicitContext(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := Run([]string{"--dry-run", "--prepare-pi-agents"}, &out, &stderr); code != 2 {
		t.Fatalf("exit %d", code)
	}
}
