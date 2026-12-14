package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// piComparablePath resolves only absolute and current-user home paths. Relative
// or variable-based Pi paths remain unverified rather than being guessed.
func piComparablePath(raw string) (string, bool, error) {
	if raw == "" || strings.ContainsAny(raw, "$%") {
		return "", false, nil
	}
	value := raw
	if raw == "~" || strings.HasPrefix(raw, "~/") || (runtime.GOOS == "windows" && strings.HasPrefix(raw, `~\`)) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false, err
		}
		if raw == "~" {
			value = home
		} else {
			suffix := raw[2:]
			if runtime.GOOS == "windows" {
				suffix = strings.ReplaceAll(suffix, `\`, "/")
			}
			value = filepath.Join(home, filepath.FromSlash(suffix))
		}
	} else if !filepath.IsAbs(raw) {
		return "", false, nil
	}
	resolved, err := ResolvePath(filepath.Clean(value))
	if err != nil {
		return "", false, err
	}
	return resolved, true, nil
}

func equivalentPiSetting(raw, desired string) (bool, bool, error) {
	left, known, err := piComparablePath(raw)
	if err != nil || !known {
		return false, known, err
	}
	right, known, err := piComparablePath(desired)
	if err != nil {
		return false, false, err
	}
	if !known {
		return false, false, fmt.Errorf("desired Pi skill path cannot be resolved")
	}
	if left == right {
		return true, true, nil
	}
	if (runtime.GOOS == "darwin" || runtime.GOOS == "windows") && strings.EqualFold(left, right) {
		leftInfo, leftErr := os.Stat(left)
		rightInfo, rightErr := os.Stat(right)
		if leftErr != nil || rightErr != nil {
			return false, false, fmt.Errorf("case-variant Pi skill paths cannot be verified")
		}
		return os.SameFile(leftInfo, rightInfo), true, nil
	}
	return false, true, nil
}

// EquivalentPiSetting compares Pi discovery paths without modifying settings.
func EquivalentPiSetting(raw, desired string) (bool, bool, error) {
	return equivalentPiSetting(raw, desired)
}
