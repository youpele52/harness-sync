package opencode

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// Inline profiles are schema-shaped preview candidates only; installed major,
// config merge precedence, substitutions and native recognition are unverified.
func parseInlineAgents(config map[string]any, filename string, fileAgents []string) ([]document, error) {
	type group struct{ key, prompt, version string }
	groups := []group{{"agent", "prompt", "v1"}, {"mode", "prompt", "v1"}, {"agents", "system", "v2"}}
	objects := map[string]map[string]any{}
	legacy, modern := false, false
	for _, item := range groups {
		value, exists := config[item.key]
		if !exists || value == nil {
			continue
		}
		object, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s %q must be an object", filename, item.key)
		}
		objects[item.key] = object
		if len(object) > 0 {
			if item.version == "v1" {
				legacy = true
			} else {
				modern = true
			}
		}
	}
	if legacy && modern {
		return nil, fmt.Errorf("%s mixes V1- and V2-shaped inline agent schemas", filename)
	}
	seen := map[string]bool{}
	for _, name := range fileAgents {
		seen[name] = true
	}
	result := []document{}
	for _, item := range groups {
		object := objects[item.key]
		names := make([]string, 0, len(object))
		for name := range object {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if !validName.MatchString(name) {
				return nil, fmt.Errorf("nonportable inline agent name %q", name)
			}
			if seen[name] {
				return nil, fmt.Errorf("inline agent %q duplicates a canonical file or profile", name)
			}
			fields, ok := object[name].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("inline agent %q must be an object", name)
			}
			disabledKey := "disabled"
			if item.version == "v1" {
				disabledKey = "disable"
			}
			if value, exists := fields[disabledKey]; exists {
				disabled, ok := value.(bool)
				if !ok {
					return nil, fmt.Errorf("inline agent %q has an invalid disabled flag", name)
				}
				if disabled {
					seen[name] = true
					result = append(result, document{name: name, source: filename + "%23" + item.key + "." + url.PathEscape(name), skipReason: "disabled inline agent is not imported"})
					continue
				}
			}
			source := filename + "%23" + item.key + "." + url.PathEscape(name)
			if hasManagedConfigMarker(fields) {
				return nil, fmt.Errorf("inline agent %q contains a generated harness-sync marker", name)
			}
			if hasConfigSubstitution(fields) {
				seen[name] = true
				result = append(result, document{name: name, source: source, skipReason: "unresolved file or environment substitution was not read"})
				continue
			}
			description, ok := fields["description"].(string)
			if !ok || strings.TrimSpace(description) == "" {
				seen[name] = true
				result = append(result, document{name: name, source: source, skipReason: "portable description is missing"})
				continue
			}
			body, ok := fields[item.prompt].(string)
			if !ok || strings.TrimSpace(body) == "" {
				seen[name] = true
				result = append(result, document{name: name, source: source, skipReason: "plain version-specific prompt is missing"})
				continue
			}
			if managedMarker([]byte(body)) {
				return nil, fmt.Errorf("inline agent %q contains a generated harness-sync marker", name)
			}
			metadata := make(map[string]any, len(fields)+1)
			for key, value := range fields {
				if key != item.prompt {
					metadata[key] = value
				}
			}
			if declared, exists := metadata["name"]; exists && item.version == "v2" {
				text, ok := declared.(string)
				if !ok || text != name {
					return nil, fmt.Errorf("inline agent %q has a different declared name", name)
				}
			}
			if item.key == "mode" {
				if mode, exists := metadata["mode"]; exists {
					text, ok := mode.(string)
					if !ok || text != "primary" {
						return nil, fmt.Errorf("legacy mode agent %q has ambiguous mode", name)
					}
				}
				metadata["mode"] = "primary"
			}
			if mode := metadata["mode"]; mode != nil {
				text, ok := mode.(string)
				if !ok || (text != "primary" && text != "subagent" && text != "all") {
					return nil, fmt.Errorf("inline agent %q has an invalid mode", name)
				}
			}
			seen[name] = true
			result = append(result, document{name: name, body: body, metadata: metadata, source: source, own: permissionLayer{fields: metadata, path: []string{item.key, name}}})
		}
	}
	return result, nil
}

func hasManagedConfigMarker(value any) bool {
	switch item := value.(type) {
	case string:
		return managedMarker([]byte(item))
	case []any:
		for _, child := range item {
			if hasManagedConfigMarker(child) {
				return true
			}
		}
	case map[string]any:
		for _, child := range item {
			if hasManagedConfigMarker(child) {
				return true
			}
		}
	}
	return false
}

func hasConfigSubstitution(value any) bool {
	switch item := value.(type) {
	case string:
		return strings.Contains(item, "{file:") || strings.Contains(item, "{env:")
	case []any:
		for _, child := range item {
			if hasConfigSubstitution(child) {
				return true
			}
		}
	case map[string]any:
		for _, child := range item {
			if hasConfigSubstitution(child) {
				return true
			}
		}
	}
	return false
}
