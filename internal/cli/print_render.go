package cli

import (
	"fmt"
	"io"
	"strings"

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
	o := newOutput(out)
	if _, err := message(out, bold, fmt.Sprintf("Illustrative %s agent renderings (native recognition not verified):", target)); err != nil {
		return err
	}
	for _, agent := range agents {
		if o.tty {
			o.Reset()
			o.agentDefinition(agent)
			if err := o.flush(out); err != nil {
				return err
			}
		} else if _, err := fmt.Fprintf(out, "--- %s ---\n%s", agent.Name, agent.Content); err != nil {
			return err
		}
		for _, note := range agent.Warnings {
			text := agent.Name + ": " + note
			if !o.rich {
				text = "Warning: " + text
			}
			if _, err := message(out, warning, text); err != nil {
				return err
			}
		}
	}
	return nil
}

// Definitions are user-authored, not guide Markdown. Keep their line breaks
// and separate the next warning or definition from an unterminated body.
func (o *output) agentDefinition(agent opencode.RenderedAgent) {
	if o.rich {
		o.title(2, bold, agent.Name)
	} else {
		fmt.Fprintf(o, "--- %s ---\n", terminalText(agent.Name))
	}
	o.literal(agent.Content)
	if o.rich && agent.Content != "" && !strings.HasSuffix(agent.Content, "\n") {
		o.WriteByte('\n')
	}
}
