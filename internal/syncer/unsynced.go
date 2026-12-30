package syncer

import (
	"fmt"
	"path/filepath"
	"strings"

	"harness-sync/internal/mdsource"
)

// How a warning ends that names one agent as left out.
const (
	NotSyncedThere     = " is not synced there"
	NotSyncedFromThere = " is not synced from there"
	NotImportedThere   = " is not imported there"
	NotImportedFrom    = " is not imported from there"
)

func (b *batch) notSynced(harness, agent, text string) string {
	if b.ImportInto != "" {
		text = strings.Replace(text, "synced", "imported", 1)
	}
	return harness + ": agent `" + agent + "`" + text
}

// warnUnsynced names every agent that hs cannot take from the source.
func (b *batch) warnUnsynced() {
	for _, agent := range b.Input.Unsynced {
		for _, name := range agent.Names {
			b.report.Warnings = append(b.report.Warnings, b.notSynced(b.Input.Source, name, NotSyncedFromThere))
		}
		b.report.Warnings = append(b.report.Warnings, agent.Reason)
	}
}

// warnKept covers agents that hs wrote from an earlier source. A source whose
// agents hs cannot read says nothing about whether they are still wanted.
func (b *batch) warnKept() {
	if b.keptAgents == 0 {
		return
	}
	agents := "1 agent"
	if b.keptAgents > 1 {
		agents = fmt.Sprintf("%d agents", b.keptAgents)
	}
	b.report.Warnings = append(b.report.Warnings, fmt.Sprintf("hs keeps %s from an earlier source, but does not update or remove them. %s", agents, mdsource.AgentsNotSynced(b.Input.Source)))
}

func (b *batch) ownsFilesIn(dir string) bool {
	for path := range b.owned {
		if filepath.Dir(path) == dir {
			return true
		}
	}
	return false
}
