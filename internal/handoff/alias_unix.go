//go:build !windows

package handoff

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

var managedVersion = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,127}$`)

func trustedTerminal(name string) (string, error) {
	switch name {
	case "claude", "pi", "cursor-agent", "devin":
		home, err := effectiveHomeLookup()
		if err == nil && filepath.IsAbs(home) {
			origin := filepath.Join(home, ".local", "bin", name)
			if info, err := os.Lstat(origin); err == nil && info.Mode()&os.ModeSymlink != 0 {
				if target, ok := resolveManagedAlias(home, name, origin); ok && pinLauncher(target) {
					return target, nil
				}
				return "", fmt.Errorf("untrusted managed launcher %q", name)
			}
		}
	case "opencode", "codex", "gemini", "copilot", "omp":
	default:
		return "", fmt.Errorf("unknown terminal launcher %q", name)
	}
	return trustedLauncher(name)
}

func managedLink(path string) (string, bool) {
	if inCurrentProject(path) || !trustedDirectory(filepath.Dir(path)) {
		return "", false
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 || !safeOwner(info) {
		return "", false
	}
	target, err := os.Readlink(path)
	if err != nil {
		return "", false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return filepath.Clean(target), true
}

// Pin and execute the checked file, never the mutable installer link.
func resolveManagedAlias(home, name, origin string) (string, bool) {
	link, ok := managedLink(origin)
	if !ok {
		return "", false
	}
	share := filepath.Join(home, ".local", "share")
	switch name {
	case "claude":
		return link, versionUnder(link, filepath.Join(share, "claude", "versions"))
	case "pi":
		return link, link == filepath.Join(home, ".pi", "agent", "bin", "pi")
	case "cursor-agent":
		return link, filepath.Base(link) == name && versionUnder(filepath.Dir(link), filepath.Join(share, name, "versions"))
	case "devin":
		versions := filepath.Join(share, "devin", "cli", "_versions")
		current := filepath.Join(versions, "current")
		if link != filepath.Join(current, "bin", name) {
			return "", false
		}
		version, ok := managedLink(current)
		if ok && versionUnder(version, versions) {
			return filepath.Join(version, "bin", name), true
		}
	}
	return "", false
}

func versionUnder(path, root string) bool {
	return filepath.Dir(path) == root && managedVersion.MatchString(filepath.Base(path))
}
