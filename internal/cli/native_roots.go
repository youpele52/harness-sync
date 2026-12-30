package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func resolveNativeRoot(harness, explicit string) (string, error) {
	if explicit != "" {
		return filepath.Abs(explicit)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	absoluteOverride := func(name string) (string, error) {
		value := os.Getenv(name)
		if value != "" && !filepath.IsAbs(value) {
			return "", fmt.Errorf("%s must be absolute", name)
		}
		return value, nil
	}
	switch harness {
	case "omp":
		dir, _, err := resolveOmpRoot(home)
		return dir, err
	case "grok":
		base, err := absoluteOverride("GROK_HOME")
		if err != nil {
			return "", err
		}
		if base == "" {
			base = filepath.Join(home, ".grok")
		}
		return filepath.Clean(base), nil
	case "antigravity":
		return filepath.Join(home, ".gemini", "config"), nil
	case "muse":
		base, err := absoluteOverride("XDG_CONFIG_HOME")
		if err != nil {
			return "", err
		}
		if base == "" {
			base = filepath.Join(home, ".config")
		}
		return filepath.Join(base, "muse"), nil
	case "copilot":
		base, err := absoluteOverride("COPILOT_HOME")
		if err != nil {
			return "", err
		}
		if base == "" {
			base = filepath.Join(home, ".copilot")
		}
		return filepath.Clean(base), nil
	case "devin-local":
		if runtime.GOOS == "windows" {
			base, err := absoluteOverride("APPDATA")
			if err != nil {
				return "", err
			}
			if base == "" {
				return "", fmt.Errorf("APPDATA is required to resolve Devin Local user configuration")
			}
			return filepath.Join(base, "devin"), nil
		}
		return filepath.Join(home, ".config", "devin"), nil
	default:
		return "", fmt.Errorf("unsupported Markdown source %q", harness)
	}
}
