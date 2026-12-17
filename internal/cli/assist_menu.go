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

var assistantNames = []string{"opencode", "claude-code", "codex", "pi", "cursor", "gemini", "copilot", "devin-local"}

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

func assistActions(c handoff.Capability, method string, portable bool) []assistAction {
	var actions []assistAction
	name := harnessName(c.Harness)
	copyLabel := "Copy prompt"
	if c.Forward {
		copyLabel = "Request client clipboard copy"
	}
	if c.CanPrefill && !portable && !c.Remote {
		actions = append(actions, assistAction{"prefill", "Open unsent draft in " + name})
	}
	if c.CanLaunch && c.CanCopy {
		actions = append(actions, assistAction{"copy-launch", copyLabel + " and open " + name})
	}
	actions = append(actions, assistAction{"display", "Display diagnostic prompt"})
	if c.CanCopy {
		actions = append(actions, assistAction{"copy", copyLabel + " only"})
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
	_, err := fmt.Fprintln(out, text)
	return err
}

func copyAssist(out io.Writer, c handoff.Capability, text string) (bool, error) {
	if !c.CanCopy {
		return false, fmt.Errorf("no supported clipboard provider")
	}
	confirmed, err := c.Copy(text)
	if err != nil {
		return false, err
	}
	if !confirmed {
		fmt.Fprintln(out, "Clipboard forwarding requested; delivery unconfirmed.")
		return false, nil
	}
	fmt.Fprintln(out, "Diagnostic prompt copied.")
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
		c.Reason = "Remote clipboard delivery unavailable. Use display and manual paste."
	}
	return c
}

func assistMenu(out io.Writer, ui prompt.UI, a *assistance, name, method string, portable bool) error {
	if ui == nil {
		return fmt.Errorf("interactive assistance requires a terminal")
	}
	portable = portable || !canRetrieveLocal(a.ID)
	for {
		c := assistCapability(name)
		actions := assistActions(c, method, portable)
		choices := make([]prompt.Choice, 0, len(actions))
		for _, action := range actions {
			choices = append(choices, prompt.Choice{Label: action.label})
		}
		o := newOutput(out)
		scope := "Local report ID"
		if portable {
			scope = "Portable summary (review before sharing)"
		}
		o.line("Harness Assist   %s", scope)
		if c.CanLaunch && (c.CanCopy || c.CanPrefill) {
			o.line("Open from home: %s", o.path(c.Launcher))
		} else if name != "" {
			o.line("%s: %s", harnessName(name), c.Reason)
		}
		if err := o.flush(out); err != nil {
			return err
		}
		choice, err := ui.Choose("How would you like to proceed?", choices, 0)
		if err != nil {
			return err
		}
		action := actions[choice].key
		text := a.text(portable)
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
		if portable {
			if err = displayAssist(out, text); err != nil {
				return err
			}
			ok, err := ui.Confirm("Share this sanitized summary using the selected action?")
			if err != nil {
				return err
			}
			if !ok {
				return prompt.ErrCanceled
			}
		}
		draft := ""
		if action == "prefill" {
			draft = text
		} else {
			confirmed, e := copyAssist(out, c, text)
			if e != nil {
				fmt.Fprintln(out, "Clipboard unavailable. No harness opened.")
				_ = displayAssist(out, text)
				return e
			}
			if !confirmed {
				_ = displayAssist(out, text)
				if action != "copy" {
					ok, e := ui.Confirm("Open the empty terminal harness anyway?")
					if e != nil {
						return e
					}
					if !ok {
						return prompt.ErrCanceled
					}
				}
			}
			if action == "copy" {
				return nil
			}
			fmt.Fprintln(out, "Paste into the empty prompt, review it and press Enter yourself.")
		}
		foreground, e := c.Launch(draft)
		if e != nil {
			if action == "copy-launch" {
				fmt.Fprintln(out, "Launch failed. The clipboard request was already made.")
			} else {
				fmt.Fprintln(out, "Draft launch failed. No automatic clipboard fallback.")
			}
			_ = displayAssist(out, text)
			return e
		}
		if foreground && !portable {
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
	if c.CanPrefill {
		choices = append(choices, "unsent draft")
	}
	if c.CanLaunch && c.CanCopy {
		choices = append(choices, "copy and launch")
	} else if c.CanCopy {
		choices = append(choices, "copy only")
	}
	if len(choices) == 0 {
		return "display only"
	}
	return strings.Join(choices, ", ")
}
