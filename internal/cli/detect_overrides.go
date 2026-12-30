package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"harness-sync/internal/pathcheck"
)

type rootOverrides map[string]string

func (roots *rootOverrides) String() string { return "HARNESS=ABSOLUTE_DIR" }

func (roots *rootOverrides) Set(value string) error {
	name, dir, ok := strings.Cut(value, "=")
	if !ok || !filepath.IsAbs(dir) {
		return fmt.Errorf("expected HARNESS=ABSOLUTE_DIR")
	}
	switch name {
	case "opencode", "claude-code", "codex", "pi", "cursor", "gemini", "copilot", "devin-local", "omp":
	default:
		return fmt.Errorf("unknown harness %q", name)
	}
	if name == "devin-local" {
		if err := pathcheck.RejectLegacyDevinRoot(dir); err != nil {
			return err
		}
	}
	if *roots == nil {
		*roots = rootOverrides{}
	}
	if _, exists := (*roots)[name]; exists {
		return fmt.Errorf("duplicate root override for %q", name)
	}
	(*roots)[name] = filepath.Clean(dir)
	return nil
}
