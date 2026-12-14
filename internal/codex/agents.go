package codex

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"harness-sync/internal/markdown"
	"harness-sync/internal/mdsource"
)

func readAgents(root *os.Root, skip mdsource.SkipManaged) ([]mdsource.AgentDocument, []mdsource.Issue, error) {
	info, err := root.Lstat("agents")
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		return nil, nil, fmt.Errorf("Codex agents root must be a real directory")
	}
	entries, err := fs.ReadDir(root.FS(), "agents")
	if err != nil {
		return nil, nil, err
	}
	var documents []mdsource.AgentDocument
	var issues []mdsource.Issue
	for _, entry := range entries {
		if entry.Name() == ".DS_Store" {
			continue
		}
		file := path.Join("agents", entry.Name())
		if skip != nil && skip(root.Name(), file, entry, nil) {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			issues = append(issues, mdsource.Issue{Path: file, Reason: "symlinked Codex agent not imported"})
			continue
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".toml") {
			issues = append(issues, mdsource.Issue{Path: file, Reason: "unsupported Codex agent entry not inspected"})
			continue
		}
		data, err := mdsource.ReadDefinition(root, file)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", file, err)
		}
		if skip != nil && skip(root.Name(), file, entry, data) {
			continue
		}
		if markdown.GeneratedMarker(data) {
			return nil, nil, fmt.Errorf("%s: generated harness-sync definition cannot be used as an authored source", file)
		}
		fields, err := parseAgentTOML(data)
		if err != nil {
			issues = append(issues, mdsource.Issue{Path: file, Reason: "unsupported or malformed TOML: " + err.Error()})
			continue
		}
		name, ok := fields["name"].(string)
		if !ok || !mdsource.ValidName(name) || name != strings.TrimSuffix(entry.Name(), ".toml") {
			issues = append(issues, mdsource.Issue{Path: file, Reason: "agent name is nonportable or differs from filename"})
			continue
		}
		metadata := map[string]any{}
		for key, value := range fields {
			if key != "developer_instructions" {
				metadata[key] = value
			}
		}
		body, _ := fields["developer_instructions"].(string)
		documents = append(documents, mdsource.AgentDocument{Name: name, Path: file, Body: body, Content: data, Metadata: metadata})
	}
	return documents, issues, nil
}
