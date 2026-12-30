package markdown

import (
	"slices"

	"go.yaml.in/yaml/v3"
)

// KeyOrder lists the keys of a nested YAML or JSON mapping as written. It
// returns nil when the order cannot be established.
func KeyOrder(data []byte, path ...string) []string {
	var document yaml.Node
	if yaml.Unmarshal(data, &document) != nil || len(document.Content) != 1 {
		return nil
	}
	node := document.Content[0]
	for {
		var keys []string
		if node.Kind != yaml.MappingNode {
			return nil
		}
		for i := 0; i+1 < len(node.Content); i += 2 {
			keys = append(keys, node.Content[i].Value)
		}
		if len(path) == 0 {
			return keys
		}
		i := slices.Index(keys, path[0])
		if i < 0 {
			return nil
		}
		node, path = node.Content[2*i+1], path[1:]
	}
}
