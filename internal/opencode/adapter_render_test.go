package opencode

import (
	"strings"
	"testing"
)

func TestAdapterRenderingBaseline(t *testing.T) {
	doc := document{name: "caller", metadata: map[string]any{"description": "Caller", "mode": "subagent", "tools": map[string]any{"bash": false, "edit": false}, "delegates": []any{"delegate"}}, body: "Delegate to @agent::delegate.\n"}
	body := "Delegate to the `delegate` agent.\n\n## Delegation guidance\n\n"
	guidance := "Canonical OpenCode delegation relationships are retained as guidance for this %s adapter; automatic OpenCode delegation is not carried over. Relevant target agents: `delegate`.\n"
	claude := "---\nname: caller\ndescription: \"Caller\"\ntools: Read, Grep, Glob, Write\n---\n\n<!-- harness-sync:managed version=2 target=claude source=agents/caller.md -->\n\n" + body + strings.Replace(guidance, "%s", "Claude", 1)
	pi := "---\nname: caller\ndescription: \"Caller\"\ntools: read, grep, find, ls, write, subagent\nsystemPromptMode: replace\ninheritProjectContext: true\ninheritSkills: true\nmaxSubagentDepth: 1\n---\n\n<!-- harness-sync:managed version=2 target=pi source=agents/caller.md -->\n\n" + body + "Pi core does not provide native subagents. With the installed `pi-subagents` extension, use its `subagent` tool when delegating to these named targets: `delegate`.\n"
	codex := "# harness-sync:managed version=2 target=codex source=agents/caller.md\nname = \"caller\"\ndescription = \"Caller\"\ndeveloper_instructions = \"Delegate to the `delegate` agent.\\n\\n## Delegation guidance\\n\\nCanonical OpenCode delegation relationships are retained as guidance for this codex adapter; automatic OpenCode delegation is not carried over. Relevant target agents: `delegate`.\\n\\n## OpenCode compatibility context\\nCodex custom roles use developer_instructions for prompt context. OpenCode mode, tool permissions, and delegation metadata are represented here as guidance rather than unsupported Codex TOML fields.\\nSource OpenCode mode: `subagent`.\\nNormalized OpenCode tool intent (advisory): enabled: read, grep, find, ls, write; disabled: bash, edit, webfetch, websearch.\\n\"\n"
	for target, want := range map[string]string{"claude": claude, "pi": pi, "codex": codex} {
		got, err := renderAdapter(doc, []string{"caller", "delegate"}, target)
		if err != nil || got != want {
			t.Errorf("%s error %v\ngot:\n%s\nwant:\n%s", target, err, got, want)
		}
	}
}

func TestAdapterReferenceBoundariesAndValidation(t *testing.T) {
	body := "Use @agent::delegate and @delegate in prose.\nInline `@agent::missing @delegate` stays.\n```text\n@agent::missing @delegate\n```\n"
	doc := document{name: "caller", metadata: map[string]any{"description": "Caller", "dependsOn": []any{"dependency"}}, body: body}
	got, err := renderAdapter(doc, []string{"caller", "delegate", "dependency"}, "claude")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"the `delegate` agent", "`@agent::missing @delegate`", "@agent::missing @delegate\n```"} {
		if !strings.Contains(got, part) {
			t.Fatalf("missing %q: %s", part, got)
		}
	}
	if strings.Contains(got, "Relevant target agents: `dependency`") {
		t.Fatal("dependency became delegation")
	}
	doc.body = "@agent::missing"
	if _, err := renderAdapter(doc, []string{"caller"}, "claude"); err == nil {
		t.Fatal("unknown reference accepted")
	}
	doc.body = "body"
	doc.metadata["delegates"] = []any{"missing"}
	if _, err := renderAdapter(doc, []string{"caller"}, "pi"); err == nil {
		t.Fatal("unknown relationship accepted")
	}
	if _, err := renderAdapter(doc, []string{"caller"}, "unknown"); err == nil {
		t.Fatal("unknown target accepted")
	}
}
