package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"harness-sync/internal/plan"
)

func resolveNativeRoot(harness, explicit string) (string, error) {
	if explicit != "" && harness != "kiro" {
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
	case "droid":
		return filepath.Join(home, ".factory"), nil
	case "kiro":
		return resolveKiroRoot(home, explicit)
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

func resolveKiroRoot(home, explicit string) (string, error) {
	root, label := explicit, "explicit Kiro root"
	if root == "" {
		if os.Getenv("KIRO_AGENT_CONFIG_DIR") != "" {
			return "", fmt.Errorf("unset KIRO_AGENT_CONFIG_DIR or specify an explicit Kiro root; import into a saved Kiro default requires unsetting it")
		}
		root, label = os.Getenv("KIRO_HOME"), "KIRO_HOME"
		if root == "" {
			root, label = filepath.Join(home, ".kiro"), "default Kiro root"
		}
		if !filepath.IsAbs(root) {
			return "", fmt.Errorf("KIRO_HOME must be absolute")
		}
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	resolved, err := plan.ResolvePath(root)
	if err != nil {
		return "", fmt.Errorf("%s cannot be resolved: %w", label, err)
	}
	resolvedHome, err := plan.ResolvePath(home)
	if err != nil {
		return "", fmt.Errorf("cannot verify %s against home: %w", label, err)
	}
	if unsafeKiroRoot(root, home) || unsafeKiroRoot(resolved, resolvedHome) {
		return "", fmt.Errorf("%s must not be a filesystem root, home or an ancestor of home", label)
	}
	return root, nil
}

func unsafeKiroRoot(root, home string) bool {
	root = pathKey(root)
	if filepath.Dir(root) == root {
		return true
	}
	rel, err := filepath.Rel(root, pathKey(home))
	return err == nil && filepath.IsLocal(rel)
}
