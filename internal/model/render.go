// Package model defines harness-independent inspection data.
package model

// RenderedAgent is an illustrative rendering, not an ownership or write plan.
type RenderedAgent struct {
	Name string `json:"name"`
	// SourceName is set only when the target uses a different name.
	SourceName string   `json:"source_name,omitempty"`
	Content    string   `json:"content"`
	Warnings   []string `json:"warnings"`
}

type RenderedTarget struct {
	Target string          `json:"target"`
	Agents []RenderedAgent `json:"agents"`
	// Skipped lists source agents that this target cannot take.
	Skipped []string `json:"skipped,omitempty"`
}

type Issue struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	// Names are declared by a skipped agent and stay reserved for it.
	Names []string `json:"-"`
}
