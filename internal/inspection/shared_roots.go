package inspection

import (
	"fmt"
	"path/filepath"

	"harness-sync/internal/plan"
)

// SharedRoots treats a path that cannot be resolved as shared.
func SharedRoots(a, b string) bool { return plan.CheckOverlaps([]string{a}, []string{b}) != nil }

// CheckSharedRoots refuses Pi and omp in one run when they use the same
// folder. PI_CODING_AGENT_DIR applies to both.
func CheckSharedRoots(source string, sourceRoots []string, targets []Target) error {
	roots := map[string]string{}
	if len(sourceRoots) > 0 {
		roots[source] = sourceRoots[0]
	}
	for _, target := range targets {
		roots[target.Name] = target.Root
	}
	pi, omp := roots["pi"], roots["omp"]
	if pi == "" || omp == "" || !SharedRoots(pi, omp) {
		return nil
	}
	where := "both use " + omp
	if filepath.Clean(pi) != filepath.Clean(omp) {
		where = fmt.Sprintf("use overlapping folders (%s and %s)", pi, omp)
	}
	return fmt.Errorf("Pi and Oh My Pi %s. Give omp its own folder with OMP_PROFILE.", where)
}
