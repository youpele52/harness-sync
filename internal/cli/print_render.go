package cli

import (
	"fmt"
	"io"

	"harness-sync/internal/opencode"
)

func printRendered(out io.Writer, r preview) error {
	for _, target := range r.RenderedTargets {
		if err := printRenderedAgents(out, target.Target, target.Agents); err != nil {
			return err
		}
	}
	if r.RenderTarget == "" {
		return nil
	}
	return printRenderedAgents(out, r.RenderTarget, r.RenderedAgents)
}

func printRenderedAgents(out io.Writer, target string, agents []opencode.RenderedAgent) error {
	if _, err := fmt.Fprintf(out, "Illustrative %s agent renderings (native recognition not verified):\n", target); err != nil {
		return err
	}
	for _, agent := range agents {
		if _, err := fmt.Fprintf(out, "--- %s ---\n%s", agent.Name, agent.Content); err != nil {
			return err
		}
		for _, warning := range agent.Warnings {
			if _, err := fmt.Fprintf(out, "Warning: %s: %s\n", agent.Name, warning); err != nil {
				return err
			}
		}
	}
	return nil
}
