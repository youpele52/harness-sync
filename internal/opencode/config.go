package opencode

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"

	"harness-sync/internal/jsoncheck"
)

// readConfigAgents reads one unambiguous config. Inline profiles are
// illustrative only; native major, merge precedence and recognition remain unverified.
// It also returns the top-level permissions, which apply beneath every agent.
func readConfigAgents(root *os.Root, agents []string) ([]document, permissionLayer, error) {
	var base permissionLayer
	before, err := configFiles(root)
	if err != nil {
		return nil, base, err
	}
	name := ""
	for _, candidate := range []string{"opencode.json", "opencode.jsonc"} {
		if before[candidate] != nil {
			if name != "" {
				return nil, base, fmt.Errorf("both opencode.json and opencode.jsonc exist; precedence is unverified")
			}
			name = candidate
		}
	}
	if name == "" {
		return nil, base, fmt.Errorf("OpenCode config not found: %w", os.ErrNotExist)
	}
	if !before[name].Mode().IsRegular() {
		return nil, base, fmt.Errorf("%s must be a real regular file", name)
	}
	data, err := readFile(root, name)
	if err != nil {
		return nil, base, err
	}
	if name == "opencode.jsonc" {
		data, err = stripJSONComments(data)
		if err != nil {
			return nil, base, fmt.Errorf("%s: %w", name, err)
		}
	}
	if err := jsoncheck.Validate(data); err != nil {
		return nil, base, fmt.Errorf("%s: %w", name, err)
	}
	var config map[string]any
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, base, fmt.Errorf("%s: %w", name, err)
	}
	if config == nil {
		return nil, base, fmt.Errorf("%s must be an object", name)
	}
	base = permissionLayer{fields: config, data: data}
	inline, err := parseInlineAgents(config, name, agents)
	if err != nil {
		return nil, base, err
	}
	for i := range inline {
		inline[i].own.data = data
	}
	after, err := configFiles(root)
	if err != nil {
		return nil, base, err
	}
	for _, candidate := range []string{"opencode.json", "opencode.jsonc"} {
		a, b := before[candidate], after[candidate]
		if (a == nil) != (b == nil) || (a != nil && (!os.SameFile(a, b) || a.Mode() != b.Mode() || a.Size() != b.Size() || !a.ModTime().Equal(b.ModTime()))) {
			return nil, base, fmt.Errorf("OpenCode config candidates changed during inspection")
		}
	}
	return inline, base, nil
}

func configFiles(root *os.Root) (map[string]fs.FileInfo, error) {
	result := map[string]fs.FileInfo{}
	for _, name := range []string{"opencode.json", "opencode.jsonc"} {
		info, err := root.Lstat(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		result[name] = info
	}
	return result, nil
}
