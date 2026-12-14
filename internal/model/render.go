// Package model defines harness-independent inspection data.
package model

// RenderedAgent is an illustrative rendering, not an ownership or write plan.
type RenderedAgent struct {
	Name     string   `json:"name"`
	Content  string   `json:"content"`
	Warnings []string `json:"warnings"`
}

type RenderedTarget struct {
	Target string          `json:"target"`
	Agents []RenderedAgent `json:"agents"`
}

type Issue struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}
