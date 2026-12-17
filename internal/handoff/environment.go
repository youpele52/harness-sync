package handoff

import (
	"os"
	"strings"
)

// launcherEnvironment replaces inherited working-directory metadata so child
// tools cannot mistake the old project directory for their new home cwd.
func launcherEnvironment(home string) []string {
	env := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, "PWD") || strings.EqualFold(name, "HS_ASSIST_ACTIVE") {
			continue
		}
		env = append(env, entry)
	}
	return append(env, "PWD="+home, "HS_ASSIST_ACTIVE=1")
}
