package mdsource

import (
	"strings"
	"unicode/utf8"
)

// Check the original fields before any lossy policy conversion. An explicit
// selector (even an empty one) is not evidence that native defaults are safe.
func offlineEligible(o RenderOptions, agent AgentDocument) bool {
	switch o.SourceID {
	case "antigravity":
		// With tools omitted the source is read-only; with tools present we
		// cannot verify the receiving harness's effective allowlist.
		return false
	case "droid":
		// A plain droid still cannot use Task or AskUser. Grok has an
		// unverified run mode and Muse cannot disable delegation.
		if o.Target != "omp" && o.Target != "antigravity" {
			return false
		}
	}
	return PlainAgent(o.SourceID, agent.Body, agent.Metadata)
}

// PlainAgent admits only identity and non-policy preferences for offline
// rendering. OpenCode additionally checks its inherited configuration.
func PlainAgent(source, body string, metadata map[string]any) bool {
	prompt := strings.TrimSpace(body)
	if prompt == "" || strings.ContainsRune(prompt, 0) || len(prompt) >= 5 && strings.EqualFold(prompt[:5], "file:") {
		return false
	}
	for key, value := range metadata {
		switch key {
		case "name", "description", "model", "effort", "reasoningEffort", "model_reasoning_effort", "color", "welcomeMessage":
			if !profileText(value) {
				return false
			}
		case "mode":
			if source != "opencode" || value != "primary" && value != "subagent" && value != "all" {
				return false
			}
		case "disable", "disabled":
			if source != "opencode" || value != false {
				return false
			}
		case "kind":
			if value != "local" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// DroidAgentWarnings applies to both Markdown and OpenCode renderers.
func DroidAgentWarnings(name, description string) []string {
	prefix := "agent `" + name + "`: "
	warnings := []string{prefix + AccessReduced + "custom droids cannot delegate or ask the user"}
	if utf8.RuneCountInString(description) > 500 {
		warnings = append(warnings, prefix+"description exceeds Droid's recommended 500 characters")
	}
	return warnings
}
