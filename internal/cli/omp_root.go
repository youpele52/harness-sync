package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"harness-sync/internal/securefs"
)

const defaultRootOrigin = "default candidate"

var (
	ompProfile        = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	ompReservedDevice = regexp.MustCompile(`^(?:con|prn|aux|nul|com[0-9]|lpt[0-9])(?:\..*)?$`)
	ompAgentDirLine   = regexp.MustCompile(`(?:^|[\r\n])(?:\x{FEFF})?[ \t]*(?:export[ \t]+)?(?:PI|OMP)_CODING_AGENT_DIR[ \t]*[=:]`)
)

// ompProfileName returns "" for the default profile.
func ompProfileName(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "default" {
		return "", nil
	}
	if !ompProfile.MatchString(value) || strings.HasSuffix(value, ".") || ompReservedDevice.MatchString(value) {
		return "", fmt.Errorf("invalid omp profile name")
	}
	return value, nil
}

// resolveOmpRoot follows omp's own directory rules (packages/utils/src/dirs.ts).
// Callers handle an explicit root first. On error the directory is only the displayed default.
func resolveOmpRoot(home string) (dir, origin string, err error) {
	invalid := func(name string, err error) (string, string, error) {
		return filepath.Join(home, ".omp", "agent"), "invalid environment override: " + name, err
	}
	config, origin := ".omp", defaultRootOrigin
	if value := os.Getenv("PI_CONFIG_DIR"); value != "" {
		if filepath.VolumeName(value) != "" {
			return invalid("PI_CONFIG_DIR", fmt.Errorf("PI_CONFIG_DIR must be relative to your home directory"))
		}
		config, origin = value, "environment candidate: PI_CONFIG_DIR"
	}
	profileEnv := "OMP_PROFILE"
	value, defined := os.LookupEnv(profileEnv)
	if !defined {
		profileEnv = "PI_PROFILE"
		value = os.Getenv(profileEnv)
	}
	profile, err := ompProfileName(value)
	if err != nil {
		return invalid(profileEnv, fmt.Errorf("%s: %w", profileEnv, err))
	}
	profileDir := func(name string) string { return filepath.Join(home, config, "profiles", name, "agent") }
	if profile != "" {
		return profileDir(profile), "environment candidate: " + profileEnv, nil
	}
	if value := os.Getenv("PI_CODING_AGENT_DIR"); value != "" {
		// omp ignores a value left over from a named profile.
		if name, err := ompProfileName(os.Getenv("PI_PROFILE")); err != nil || name == "" || value != profileDir(name) {
			if !filepath.IsAbs(value) {
				return invalid("PI_CODING_AGENT_DIR", fmt.Errorf("PI_CODING_AGENT_DIR must be absolute"))
			}
			return filepath.Clean(value), "environment candidate: PI_CODING_AGENT_DIR", nil
		}
	}
	return filepath.Join(home, config, "agent"), origin, nil
}

// ompEnvWarnings checks whether omp's own .env files may move its folder. It
// never keeps or reports the value.
func ompEnvWarnings(home, agentDir, origin string) []string {
	if origin != defaultRootOrigin && origin != "environment candidate: PI_CONFIG_DIR" || os.Getenv("PI_CODING_AGENT_DIR") != "" {
		return nil
	}
	var warnings []string
	seen := map[string]bool{}
	for _, dir := range []string{home, filepath.Dir(agentDir), agentDir} {
		file := filepath.Join(dir, ".env")
		if seen[file] {
			continue
		}
		seen[file] = true
		if _, err := os.Lstat(file); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		data, err := readEnvFile(dir)
		if err != nil {
			warnings = append(warnings, file+" could not be checked; omp may use a different folder if it sets PI_CODING_AGENT_DIR")
		} else if ompAgentDirLine.Match(data) {
			warnings = append(warnings, file+" sets the agent directory; omp may use a different folder. Use --target-root-for omp=DIR to choose it")
		}
	}
	return warnings
}

func readEnvFile(dir string) ([]byte, error) {
	root, err := securefs.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	parent, err := securefs.OpenParentNoFollow(root, ".env")
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	return parent.ReadRegular(64 << 10)
}
