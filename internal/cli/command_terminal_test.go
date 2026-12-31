package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"harness-sync/internal/mdsource"
	"harness-sync/internal/opencode"
)

func TestCommandHeadingsSeparateDetails(t *testing.T) {
	for _, tc := range []struct {
		render func(*output)
		plain  string
		color  string
		mono   string
	}{
		{
			func(o *output) { o.usage("Usage: hs watch [options]\nMonitor edits.") },
			"Usage: hs watch [options]\nMonitor edits.\n",
			"\n\x1b[1;7m Usage \x1b[0m\n\n  hs watch [options]\nMonitor edits.\n",
			"\nUsage\n=====\n  hs watch [options]\nMonitor edits.\n",
		},
		{
			func(o *output) { o.confirmationHeading("codex", 1, 2) },
			"Source: Codex (1 portable skill, 2 agents)\n",
			"\n\x1b[1;7m SOURCE: CODEX \x1b[0m\n\x1b[36m1 portable skill, 2 agents\x1b[0m\n",
			"\nSOURCE: CODEX\n=============\n1 portable skill, 2 agents\n",
		},
		{
			func(o *output) {
				r := preview{Source: "codex", Root: "root", Portability: &opencode.Portability{}}
				o.inventoryHeading(r, mdsource.Inventory{})
			},
			"Codex inventory\n  root\n  0 skills, 0 portable  ·  0 agents\n",
			"\n\x1b[1;7m CODEX INVENTORY \x1b[0m\n\x1b[36m0 skills, 0 portable  ·  0 agents\x1b[0m\n  root\n",
			"\nCODEX INVENTORY\n===============\n0 skills, 0 portable  ·  0 agents\n  root\n",
		},
	} {
		for i, want := range []string{tc.plain, tc.color, tc.mono} {
			o := &output{width: 80, tty: i != 0, rich: i != 0, color: i == 1}
			tc.render(o)
			if got := o.String(); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}
	}
}

func TestRenderedAgentTerminalKeepsDefinitionsLiteral(t *testing.T) {
	line := "    **do not style** [link](https://example.test/)  "
	agent := opencode.RenderedAgent{
		Name:    "review\x1b[2J\nname",
		Content: "```go\n" + line + "\n```\n\x1b]52;c;payload\a\u202eend",
	}
	for _, rich := range []bool{false, true} {
		o := &output{width: 24, tty: true, rich: rich}
		o.agentDefinition(agent)
		got := o.String()
		if strings.ContainsAny(got, "\x1b\a\u202e") || strings.Contains(got, "\nname") || !strings.Contains(got, "payload") {
			t.Fatalf("unsafe or dropped text (rich=%t): %q", rich, got)
		}
		if !strings.Contains(got, "```go\n"+line+"\n```\n") || strings.HasSuffix(got, "end\n") != rich {
			t.Fatalf("rewritten definition or missing separator (rich=%t): %q", rich, got)
		}
	}
}

func TestRenderedAgentPipePreservesBytes(t *testing.T) {
	syntheticHome(t)
	t.Setenv("COLUMNS", "24")
	agent := opencode.RenderedAgent{
		Name:     "review",
		Content:  "# Heading\n  a\tb\r\n" + strings.Repeat("long", 30) + "\x1b[2J\n",
		Warnings: []string{"**not markup**\u202e"},
	}
	var out bytes.Buffer
	if err := printRenderedAgents(&out, "codex", []opencode.RenderedAgent{agent}); err != nil {
		t.Fatal(err)
	}
	want := "Illustrative codex agent renderings (native recognition not verified):\n--- review ---\n" + agent.Content + "Warning: review: **not markup**\u202e\n"
	if out.String() != want {
		t.Fatalf("redirected bytes: %q", out.String())
	}
}

type failedDefinitionWriter struct{ failed bool }

func (w *failedDefinitionWriter) Write(p []byte) (int, error) {
	if w.failed {
		return 0, errors.New("continued after a failed write")
	}
	if bytes.Contains(p, []byte("--- review ---")) {
		w.failed = true
		return 0, io.ErrClosedPipe
	}
	return len(p), nil
}

func TestRenderedAgentStopsOnWriteFailure(t *testing.T) {
	syntheticHome(t)
	agents := []opencode.RenderedAgent{{Name: "review", Content: "body\n", Warnings: []string{"note"}}, {Name: "next"}}
	if err := printRenderedAgents(&failedDefinitionWriter{}, "codex", agents); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("definition write error: %v", err)
	}
}

func TestSkillReportKeepsUntrustedFieldsOutOfFormatting(t *testing.T) {
	syntheticHome(t)
	item := skillItem{Target: "codex", Path: "skills/\x1b[2Jhidden", Status: "modified", Reason: "**local**\n\u202econtent preserved"}
	result := skillResult{Command: "update", Version: "dev", Items: []skillItem{item}}
	o := &output{width: 80, tty: true, rich: true}
	o.skillReport(result, "No changes applied")
	got := o.String()
	if strings.ContainsAny(got, "\x1b\u202e") || !strings.Contains(got, "**local**") || !strings.Contains(got, "hidden") || !strings.Contains(got, "modified") {
		t.Fatalf("unsafe or missing report detail: %q", got)
	}
	var out, stderr bytes.Buffer
	var report skillResult
	if code := emitSkillResult(result, "No changes applied", true, &out, &stderr); code != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &report) != nil || len(report.Items) != 1 || report.Items[0] != item {
		t.Fatalf("machine values changed: exit %d, stdout=%q stderr=%q", code, out.String(), stderr.String())
	}
}
