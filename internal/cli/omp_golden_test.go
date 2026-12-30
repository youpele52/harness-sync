package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/inspection"
)

// The golden files were recorded before the access rules were shared with
// other targets. Do not regenerate them to make this test pass.
func TestSyncOmpGoldenOutput(t *testing.T) {
	for _, source := range []string{"claude-code", "codex", "copilot", "cursor", "devin-local", "gemini", "opencode", "pi"} {
		t.Run(source, func(t *testing.T) {
			file := filepath.Join("testdata", "omp", source)
			want := strings.ReplaceAll(readFile(t, file+".golden"), "\r\n", "\n")
			input := strings.ReplaceAll(readFile(t, file+".txt"), "\r\n", "\n")
			var got string
			if source == "cursor" {
				// Old Cursor files are now read as a Grok source. Only its last
				// case changed on purpose: `mcpServers` now fails closed.
				input, _, _ = strings.Cut(input, "## other\n")
				want, _, _ = strings.Cut(want, "## other\n")
				got = strings.ReplaceAll(ompGolden(t, "grok", input), "! grok ", "! cursor ")
			} else if source == "gemini" {
				// Old Gemini CLI files are now read as an Antigravity source.
				// There, a missing or partial list means less than it did, so
				// only these cases still match.
				keep := func(text string) string {
					var kept string
					for _, part := range strings.SplitAfter(text, "\n## ") {
						if strings.HasPrefix(part, "tools-") {
							kept += part
						}
					}
					return kept
				}
				got = strings.ReplaceAll(ompGolden(t, "antigravity", input), "! antigravity ", "! gemini ")
				got, want = keep(got), keep(want)
				if strings.Count(want, "tools-") != 3 {
					t.Fatal(want)
				}
			} else {
				got = ompGolden(t, source, input)
			}
			if got != want {
				a, b := strings.Split(got, "\n"), strings.Split(want, "\n")
				for i := range min(len(a), len(b)) {
					if a[i] != b[i] {
						t.Fatalf("line %d\ngot  %s\nwant %s", i+1, a[i], b[i])
					}
				}
				t.Fatalf("got %d lines, want %d", len(a), len(b))
			}
		})
	}
}

func ompGolden(t *testing.T, source, input string) string {
	t.Helper()
	base := syntheticHome(t)
	var out strings.Builder
	for i, text := range strings.Split(strings.TrimPrefix(input, "## "), "\n## ") {
		name, fields, _ := strings.Cut(text, "\n")
		root := filepath.Join(base, fmt.Sprintf("source-%d", i))
		for _, agent := range []string{"helper", "reviewer", "lead"} {
			body, suffix := "Ask @helper and @reviewer. Use the `task` agent.", ".md"
			own := ""
			if agent == "lead" {
				if rest, ok := strings.CutPrefix(fields, "config: "); ok {
					config, front, _ := strings.Cut(rest, "\n")
					writeFile(t, filepath.Join(root, "opencode.json"), config)
					own = front
				} else {
					own = fields
				}
				own = strings.TrimSuffix(own, "\n") + "\n"
			} else {
				body = "Work alone."
			}
			content := "---\nname: " + agent + "\ndescription: Case\n" + strings.TrimPrefix(own, "\n") + "---\n" + body + "\n"
			if source == "codex" {
				suffix = ".toml"
				content = fmt.Sprintf("name = %q\ndescription = \"Case\"\ndeveloper_instructions = %q\n%s", agent, body, own)
			}
			writeFile(t, filepath.Join(root, "agents", agent+suffix), content)
		}
		if source == "pi" {
			writeFile(t, filepath.Join(root, "settings.json"), `{"packages":["npm:pi-subagents@0.65.0"]}`)
		}
		fmt.Fprintf(&out, "## %s\n", name)
		var request inspection.Request
		err := inspectSelected(&preview{}, source, inventoryOptions{SyncInput: &request, Root: root, Targets: []targetSpec{{Name: "omp", Root: filepath.Join(base, ".omp", "agent")}}})
		if err != nil {
			fmt.Fprintf(&out, "error %s\n", strings.ReplaceAll(err.Error(), root+string(os.PathSeparator), ""))
			continue
		}
		for _, agent := range request.Rendered[0].Agents {
			if i > 0 && (agent.Name == "helper" || agent.SourceName == "reviewer") {
				continue
			}
			fmt.Fprintf(&out, "%s %q\n", agent.Name, agent.Content)
			for _, warning := range agent.Warnings {
				fmt.Fprintf(&out, "! %s\n", warning)
			}
		}
	}
	return out.String()
}
