// Package claude provides a restricted read-only Claude Code inventory.
package claude

import "harness-sync/internal/mdsource"

type Issue = mdsource.Issue
type AgentDocument = mdsource.AgentDocument
type Inventory = mdsource.Inventory

// Inspect inventories direct user-scope directory skills and Markdown agents.
// It does not inspect all Claude discovery surfaces or authorize promotion.
func Inspect(rootPath string) (Inventory, error) {
	return mdsource.Inspect(rootPath, mdsource.Options{IncludeAgents: true, RequireAgentName: true})
}
