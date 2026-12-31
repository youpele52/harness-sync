package opencode

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"harness-sync/internal/mdsource"
	"harness-sync/internal/model"
)

var toolOrder = []string{"read", "grep", "find", "ls", "bash", "edit", "write", "webfetch", "websearch"}

func toolFlags(metadata map[string]any) (map[string]bool, error) {
	flags := map[string]bool{"read": true, "grep": true, "find": true, "ls": true, "bash": true, "edit": true, "write": true, "webfetch": false, "websearch": false}
	aliases := map[string]string{"glob": "find", "list": "ls", "apply_patch": "edit"}
	for _, category := range []string{"tools", "permission"} {
		values, _ := metadata[category].(map[string]any)
		for alias, canonical := range aliases {
			if _, hasAlias := values[alias]; hasAlias {
				if _, hasCanonical := values[canonical]; hasCanonical {
					return nil, fmt.Errorf("ambiguous %s aliases %q and %q", category, alias, canonical)
				}
			}
		}
		for key, value := range values {
			if mapped, ok := aliases[key]; ok {
				key = mapped
			}
			if _, ok := flags[key]; !ok {
				continue
			}
			if category == "tools" {
				if enabled, ok := value.(bool); ok {
					flags[key] = enabled
				}
			} else if permission, ok := value.(string); ok {
				if permission == "allow" {
					flags[key] = true
				}
				if permission == "deny" {
					flags[key] = false
				}
			}
		}
	}
	return flags, nil
}

func jsonQuote(value string) string {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	return strings.TrimSuffix(buffer.String(), "\n")
}

// renderAdapter produces illustrative target profiles. The original three
// follow the reference examples; other profiles are unverified native format
// candidates. Callers must surface source-field losses and never treat a
// generated marker as proof of ownership or harness recognition.
func renderAdapter(doc document, names []string, target string) (string, error) {
	if model.OfflineAdapter(target) && !offlineEligible(doc) {
		return "", fmt.Errorf("cannot verify %s policy for %s", target, doc.name)
	}
	content, _, err := renderAssigned(doc, names, target, nil)
	return content, err
}

// renderAssigned matches source names and prints the names in changed. The
// policy is empty for a target whose access rules are not mapped.
func renderAssigned(doc document, names []string, target string, changed map[string]string, skipped ...string) (string, mdsource.Policy, error) {
	var policy mdsource.Policy
	fail := func(err error) (string, mdsource.Policy, error) { return "", policy, err }
	if !supportedRenderTarget(target) {
		return fail(fmt.Errorf("unsupported adapter %q", target))
	}
	name := assignedName(changed, doc.name)
	description, ok := doc.metadata["description"].(string)
	if !ok || strings.TrimSpace(description) == "" || !validName.MatchString(doc.name) {
		return fail(fmt.Errorf("invalid agent identity or description"))
	}
	var targets []string
	if !model.OfflineAdapter(target) {
		var err error
		targets, err = relationships(doc, names)
		if err != nil {
			return fail(err)
		}
		targets = slices.DeleteFunc(targets, func(name string) bool { return slices.Contains(skipped, name) })
		for i, target := range targets {
			targets[i] = assignedName(changed, target)
		}
		sort.Strings(targets)
	}
	body, err := rewriteReferences(doc.body, names, changed)
	if err != nil {
		return fail(err)
	}
	body = strings.Trim(body, "\n")
	access := mdsource.PolicyTargetFor(target)
	if access != nil {
		policy = agentPolicy(access, doc.base, doc.own, targets)
		targets = policy.Spawns
	}
	if len(targets) > 0 {
		quoted := make([]string, len(targets))
		for i, name := range targets {
			quoted[i] = "`" + name + "`"
		}
		guidance := "Canonical OpenCode delegation relationships are retained as guidance for this " + target + " adapter; automatic OpenCode delegation is not carried over. Relevant target agents: " + strings.Join(quoted, ", ") + "."
		if target == "claude" {
			guidance = strings.Replace(guidance, "this claude adapter", "this Claude adapter", 1)
		}
		if target == "pi" {
			guidance = "Pi core does not provide native subagents. With the installed `pi-subagents` extension, use its `subagent` tool when delegating to these named targets: " + strings.Join(quoted, ", ") + "."
		}
		if access != nil {
			guidance = access.Delegation + strings.Join(quoted, ", ") + "."
		}
		if body != "" {
			body += "\n\n"
		}
		body += "## Delegation guidance\n\n" + guidance
	}
	body = strings.TrimRight(body, " \t\r\n") + "\n"
	source := doc.source
	if source == "" {
		source = "agents/" + doc.name + ".md"
	}
	if access != nil {
		front := access.Render(name, description, &policy)
		return front + "\n" + mdsource.AgentMarker(target, source, doc.name) + "\n\n" + body, policy, nil
	}
	if model.OfflineAdapter(target) {
		front := "---\nname: " + jsonQuote(name) + "\ndescription: " + jsonQuote(description) + "\n---\n"
		return front + "\n" + mdsource.AgentMarker(target, source, doc.name) + "\n\n" + body, policy, nil
	}
	flags, err := toolFlags(doc.metadata)
	if err != nil {
		return fail(err)
	}
	if target == "codex" {
		var enabled, disabled []string
		for _, key := range toolOrder {
			if flags[key] {
				enabled = append(enabled, key)
			} else {
				disabled = append(disabled, key)
			}
		}
		join := func(values []string) string {
			if len(values) == 0 {
				return "none"
			}
			return strings.Join(values, ", ")
		}
		mode := "unspecified"
		if value, ok := doc.metadata["mode"].(string); ok {
			mode = value
		}
		body = strings.TrimRight(body, "\n") + "\n\n## OpenCode compatibility context\nCodex custom roles use developer_instructions for prompt context. OpenCode mode, tool permissions, and delegation metadata are represented here as guidance rather than unsupported Codex TOML fields.\nSource OpenCode mode: `" + mode + "`.\nNormalized OpenCode tool intent (advisory): enabled: " + join(enabled) + "; disabled: " + join(disabled) + ".\n"
		return "# harness-sync:managed version=2 target=codex source=" + source + "\nname = " + jsonQuote(name) + "\ndescription = " + jsonQuote(description) + "\ndeveloper_instructions = " + jsonQuote(body) + "\n", policy, nil
	}
	if target != "claude" && target != "pi" {
		front := "---\nname: " + name + "\ndescription: " + jsonQuote(description) + "\n---\n"
		return front + "\n<!-- harness-sync:managed version=2 target=" + target + " source=" + source + " -->\n\n" + body, policy, nil
	}
	var tools []string
	if target == "claude" {
		names := map[string]string{"read": "Read", "grep": "Grep", "find": "Glob", "bash": "Bash", "edit": "Edit", "write": "Write", "webfetch": "WebFetch", "websearch": "WebSearch"}
		for _, key := range toolOrder {
			if name := names[key]; name != "" && flags[key] {
				tools = append(tools, name)
			}
		}
	} else {
		for _, key := range toolOrder[:7] {
			if flags[key] {
				tools = append(tools, key)
			}
		}
		if len(targets) > 0 {
			tools = append(tools, "subagent")
		}
	}
	front := "---\nname: " + name + "\ndescription: " + jsonQuote(description) + "\ntools: " + strings.Join(tools, ", ") + "\n"
	if target == "pi" {
		front += "systemPromptMode: replace\ninheritProjectContext: true\ninheritSkills: true\n"
		if len(targets) > 0 {
			front += "maxSubagentDepth: 1\n"
		}
	}
	return front + "---\n\n<!-- harness-sync:managed version=2 target=" + target + " source=" + source + " -->\n\n" + body, policy, nil
}
