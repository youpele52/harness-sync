package mdsource

import (
	"encoding/json"
	"errors"
	"path"
	"strings"

	"harness-sync/internal/jsoncheck"
	"harness-sync/internal/markdown"
)

func profileExtension(harness, file string) bool {
	ext := path.Ext(file)
	return ext == ".md" || harness == "kiro" && ext == ".json"
}

// KiroAgentName validates a potential rival's identity, not its portability
// or ownership. Native fields and managed markers can occur in target files.
// On error a valid declared name may be returned for diagnostic use only.
func KiroAgentName(file string, data []byte) (string, error) {
	if !profileExtension("kiro", file) {
		return "", errors.New("expected a Kiro Markdown or JSON profile")
	}
	doc, reason := profileIdentity(file, data)
	if reason != "" {
		if !ValidName(doc.Name) {
			return "", errors.New(reason)
		}
		return doc.Name, errors.New(reason)
	}
	return doc.Name, nil
}

// Errors intentionally omit parser details: diagnostics must not echo any
// part of an invalid profile, which can include credentials and commands.
func profileIdentity(file string, data []byte) (AgentDocument, string) {
	var doc AgentDocument
	if path.Ext(file) == ".json" {
		if jsoncheck.Validate(data) != nil || json.Unmarshal(data, &doc.Metadata) != nil || doc.Metadata == nil {
			return doc, "expected one valid JSON profile object with unique keys and valid Unicode"
		}
		doc.Body, _ = doc.Metadata["prompt"].(string)
		delete(doc.Metadata, "prompt")
	} else {
		parsed, err := markdown.ParsePortable(data)
		if err != nil {
			return doc, "unsupported or malformed agent frontmatter"
		}
		doc.Metadata, doc.Body = parsed.Metadata, parsed.Body
	}
	doc.Name, _ = doc.Metadata["name"].(string)
	if !ValidName(doc.Name) || doc.Name != strings.TrimSuffix(file, path.Ext(file)) {
		return doc, "expected a portable lowercase hyphenated agent name matching the filename"
	}
	for key := range doc.Metadata {
		if key != "name" && strings.EqualFold(key, "name") {
			return doc, "ambiguous agent name"
		}
	}
	return doc, ""
}

func parseProfile(harness, file string, data []byte) (AgentDocument, string) {
	doc, reason := profileIdentity(file, data)
	if reason != "" {
		return doc, reason
	}
	prompt := strings.TrimSpace(doc.Body)
	if prompt == "" || strings.ContainsRune(prompt, 0) || len(prompt) >= 5 && strings.EqualFold(prompt[:5], "file:") {
		return doc, "expected a nonempty inline agent prompt, not a file reference"
	}
	if _, present := doc.Metadata["prompt"]; present {
		return doc, "Markdown agents must use only the body for the prompt"
	}
	if _, present := doc.Metadata["description"]; !present {
		doc.Metadata["description"] = doc.Name
	}
	model, hasModel := doc.Metadata["model"]
	if !profileText(doc.Metadata["description"]) || hasModel && !profileText(model) {
		return doc, "agent description and model must be nonempty strings when present"
	}
	for key, value := range doc.Metadata {
		if key == "name" || key == "description" || key == "model" {
			continue
		}
		if harness == "droid" {
			if !droidField(key, value) {
				return doc, "invalid or unsupported Factory Droid profile field"
			}
		} else if !kiroField(key, value) {
			return doc, "invalid, legacy or unsupported Kiro field; migrate to an inline V3 profile without external dependencies"
		}
	}
	return doc, ""
}

func profileText(value any) bool {
	text, ok := value.(string)
	return ok && strings.TrimSpace(text) != "" && !strings.ContainsRune(text, 0)
}

func profileStrings(value any) bool {
	items, ok := value.([]any)
	for _, item := range items {
		if !profileText(item) {
			return false
		}
	}
	return ok
}

func droidField(key string, value any) bool {
	switch key {
	case "reasoningEffort":
		return profileText(value)
	case "mcpServers":
		return profileStrings(value)
	case "tools":
		switch value {
		case "read-only", "edit", "execute", "web", "mcp":
			return true
		}
		return profileStrings(value)
	}
	return false
}

func kiroField(key string, value any) bool {
	switch key {
	case "includePowers", "includeMcpJson":
		_, ok := value.(bool)
		return ok
	case "welcomeMessage":
		return profileText(value)
	case "permissions":
		return kiroPermissions(value)
	case "tools", "excludedTools":
		if !profileStrings(value) {
			return false
		}
		for _, tool := range value.([]any) {
			switch tool {
			case "fs_read", "glob", "grep", "execute_cmd", "session", "thinking", "use_aws", "aws", "delegate", "task", "todo", "todo_list", "goal":
				return false
			}
		}
		return true
	}
	return false
}

// Retain the native rules for the policy gate. Shape validation is not
// permission translation: even a well-formed rule can block an export.
func kiroPermissions(value any) bool {
	permissions, ok := value.(map[string]any)
	if !ok || len(permissions) != 1 {
		return false
	}
	rules, ok := permissions["rules"].([]any)
	if !ok {
		return false
	}
	for _, raw := range rules {
		rule, ok := raw.(map[string]any)
		if !ok || !profileText(rule["capability"]) {
			return false
		}
		switch rule["effect"] {
		case "deny", "ask", "allow", "evaluate":
		default:
			return false
		}
		if match, present := rule["match"]; present {
			if len(rule) != 3 || !profileStrings(match) {
				return false
			}
		} else if len(rule) != 2 {
			return false
		}
	}
	return true
}
