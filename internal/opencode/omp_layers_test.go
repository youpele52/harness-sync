package opencode

import (
	"strings"
	"testing"

	"harness-sync/internal/agentname"
)

func TestOmpOpenCodeLayers(t *testing.T) {
	const (
		all       = "tools: [read, grep, glob, bash, edit, write]\n"
		none      = "tools: []\nmcp: none\n"
		noBash    = "tools: [read, grep, glob, edit, write]\n"
		urlNotice = "`read` can also open URLs"
	)
	for _, tc := range []struct{ name, config, meta, want, warn string }{
		{"base tools", `{"tools": {"bash": false}}`, "", noBash, ""},
		{"base permission", `{"permission": {"edit": "deny", "bash": "ask"}}`, "", "tools: [read, grep, glob]\n", "access reduced"},
		{"base string", `{"permission": "deny"}`, "", none, ""},
		{"base permissions", `{"permissions": [{"action": "shell", "resource": "*", "effect": "deny"}]}`, "", noBash, ""},
		{"base unknown value", `{"permission": {"bash": "{env:X}"}}`, "", noBash, "access reduced"},
		{"base malformed", `{"permission": 3}`, "", none, "access reduced"},
		{"base null permission", `{"permission":null}`, "", none, "unrecognised"},
		{"base null permissions", `{"permissions":null}`, "", none, "unrecognised"},
		{"base null tools", `{"tools":null}`, "", none, "unrecognised"},
		{"base null tools with grant", `{"tools":null,"permission":{"bash":"allow"}}`, "", none, "unrecognised"},
		{"agent grant over base null", `{"tools":null}`, "permission: {bash: allow}", "tools: [bash]\nmcp: none\n", "unrecognised"},
		{"agent null permission", `{}`, "permission: null", none, "unrecognised"},
		{"agent null permissions", `{}`, "permissions: null", none, "unrecognised"},
		{"agent null tools", `{}`, "tools: null", none, "unrecognised"},
		{"agent null tools with grant", `{}`, "tools: null\npermission: {bash: allow}", none, "unrecognised"},
		{"agent null tools with v2 grant", `{}`, "tools: null\npermissions: [{action: shell, resource: '*', effect: allow}]", none, "unrecognised"},
		{"base mcp", `{"tools": {"server_*": false}}`, "", all + "mcp: none\n", ""},
		{"base web", `{"permission": {"webfetch": "deny"}}`, "", all, urlNotice},
		{"base search", `{"permission": {"websearch": "allow"}}`, "", "tools: [read, grep, glob, bash, edit, write, web_search]\n", ""},
		{"agent specific over base", `{"permission": {"bash": "deny"}}`, "permission: {bash: allow}", all, ""},
		{"agent specific over base global", `{"permission": "deny"}`, "permission: {bash: allow}", "tools: [bash]\nmcp: none\n", ""},
		{"agent tools over base global", `{"permission": "deny"}`, "tools: {bash: true}", "tools: [bash]\nmcp: none\n", ""},
		{"agent global over base", `{"permission": {"bash": "deny"}}`, "permission: allow", all, ""},
		{"agent denial over base", `{"permission": "allow"}`, "permission: {bash: deny}", noBash, ""},
		{"jsonc order", "{\"permission\": {\n\t\"bash\": \"allow\",\n\t\"*\": \"deny\"\n}}", "", none, ""},
		{"global permission over tools", `{}`, "permission: deny\ntools: {bash: true}", none, "access reduced"},
		{"global permissions over tools", `{}`, "permissions:\n  - {action: '*', resource: '*', effect: deny}\ntools: {bash: true}", none, "access reduced"},
		{"permission over global tools", `{}`, "tools: {'*': false}\npermission: {bash: allow}", "tools: [bash]\nmcp: none\n", ""},
		{"later global wins", `{}`, "permission: {bash: allow, '*': deny}", none, ""},
		{"earlier global", `{}`, "permission: {'*': deny, bash: allow}", "tools: [bash]\nmcp: none\n", ""},
		{"later global tools", `{}`, "tools:\n  bash: true\n  '*': false", none, ""},
		{"write only", `{}`, "permission: {'*': deny, write: allow}", "tools: [write]\nmcp: none\n", ""},
		{"multiedit only", `{}`, "permission: {'*': deny, multiedit: allow}", "tools: [edit]\nmcp: none\n", ""},
		{"patch only", `{}`, "permission: {'*': deny, patch: allow}", "tools: [edit]\nmcp: none\n", ""},
		{"edit covers write", `{}`, "permission: {'*': deny, edit: allow}", "tools: [edit, write]\nmcp: none\n", ""},
		{"write only v2", `{}`, "permissions:\n  - {action: '*', resource: '*', effect: deny}\n  - {action: write, resource: '*', effect: allow}", "tools: [write]\nmcp: none\n", ""},
		{"denial ignores case", `{}`, "permission: {Bash: deny}", noBash, ""},
		{"grant needs case", `{}`, "permission: {'*': deny, Bash: allow}", none, "access reduced"},
		{"grant needs case v2", `{}`, "permissions:\n  - {action: '*', resource: '*', effect: deny}\n  - {action: Shell, resource: '*', effect: allow}", none, "access reduced"},
		{"outside folders", `{}`, "permission: {external_directory: deny}", "tools: [read, grep, glob]\n", "`external_directory`"},
		{"outside in base", `{"permission": {"external_directory": "ask"}}`, "", "tools: [read, grep, glob]\n", "`external_directory`"},
		{"outside agent allow over base", `{"permission": {"external_directory": "ask"}}`, "permission: {external_directory: allow}", all, ""},
		{"outside agent pattern over base", `{"permission": {"external_directory": "deny"}}`, "permission: {external_directory: {'~/x/*': allow}}", "tools: [read, grep, glob]\n", "`external_directory`"},
		{"outside agent global over base", `{"permission": {"external_directory": "deny"}}`, "permission: allow", all, ""},
		{"outside agent deny over base", `{"permission": {"external_directory": "allow"}}`, "permission: {external_directory: deny}", "tools: [read, grep, glob]\n", "`external_directory`"},
		{"outside agent ask over base global", `{"permission": "allow"}`, "permission: {external_directory: ask}", "tools: [read, grep, glob]\n", "`external_directory`"},
		{"outside allow then deny", `{}`, "permissions: [{action: external_directory, resource: '*', effect: allow}, {action: external_directory, resource: '*', effect: deny}]", "tools: [read, grep, glob]\n", "`external_directory`"},
		{"outside deny then allow", `{}`, "permissions: [{action: external_directory, resource: '*', effect: deny}, {action: external_directory, resource: '*', effect: allow}]", all, ""},
		{"outside grant needs case", `{"permission": {"external_directory": "deny"}}`, "permission: {External_Directory: allow}", "tools: [read, grep, glob]\n", "`external_directory`"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent := renderOmp(t, map[string]string{"opencode.json": tc.config, "agents/lead.md": "---\ndescription: Lead\n" + tc.meta + "\n---\nBody\n"}, agentname.Hints{})["lead"]
			front, _, _ := strings.Cut(strings.TrimPrefix(agent.Content, "---\n"), "---\n")
			front = strings.TrimPrefix(front, "name: \"lead\"\ndescription: \"Lead\"\n")
			if warnings := strings.Join(agent.Warnings, "\n"); front != tc.want || !strings.Contains(warnings, tc.warn) {
				t.Fatalf("got %q\nwant %q\nwarnings %s", front, tc.want, warnings)
			}
		})
	}
}

func TestOmpOpenCodeBaseCoversInlineAgents(t *testing.T) {
	config := `{"permission": {"bash": "deny"}, "agent": {
		"inline": {"description": "Inline", "prompt": "Body"},
		"ordered": {"description": "Ordered", "prompt": "Body", "permission": {"grep": "allow", "*": "deny"}}}}`
	files := map[string]string{"opencode.json": config}
	got := renderOmp(t, files, agentname.Hints{})
	if !strings.Contains(got["inline"].Content, "tools: [read, grep, glob, edit, write]\n") || !strings.Contains(got["ordered"].Content, "tools: []\nmcp: none\n") {
		t.Fatalf("%+v", got)
	}
	// The other harnesses keep their earlier output.
	root := fixture(t, files)
	_, _, before, err := InspectRendered(root, func(string) bool { return true }, "claude")
	if err != nil || !strings.Contains(before[0].Content, "Bash") {
		t.Fatalf("%+v %v", before, err)
	}
}
