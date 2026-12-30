package mdsource

import (
	"slices"

	"harness-sync/internal/markdown"
	"io/fs"
	"os"
	"path"
)

var devinProfileFiles = []string{"AGENT.md", "AGENTS.md", "agent.md", "agents.md"}

func devinProfilePath(root *os.Root, dir, name string) (file, fallback, issue string) {
	profileDir := path.Join(dir, name)
	entries, err := fs.ReadDir(root.FS(), profileDir)
	if err != nil {
		return "", "", "profile directory could not be inspected"
	}
	matches := []string{}
	for _, entry := range entries {
		if slices.Contains(devinProfileFiles, entry.Name()) {
			matches = append(matches, entry.Name())
		}
	}
	if len(matches) == 0 {
		return "", "", "no recognized agent profile file in directory"
	}
	if len(matches) > 1 {
		return "", "", "ambiguous agent profile files in directory"
	}
	return path.Join(profileDir, matches[0]), name, ""
}

// devinDeclaredNames is best effort for a profile folder that is not imported.
func devinDeclaredNames(root *os.Root, dir string) []string {
	var names []string
	for _, file := range devinProfileFiles {
		data, err := ReadDefinition(root, path.Join(dir, file))
		if err != nil {
			continue
		}
		if parsed, err := markdown.ParsePortable(data); err == nil {
			names = append(names, declaredNames(parsed.Metadata)...)
		}
	}
	return names
}
