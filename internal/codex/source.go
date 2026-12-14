// Package codex inventories a restricted subset of Codex user sources.
package codex

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"harness-sync/internal/mdsource"
)

type SourceInventory struct {
	SkillRoot  string `json:"skill_root"`
	ConfigRoot string `json:"config_root"`
	mdsource.Inventory
}

// InspectSource keeps the shared personal skill root separate from CODEX_HOME.
// TOML syntax is parsed, but native field semantics and supporting assets are
// not verified. This limited inspection does not authorize source promotion.
func InspectSource(home, configRoot string) (SourceInventory, error) {
	return InspectFiltered(home, configRoot, nil)
}
func InspectFiltered(home, configRoot string, skip mdsource.SkipManaged) (SourceInventory, error) {
	if !filepath.IsAbs(home) || !filepath.IsAbs(configRoot) {
		return SourceInventory{}, fmt.Errorf("Codex roots must be absolute")
	}
	info, err := os.Lstat(configRoot)
	if err != nil {
		return SourceInventory{}, err
	}
	if !info.IsDir() {
		return SourceInventory{}, fmt.Errorf("Codex config root must be a real directory")
	}
	root, err := os.OpenRoot(configRoot)
	if err != nil {
		return SourceInventory{}, err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return SourceInventory{}, fmt.Errorf("Codex config root changed while opening")
	}
	base := filepath.Join(home, ".agents")
	inventory := mdsource.Inventory{Skills: []string{}, Agents: []string{}, Issues: []mdsource.Issue{}, Warnings: []string{}}
	if _, err := os.Lstat(base); os.IsNotExist(err) {
		inventory.Warnings = append(inventory.Warnings, "shared personal skill root was not found")
	} else if err != nil {
		return SourceInventory{}, err
	} else {
		inventory, err = mdsource.Inspect(base, mdsource.Options{Skip: skip})
		if err != nil {
			return SourceInventory{}, err
		}
	}
	inventory.Warnings = append(inventory.Warnings, "TOML syntax is parsed; Codex native field semantics, discovery, and source promotion are not verified")
	documents, issues, err := readAgents(root, skip)
	if err != nil {
		return SourceInventory{}, err
	}
	for _, doc := range documents {
		inventory.Agents = append(inventory.Agents, doc.Name)
		keys := make([]string, 0, len(doc.Metadata))
		for key := range doc.Metadata {
			if key != "name" && key != "description" {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			inventory.Warnings = append(inventory.Warnings, fmt.Sprintf("agent %s field %q is retained; target translation is not verified", doc.Name, key))
		}
	}
	inventory.AgentDocuments = documents
	inventory.Issues = append(inventory.Issues, issues...)
	return SourceInventory{SkillRoot: filepath.Join(base, "skills"), ConfigRoot: configRoot, Inventory: inventory}, nil
}
