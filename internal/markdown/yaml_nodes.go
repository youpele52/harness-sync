package markdown

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

var ambiguousSexagesimal = regexp.MustCompile(`^[+-]?[0-9][0-9_]*(?::[0-5]?[0-9])+(?:\.[0-9_]*)?$`)

func parseYAMLMapping(front string) (map[string]any, error) {
	decoder := yaml.NewDecoder(strings.NewReader(front))
	var document yaml.Node
	if err := decoder.Decode(&document); err == io.EOF {
		return map[string]any{}, nil
	} else if err != nil {
		return nil, fmt.Errorf("invalid YAML frontmatter: %w", err)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("multiple YAML frontmatter documents are unsupported")
	}
	if len(document.Content) != 1 {
		return nil, fmt.Errorf("expected a YAML frontmatter mapping")
	}
	budget := 100000
	value, err := yamlValue(document.Content[0], map[*yaml.Node]bool{}, &budget, 0)
	if err != nil {
		return nil, err
	}
	result, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected a YAML frontmatter mapping")
	}
	return result, nil
}

func yamlValue(node *yaml.Node, active map[*yaml.Node]bool, budget *int, depth int) (any, error) {
	if node == nil || depth > 64 || *budget <= 0 {
		return nil, fmt.Errorf("YAML nesting or expansion limit exceeded")
	}
	*budget = *budget - 1
	if active[node] {
		return nil, fmt.Errorf("cyclic YAML alias")
	}
	active[node] = true
	defer delete(active, node)
	switch node.Kind {
	case yaml.AliasNode:
		return yamlValue(node.Alias, active, budget, depth+1)
	case yaml.MappingNode:
		if len(node.Content)%2 != 0 {
			return nil, fmt.Errorf("invalid YAML mapping")
		}
		result := map[string]any{}
		for i := 0; i+1 < len(node.Content); i += 2 {
			keyNode := node.Content[i]
			if keyNode.Kind != yaml.ScalarNode || keyNode.Tag != "!!str" {
				return nil, fmt.Errorf("unsupported YAML mapping key")
			}
			keyValue, err := yamlValue(keyNode, active, budget, depth+1)
			if err != nil {
				return nil, err
			}
			key, ok := keyValue.(string)
			if !ok {
				return nil, fmt.Errorf("unsupported YAML mapping key")
			}
			if _, exists := result[key]; exists {
				return nil, fmt.Errorf("duplicate frontmatter key %q", key)
			}
			value, err := yamlValue(node.Content[i+1], active, budget, depth+1)
			if err != nil {
				return nil, err
			}
			result[key] = value
		}
		return result, nil
	case yaml.SequenceNode:
		result := make([]any, 0, len(node.Content))
		for _, child := range node.Content {
			value, err := yamlValue(child, active, budget, depth+1)
			if err != nil {
				return nil, err
			}
			result = append(result, value)
		}
		return result, nil
	case yaml.ScalarNode:
		return yamlScalar(node)
	default:
		return nil, fmt.Errorf("unsupported YAML node")
	}
}

func yamlScalar(node *yaml.Node) (any, error) {
	switch node.Tag {
	case "!!str":
		if node.Style == 0 {
			if ambiguousSexagesimal.MatchString(node.Value) {
				return nil, fmt.Errorf("ambiguous YAML numeric-like scalar %q", node.Value)
			}
			switch strings.ToLower(node.Value) {
			case "y", "n", "yes", "no", "on", "off":
				return nil, fmt.Errorf("ambiguous YAML boolean-like scalar %q", node.Value)
			}
		}
		return node.Value, nil
	case "!!bool":
		var value bool
		if err := node.Decode(&value); err != nil {
			return nil, err
		}
		return value, nil
	case "!!int", "!!float":
		if !json.Valid([]byte(node.Value)) {
			return nil, fmt.Errorf("noncanonical YAML numeric scalar is unsupported")
		}
		return json.Number(node.Value), nil
	case "!!null":
		return nil, nil
	default:
		return nil, fmt.Errorf("unsupported YAML scalar type %q", node.Tag)
	}
}
