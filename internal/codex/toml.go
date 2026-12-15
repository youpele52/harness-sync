package codex

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
)

// parseAgentTOML parses native TOML syntax but does not claim that every field
// can be translated or that a particular Codex version recognizes the role.
func parseAgentTOML(data []byte) (map[string]any, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("agent TOML is not UTF-8")
	}
	var fields map[string]any
	if err := toml.Unmarshal(data, &fields); err != nil {
		return nil, fmt.Errorf("invalid agent TOML: %w", err)
	}
	if fields == nil {
		return nil, fmt.Errorf("agent TOML must be a table")
	}
	for _, required := range []string{"name", "description", "developer_instructions"} {
		raw, exists := fields[required]
		if !exists {
			return nil, fmt.Errorf("missing required %s", required)
		}
		value, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("required %s must be a string", required)
		}
		if strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("missing required %s", required)
		}
	}
	return fields, nil
}

func ValidateAgent(data []byte) error { _, err := parseAgentTOML(data); return err }
