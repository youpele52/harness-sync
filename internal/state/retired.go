package state

import (
	"fmt"
	"slices"
)

type retiredHarness struct{ name, use string }

// Old records may still name these. They are never valid as new choices.
var retired = map[string]retiredHarness{
	"cursor": {"Cursor", "grok"},
	"gemini": {"Gemini CLI", "antigravity or muse"},
}

// RetiredNames lists the harnesses hs no longer supports, in a stable order.
func RetiredNames() []string {
	names := make([]string, 0, len(retired))
	for name := range retired {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func Retired(name string) bool { return retired[name].name != "" }

// RetiredDisplayName is empty unless name is a retired harness.
func RetiredDisplayName(name string) string { return retired[name].name }

// RetiredError explains what to use instead. It is nil for other names.
func RetiredError(name string) error {
	r, ok := retired[name]
	if !ok {
		return nil
	}
	return fmt.Errorf("%s is no longer supported. Use %s instead.", r.name, r.use)
}

// Known accepts active and retired names. Use it only to read old records.
func Known(name string) bool { return Active(name) || Retired(name) }

// Active accepts only names that may be chosen, detected or saved today.
func Active(name string) bool {
	switch name {
	case "opencode", "claude-code", "codex", "pi", "grok", "antigravity", "muse", "copilot", "devin-local", "omp", "droid", "kiro":
		return true
	}
	return false
}

func checkActive(name string) error {
	if err := RetiredError(name); err != nil {
		return err
	}
	if !Active(name) {
		return fmt.Errorf("unknown source %q", name)
	}
	return nil
}
