package mdsource

import (
	"io/fs"
	"os"
	"path"
)

func devinProfilePath(root *os.Root, dir, name string) (file, fallback, issue string) {
	profileDir := path.Join(dir, name)
	entries, err := fs.ReadDir(root.FS(), profileDir)
	if err != nil {
		return "", "", "profile directory could not be inspected"
	}
	matches := []string{}
	for _, entry := range entries {
		switch entry.Name() {
		case "AGENT.md", "AGENTS.md", "agent.md", "agents.md":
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
