package mdsource

import (
	"io/fs"
	"os"
	"path"
	"strings"
)

// SkillsOnly reports whether hs syncs only skills with this harness. Its agents
// have to be named as not synced, in both directions.
func SkillsOnly(harness string) bool { return AgentsNotSynced(harness) != "" }

// AgentsNotSynced is empty for a harness whose agents hs syncs.
func AgentsNotSynced(harness string) string {
	if harness == "muse" {
		return "Muse Code agents are not synced yet."
	}
	return ""
}

// unsyncedAgents lists agents by file name only. One that hs could not read
// would otherwise stop the sync of every skill.
func unsyncedAgents(root *os.Root, reason string) ([]Issue, error) {
	info, err := root.Lstat("agents")
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []Issue{{Path: "agents", Reason: reason, Names: []string{"agents"}}}, nil
	}
	entries, err := fs.ReadDir(root.FS(), "agents")
	if err != nil {
		return nil, err
	}
	var agents []Issue
	for _, entry := range entries {
		if ext := path.Ext(entry.Name()); strings.EqualFold(ext, ".md") {
			agents = append(agents, Issue{Path: path.Join("agents", entry.Name()), Reason: reason, Names: []string{strings.TrimSuffix(entry.Name(), ext)}})
		}
	}
	return agents, nil
}
