package legacy

import (
	"os"
	"path/filepath"

	"harness-sync/internal/plan"
)

// Only inspect known current names. Do not enumerate unrelated private files.
func (r *Report) checkUnrecorded(root *os.Root, rel, harness, kind, id string) {
	missing, err := plan.MissingParents(root, rel)
	if err == nil {
		if len(missing) > 0 {
			return
		}
		got, readErr := observe(root, rel)
		if readErr == nil && got.Kind == "absent" {
			return
		}
	}
	e := Entry{Harness: harness, Kind: kind, Name: id, Path: filepath.Join(root.Name(), filepath.FromSlash(rel))}
	r.add(e, "conflict", "unrecorded destination is occupied or cannot be verified; leave untouched")
}
