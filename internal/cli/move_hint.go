package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"harness-sync/internal/inspection"
	"harness-sync/internal/model"
	"harness-sync/internal/plan"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

var (
	errOnlyManaged = errors.New("contains only managed or linked definitions; select an independent source")
	errSameDefault = errors.New("import needs a different saved default; use hs source set")
)

// hintedError keeps the original error and its text, and adds a way forward.
type hintedError struct {
	error
	hint string
}

func (e hintedError) Error() string { return e.error.Error() + ". " + e.hint }
func (e hintedError) Unwrap() error { return e.error }

// errorLines gives a hint its own line in a report.
func errorLines(err error) []string {
	var hinted hintedError
	if errors.As(err, &hinted) {
		return []string{hinted.error.Error(), hinted.hint}
	}
	return []string{err.Error()}
}

// sourceHint covers a source that cannot be used as it is.
func sourceHint(err error, source, dir string) error {
	next, from, to := retiredOriginals(dir)
	if next == "" {
		return err
	}
	missing := false
	if source == next && errors.Is(err, os.ErrNotExist) {
		_, statErr := os.Lstat(to)
		missing = errors.Is(statErr, os.ErrNotExist)
	}
	if !missing && !errors.Is(err, errOnlyManaged) {
		return err
	}
	return withMove(err, dir, next, from, to)
}

// importHint covers an import of the user's own items from the old folder.
func importHint(err error, dir, root string) error {
	if err == nil || root == "" || !errors.Is(err, syncer.ErrImportOverManaged) && !errors.Is(err, plan.ErrOverlap) && !errors.Is(err, errSameDefault) {
		return err
	}
	next, from, to := retiredOriginals(dir)
	if absolute, absErr := filepath.Abs(root); next == "" || absErr != nil || pathKey(absolute) != pathKey(from) {
		return err
	}
	return withMove(err, dir, next, from, to)
}

// retiredOriginals finds the folder of a retired harness that was the last or
// saved source, and the folder of the harness that reads the same files.
func retiredOriginals(dir string) (next, from, to string) {
	m, err := savedManifest(dir)
	if err != nil {
		return "", "", ""
	}
	pref, err := state.ReadPreference(dir)
	if err != nil {
		return "", "", ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", ""
	}
	old := pref.Source
	if m != nil && state.Retired(m.LastAppliedSource) && len(m.LastAppliedRoots) > 0 {
		old, from = m.LastAppliedSource, m.LastAppliedRoots[0].Path
	}
	switch old {
	case "cursor":
		next = "grok"
	case "gemini":
		next = "antigravity"
		if base := os.Getenv("GEMINI_CLI_HOME"); from == "" && filepath.IsAbs(base) {
			from = filepath.Join(base, ".gemini")
		}
	default:
		return "", "", ""
	}
	if from == "" {
		from = filepath.Join(home, "."+old)
	}
	to, err = resolveNativeRoot(next, "")
	if err != nil || pathKey(from) == pathKey(to) {
		return "", "", ""
	}
	return next, from, to
}

// withMove adds the hint only while the old folder holds the user's own items,
// by the same rules as an import. It reads the folder and changes nothing.
func withMove(err error, dir, next, from, to string) error {
	m, readErr := savedManifest(dir)
	if readErr != nil || strings.ContainsFunc(from+to, unicode.IsControl) {
		return err
	}
	var q inspection.Request
	skip := skipManaged(m, true, func(string, bool) {})
	if inspectSelected(&preview{}, next, inventoryOptions{Root: from, StateRoot: dir, SyncInput: &q, Skip: skip}) != nil {
		return err
	}
	inFolder := func(name string) bool {
		return slices.ContainsFunc(q.Issues, func(issue model.Issue) bool { return strings.HasPrefix(issue.Path, name+"/") })
	}
	var names []string
	if len(q.Portability.Shared)+len(q.Portability.Excluded) > 0 || inFolder("skills") {
		names = append(names, "skills")
	}
	if len(q.Agents) > 0 || inFolder("agents") {
		names = append(names, "agents")
	}
	if len(names) == 0 {
		return err
	}
	var exists []string
	for _, name := range names {
		if _, statErr := os.Lstat(filepath.Join(to, name)); !errors.Is(statErr, os.ErrNotExist) {
			exists = append(exists, name)
		}
	}
	quoted := func(names []string) string { return "`" + strings.Join(names, "` and `") + "`" }
	hint := fmt.Sprintf("Your own %s are still in %s. To keep them as your source, move %s from there to %s and run hs source set %s.", strings.Join(names, " and "), from, quoted(names), to, next)
	if len(exists) > 0 {
		hint += fmt.Sprintf(" %s already has %s, so move the items inside one by one.", to, quoted(exists))
	}
	return hintedError{err, hint + ` The README has the steps under "If Cursor or Gemini CLI was your default source".`}
}
