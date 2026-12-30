package opencode

import (
	"strings"
	"testing"

	"harness-sync/internal/agentname"
)

func renderOmp(t *testing.T, files map[string]string, hints agentname.Hints) map[string]RenderedAgent {
	t.Helper()
	if files["opencode.json"] == "" {
		files["opencode.json"] = `{}`
	}
	root := fixture(t, files)
	_, _, rendered, err := InspectFiltered(root, func(string) bool { return true }, []string{"omp"}, nil, map[string]agentname.Hints{"omp": hints})
	if err != nil || len(rendered) != 1 {
		t.Fatalf("%+v %v", rendered, err)
	}
	result := map[string]RenderedAgent{}
	for _, agent := range rendered[0].Agents {
		result[agent.Name] = agent
	}
	return result
}

func TestOmpAccessFromOpenCode(t *testing.T) {
	const (
		all       = "tools: [read, grep, glob, bash, edit, write]\n"
		none      = "tools: []\nmcp: none\n"
		urlNotice = "`read` can also open URLs"
	)
	for _, tc := range []struct{ name, meta, want, warn string }{
		{"no restriction", "", all, ""},
		{"plan example 1", "tools: {write: false, edit: false, bash: true}", "tools: [read, grep, glob, bash]\n", ""},
		{"plan example 3", "permission: {edit: deny, bash: deny}\ntools: {ls: false, write: true, edit: false}", "tools: [read, grep, glob]\n", ""},
		{"tools star", "tools: {'*': false, read: true}", "tools: [read]\nmcp: none\n", urlNotice},
		{"tools star with web", "tools: {'*': false, read: true, webfetch: true}", "tools: [read]\nmcp: none\n", ""},
		{"web without read", "tools: {read: false, webfetch: true, list: true}", "tools: [grep, glob, bash, edit, write]\n", "`webfetch` needs `read`"},
		{"permission star", "permission: {'*': deny, grep: allow}", "tools: [grep]\nmcp: none\n", ""},
		{"permission string deny", "permission: deny", none, ""},
		{"permission string allow", "permission: allow", all, ""},
		{"permission string ask", "permission: ask", none, "ask, pattern or unrecognised"},
		{"ask", "permission: {bash: ask}", "tools: [read, grep, glob, edit, write]\n", "`bash`"},
		{"pattern with denial", "permission: {bash: {'*': allow, 'rm *': deny}}", "tools: [read, grep, glob, edit, write]\n", "`bash`"},
		{"pattern all allow", "permission: {bash: {'*': allow, 'git *': allow}}", all, ""},
		{"unrecognised", "permission: {bash: 7}", "tools: [read, grep, glob, edit, write]\n", "`bash`"},
		{"unrecognised field", "permission: [bash]", none, ""},
		{"conflict", "tools: {bash: true}\npermission: {bash: deny}", "tools: [read, grep, glob, edit, write]\n", ""},
		{"specific over global", "permission: {'*': deny}\npermissions: [{action: shell, resource: '*', effect: allow}]\ntools: {bash: true}", none, "access reduced"},
		{"aliases", "permission: {find: deny, shell: deny, patch: deny}", "tools: [read, grep]\n", ""},
		{"search", "permission: {websearch: allow}", "tools: [read, grep, glob, bash, edit, write, web_search]\n", ""},
		{"deny web", "permission: {webfetch: deny}", all, urlNotice},
		{"unknown denied", "tools: {'server_*': false}", all + "mcp: none\n", ""},
		{"dropped mcp", "tools: {'*': false, server_read: true}", none, "`server_read`"},
		{"known denied", "tools: {skill: false, todowrite: false}", all, ""},
		{"v2 last wins", "permissions:\n  - {action: '*', resource: '*', effect: deny}\n  - {action: shell, resource: '*', effect: allow}", "tools: [bash]\nmcp: none\n", ""},
		{"v2 later denial", "permissions:\n  - {action: shell, resource: '*', effect: allow}\n  - {action: '*', resource: '*', effect: deny}", none, ""},
		{"v2 narrow denial", "permissions:\n  - {action: shell, resource: 'rm *', effect: deny}", "tools: [read, grep, glob, edit, write]\n", "`bash`"},
		{"v2 narrow grant", "permissions:\n  - {action: '*', resource: '*', effect: deny}\n  - {action: shell, resource: 'git *', effect: allow}", none, "`shell`"},
		{"v2 malformed", "permissions:\n  - nonsense", none, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent := renderOmp(t, map[string]string{"agents/lead.md": "---\ndescription: Lead\n" + tc.meta + "\n---\nBody\n"}, agentname.Hints{})["lead"]
			front, _, _ := strings.Cut(strings.TrimPrefix(agent.Content, "---\n"), "---\n")
			front = strings.TrimPrefix(front, "name: \"lead\"\ndescription: \"Lead\"\n")
			warnings := strings.Join(agent.Warnings, "\n")
			if front != tc.want || !strings.Contains(warnings, tc.warn) || strings.Contains(warnings, urlNotice) != (tc.warn == urlNotice) || strings.Count(warnings, urlNotice) > 1 {
				t.Fatalf("got %q\nwant %q\nwarnings %s", front, tc.want, warnings)
			}
		})
	}
}

func TestOmpDelegationUsesAssignedNames(t *testing.T) {
	files := func(meta string) map[string]string {
		return map[string]string{
			"agents/lead.md":     "---\ndescription: Lead\ndelegates: [reviewer, writer]\n" + meta + "---\nAsk @reviewer. Keep `reviewer` and `@reviewer run`.\n",
			"agents/reviewer.md": "---\ndescription: The reviewer agent\n---\nI am @reviewer.\n",
			"agents/writer.md":   "---\ndescription: Writer\n---\nBody\n",
		}
	}
	got := renderOmp(t, files("tools: {read: true, bash: false, webfetch: false}\n"), agentname.Hints{})
	lead, reviewer := got["lead"], got["reviewer-custom"]
	for _, want := range []string{"tools: [read, grep, glob, edit, write, task]\nspawns: [\"reviewer-custom\", \"writer\"]\n---", "Keep `reviewer`", "Use the `task` tool to delegate"} {
		if !strings.Contains(lead.Content, want) {
			t.Fatalf("missing %q in %s", want, lead.Content)
		}
	}
	if strings.Contains(lead.Content, "Ask @reviewer.") || strings.Contains(lead.Content, "mcp:") {
		t.Fatal(lead.Content)
	}
	warnings := strings.Join(lead.Warnings, "\n")
	if !strings.Contains(warnings, "still mentions `reviewer` (now `reviewer-custom`)") || !strings.Contains(warnings, "`read` can also open URLs") {
		t.Fatal(warnings)
	}
	if reviewer.SourceName != "reviewer" || !strings.Contains(reviewer.Content, `name: "reviewer-custom"`) || strings.Contains(strings.Join(reviewer.Warnings, " "), "still mentions") {
		t.Fatalf("%+v", reviewer)
	}

	lead = renderOmp(t, files("permission: {task: deny}\n"), agentname.Hints{})["lead"]
	if strings.Contains(lead.Content, "spawns") || strings.Contains(lead.Content, ", task") || strings.Contains(lead.Content, "Use the `task` tool") || !strings.Contains(strings.Join(lead.Warnings, " "), "denies delegation") {
		t.Fatalf("%+v", lead)
	}

	kept := renderOmp(t, files(""), agentname.Hints{Keep: map[string]bool{"reviewer": true}})
	if kept["reviewer"].SourceName != "" || !strings.Contains(kept["lead"].Content, `spawns: ["reviewer", "writer"]`) {
		t.Fatalf("%+v", kept)
	}
}
