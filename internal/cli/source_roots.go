package cli

import (
	"fmt"
	"os"
	"path/filepath"
)

func resolveCodexRoot(explicit string) (string, error) {
	if explicit != "" {
		return filepath.Abs(explicit)
	}
	if config := os.Getenv("CODEX_HOME"); config != "" {
		if !filepath.IsAbs(config) {
			return "", fmt.Errorf("CODEX_HOME must be absolute")
		}
		return filepath.Clean(config), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Abs(filepath.Join(home, ".codex"))
}

func resolvePiRoot(explicit string) (string, error) {
	if explicit != "" {
		return filepath.Abs(explicit)
	}
	if config := os.Getenv("PI_CODING_AGENT_DIR"); config != "" {
		if !filepath.IsAbs(config) {
			return "", fmt.Errorf("PI_CODING_AGENT_DIR must be absolute")
		}
		return filepath.Clean(config), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Abs(filepath.Join(home, ".pi", "agent"))
}

func resolveClaudeRoot(explicit string) (string, error) {
	if explicit != "" {
		return filepath.Abs(explicit)
	}
	if config := os.Getenv("CLAUDE_CONFIG_DIR"); config != "" {
		if !filepath.IsAbs(config) {
			return "", fmt.Errorf("CLAUDE_CONFIG_DIR must be absolute")
		}
		return filepath.Clean(config), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Abs(filepath.Join(home, ".claude"))
}
