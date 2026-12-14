package plan

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// SkillLinkIntents computes candidate directory-link destinations only. The
// caller must inventory and validate all supporting assets, perform native
// capability checks and complete ownership/precondition preflight. It does not
// authorize writes or implement Windows copy fallback.
func SkillLinkIntents(sourceSkills, targetSkills string, names []string) ([]DesiredOutput, error) {
	if !filepath.IsAbs(sourceSkills) || !filepath.IsAbs(targetSkills) {
		return nil, fmt.Errorf("skill roots must be absolute")
	}
	sourceSkills, targetSkills = filepath.Clean(sourceSkills), filepath.Clean(targetSkills)
	if err := CheckOverlaps([]string{sourceSkills}, []string{targetSkills}); err != nil {
		return nil, err
	}
	ordered := append([]string{}, names...)
	sort.Strings(ordered)
	seen := map[string]bool{}
	result := make([]DesiredOutput, 0, len(ordered))
	for _, name := range ordered {
		if !portableName.MatchString(name) {
			return nil, fmt.Errorf("nonportable skill name %q", name)
		}
		key := name
		if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
			key = strings.ToLower(name)
		}
		if seen[key] {
			return nil, fmt.Errorf("duplicate or colliding skill name %q", name)
		}
		seen[key] = true
		result = append(result, DesiredOutput{Destination: filepath.Join(targetSkills, name), Kind: "link", Value: filepath.Join(sourceSkills, name)})
	}
	return result, nil
}
