package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"harness-sync/internal/handoff"
	"harness-sync/internal/prompt"
)

var assistantNames = []string{"opencode", "claude-code", "codex", "pi", "grok", "antigravity", "muse", "copilot", "devin-local", "omp", "droid", "kiro"}

func chooseAssistant(ui prompt.UI, initial string) (string, error) {
	choices := make([]prompt.Choice, 0, len(assistantNames))
	index := 0
	for i, name := range assistantNames {
		if name == initial {
			index = i
		}
		cap := handoff.Inspect(name)
		label := harnessName(name)
		if !cap.CanLaunch && !cap.CanPrefill {
			label += " (manual paste)"
		}
		choices = append(choices, prompt.Choice{Label: label})
	}
	selected, err := ui.Choose("Which harness should help?", choices, index)
	if err != nil {
		return "", err
	}
	return assistantNames[selected], nil
}

func canRetrieveLocal(id string) bool {
	if id == "" {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	installed, err := exec.LookPath("hs")
	if err != nil {
		return false
	}
	a, err := os.Stat(exe)
	if err != nil {
		return false
	}
	b, err := os.Stat(installed)
	return err == nil && os.SameFile(a, b)
}

type assistAction struct{ key, label string }

func terminalName(name string) string {
	switch name {
	case "devin-local":
		return "Devin CLI"
	}
	return harnessName(name)
}

func assistActions(c handoff.Capability, method string) []assistAction {
	var actions []assistAction
	if c.CanLaunch && c.CanCopy {
		actions = append(actions, assistAction{"copy-launch", "Copy prompt and open " + terminalName(c.Harness)})
	}
	if c.CanPrefill && !c.Remote {
		actions = append(actions, assistAction{"prefill", "Open unsent draft in " + harnessName(c.Harness) + " Desktop"})
	}
	actions = append(actions, assistAction{"display", "Review diagnostic prompt"})
	if c.CanCopy {
		actions = append(actions, assistAction{"copy", "Copy prompt only"})
	}
	actions = append(actions, assistAction{"choose", "Choose another harness"}, assistAction{"exit", "Exit"})
	if method != "" {
		for i, action := range actions {
			if action.key == method {
				actions[0], actions[i] = actions[i], actions[0]
				break
			}
		}
	}
	return actions
}

func displayAssist(out io.Writer, text string) error {
	// The single-line prompt must remain copyable. Only its display is escaped.
	if newOutput(out).tty {
		text = terminalText(text)
	}
	_, err := fmt.Fprintln(out, text)
	return err
}

func copyAssist(out io.Writer, copyPrompt func(string) (bool, error), text string) (bool, error) {
	confirmed, err := copyPrompt(text)
	if err != nil {
		return false, err
	}
	if !confirmed {
		message(out, warning, "Clipboard forwarding requested; delivery unconfirmed.")
		return false, nil
	}
	message(out, success, "Diagnostic prompt copied.")
	return true, nil
}

func assistCapability(name string) handoff.Capability {
	c := handoff.Inspect(name)
	if c.Remote {
		if remote, err := c.EnableClientForwarding(); err == nil {
			return remote
		}
		c.CanCopy = false
		c.Clipboard = ""
		if c.CanLaunch {
			c.Reason = "Remote clipboard delivery unavailable. Use display and manual paste."
		}
	}
	return c
}

type assistSession struct {
	handoff.Capability
	copyPrompt func(string) (bool, error)
	launch     func(string) (bool, error)
}

func assistMenu(out io.Writer, ui prompt.UI, a *assistance, name, method string, customState bool) error {
	return runAssistMenu(out, ui, *a, name, method, customState, func(name string) assistSession {
		c := assistCapability(name)
		return assistSession{c, c.Copy, c.Launch}
	})
}

func runAssistMenu(out io.Writer, ui prompt.UI, a assistance, name, method string, customState bool, inspect func(string) assistSession) error {
	if ui == nil {
		return fmt.Errorf("interactive assistance requires a terminal")
	}
	if customState || !canRetrieveLocal(a.ID) {
		a.ID = ""
	}
	text := a.text(false)
	for {
		c := inspect(name)
		actions := assistActions(c.Capability, method)
		choices := make([]prompt.Choice, 0, len(actions))
		for _, action := range actions {
			choices = append(choices, prompt.Choice{Label: action.label})
		}
		o := newOutput(out)
		scope := "Local report ID"
		if a.ID == "" {
			scope = "Sanitized summary"
		}
		o.line("")
		o.heading("Harness Assist", scope, info)
		if c.Forward {
			o.styled(warning, "  Copy requests the SSH client clipboard (OSC 52); delivery is unconfirmed.")
		}
		if c.CanLaunch && c.CanCopy {
			o.line("  Open from home: %s", o.path(c.Launcher))
		} else if name != "" {
			o.styled(warning, "  %s: %s", harnessName(name), c.Reason)
		}
		o.line("")
		if err := o.flush(out); err != nil {
			return err
		}
		choice, err := ui.Choose("How would you like to proceed?", choices, 0)
		if err != nil {
			return err
		}
		action := actions[choice].key
		switch action {
		case "choose":
			name, err = chooseAssistant(ui, name)
			if err != nil {
				return err
			}
			continue
		case "display":
			if err = displayAssist(out, text); err != nil {
				return err
			}
			method = ""
			continue
		case "exit":
			return nil
		}
		draft := ""
		if action == "prefill" {
			draft = text
		} else {
			_, e := copyAssist(out, c.copyPrompt, text)
			if e != nil {
				message(out, failure, "Clipboard unavailable. No harness opened.")
				_ = displayAssist(out, text)
				return e
			}
			if action == "copy" {
				return nil
			}
			message(out, info, "Paste into the empty prompt, review it and press Enter yourself.")
		}
		foreground, e := c.launch(draft)
		if e != nil {
			if action == "copy-launch" {
				message(out, failure, "Launch failed. The clipboard request was already made.")
			} else {
				message(out, failure, "Draft launch failed. No automatic clipboard fallback.")
			}
			_ = displayAssist(out, text)
			return e
		}
		if foreground && a.ID != "" {
			yes, e := ui.Confirm("Run a new read-only hs doctor check for the saved default?")
			if e != nil {
				return e
			}
			if yes {
				_ = diagnosticCommand("doctor", nil, out, out, nil)
			}
		}
		return nil
	}
}

func assistMethod(c handoff.Capability) string {
	var choices []string
	if c.CanLaunch && c.CanCopy {
		choices = append(choices, "copy and launch")
	} else if c.CanCopy {
		choices = append(choices, "copy only")
	}
	if c.CanPrefill {
		choices = append(choices, "unsent draft")
	}
	if len(choices) == 0 {
		return "display only"
	}
	return strings.Join(choices, ", ")
}
