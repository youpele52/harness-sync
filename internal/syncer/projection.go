package syncer

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"

	"harness-sync/internal/inspection"
	"harness-sync/internal/plan"
	"harness-sync/internal/skillcopy"
)

// A projection stays in memory: it can contain prompts and private asset paths.
type Projection struct {
	Desired    map[string]plan.DesiredOutput
	Input      inspection.Request
	Payload    map[string][]byte
	Copies     map[string]skillcopy.Source
	Observed   map[string]plan.ObservedOutput
	operations []plan.Intent
	conflicts  []plan.IntentConflict
	prior      plan.ObservedOutput
	skills     *plan.SkillSnapshot
}

func (b *batch) project() error {
	p := Projection{b.desired, b.Input, b.payload, b.copies, b.observed, slices.Clone(b.report.Operations), slices.Clone(b.report.Conflicts), b.prior, b.skills}
	if b.Projection != nil {
		*b.Projection = p
	}
	if b.Reviewed == nil {
		return nil
	}
	if !reflect.DeepEqual(*b.Reviewed, p) || b.Switch || b.Migrate || b.Bootstrap || b.Input.Prune || b.ImportInto != "" {
		return fmt.Errorf("reviewed scope or plan changed; preview again")
	}
	for _, c := range p.conflicts {
		if c.Reason != "destination is unowned or ownership has drifted" && c.Reason != "stale object ownership has drifted" {
			return fmt.Errorf("cannot skip %s", c.Reason)
		}
		for _, op := range p.operations {
			if key(op.Destination) == key(c.Destination) {
				return fmt.Errorf("conflicting operation cannot be skipped")
			}
		}
	}
	// BuildIntents never creates operations for conflicting paths. Keep their
	// observations for revalidation and leave all existing ownership intact.
	b.report.Conflicts = nil
	return nil
}

func (p Projection) ReadBefore(path string) ([]byte, error) {
	before, ok := p.Observed[path]
	if !ok {
		return nil, fmt.Errorf("not inspected")
	}
	if !before.Exists {
		return nil, nil
	}
	if before.Object.Kind != "file" {
		return nil, fmt.Errorf("not a regular file; links are not followed")
	}
	if err := directory(filepath.Dir(path), false); err != nil {
		return nil, err
	}
	data, err := readFile(path)
	if err != nil || digest(data) != before.Object.ContentSHA256 {
		return nil, fmt.Errorf("unreadable or changed since inspection")
	}
	return data, nil
}
