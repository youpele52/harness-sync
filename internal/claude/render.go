package claude

import "harness-sync/internal/mdsource"

type RenderedAgent = mdsource.RenderedAgent

// RenderOpenCode illustrates a target profile without authorizing writes.
func RenderOpenCode(inventory Inventory) ([]RenderedAgent, error) {
	return mdsource.RenderOpenCode(inventory, "Claude Code")
}
