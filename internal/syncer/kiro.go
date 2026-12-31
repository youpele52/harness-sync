package syncer

import (
	"fmt"
	"path/filepath"

	"harness-sync/internal/inspection"
	"harness-sync/internal/plan"
)

// A forward batch has one Kiro collection. Undo ranges can span several
// different custom roots. Only that target's serial worker changes its set.
type kiroGuard struct {
	dir, first string
	profiles   inspection.KiroProfiles
}

func (b *batch) checkKiro(t inspection.Target, agents string, wanted []plan.DesiredOutput) error {
	if t.Name != "kiro" {
		return nil
	}
	var paths []string
	for _, d := range wanted {
		paths = append(paths, d.Destination)
	}
	for _, op := range b.report.Operations {
		if op.Target == t.Name && op.Kind == "file" && op.Action == "remove" {
			paths = append(paths, op.Destination)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	snapshot, conflicts, err := inspection.ScanKiroProfiles(agents, paths)
	if err != nil {
		return err
	}
	b.report.Conflicts = append(b.report.Conflicts, conflicts...)
	if len(conflicts) != 0 {
		return nil
	}
	for _, path := range paths {
		if snapshot.Members[path] != b.observed[path] {
			return fmt.Errorf("Kiro destination changed during planning: %s", path)
		}
	}
	// A reviewed diff can be applied by a later invocation. Keep all rival
	// identities in that projection as well as the per-batch guard.
	if b.Projection != nil || b.Reviewed != nil {
		for path, item := range snapshot.Members {
			if item.Exists {
				b.observed[path] = item
			}
		}
	}
	b.kiro = &kiroGuard{agents, paths[0], snapshot}
	return nil
}

func (b *batch) verifyKiro() error { return b.kiro.verify(plan.ObservedOutput{}) }

func (b *batch) profileGuard(op plan.Intent) *kiroGuard {
	if op.Target == "kiro" && op.Kind == "file" {
		return b.kiro
	}
	return nil
}

// createdDir binds a missing collection once, immediately after mkdir.
func (g *kiroGuard) createdDir() error {
	if g == nil || g.profiles.Identity != "" {
		return nil
	}
	profiles, _, err := inspection.ScanKiroProfiles(g.dir, nil)
	if err != nil || profiles.Identity == "" || len(profiles.Members) != 0 {
		return fmt.Errorf("Kiro collection changed during creation: %s", g.dir)
	}
	g.profiles = profiles
	return nil
}

func (g *kiroGuard) set(path string, value plan.ObservedOutput) {
	if g == nil {
		return
	}
	if value.Exists {
		g.profiles.Members[path] = value
	} else {
		delete(g.profiles.Members, path)
	}
}

func (g *kiroGuard) verify(stage plan.ObservedOutput) error {
	if g == nil {
		return nil
	}
	if err := directory(g.dir, false); err != nil {
		return err
	}
	now, _, err := inspection.ScanKiroProfiles(g.dir, nil)
	if err != nil {
		return fmt.Errorf("Kiro alternatives for %s: %w", g.first, err)
	}
	if now.Identity != g.profiles.Identity {
		return fmt.Errorf("Kiro collection changed: %s", g.dir)
	}
	if stage.Exists {
		path := stage.Object.Destination
		observed, err := observe(path, false)
		if err != nil || observed != stage {
			return fmt.Errorf("Kiro stage changed: %s", path)
		}
		delete(now.Members, path)
	}
	for path, item := range now.Members {
		if old, ok := g.profiles.Members[path]; !ok || old != item {
			return fmt.Errorf("Kiro collection changed for %s: %s", g.first, path)
		}
	}
	if len(now.Members) != len(g.profiles.Members) {
		for path := range g.profiles.Members {
			if _, ok := now.Members[path]; !ok {
				return fmt.Errorf("Kiro collection changed for %s: missing %s", g.first, path)
			}
		}
	}
	return nil
}

type inverseGuards map[string]*kiroGuard

func guardInverse(ops []plan.Intent) (inverseGuards, error) {
	var directories map[string][]string
	for _, op := range ops {
		if op.Target != "kiro" || op.Kind != "file" {
			continue
		}
		if directories == nil {
			directories = make(map[string][]string)
		}
		dir := filepath.Dir(op.Destination)
		directories[dir] = append(directories[dir], op.Destination)
	}
	if directories == nil {
		return nil, nil
	}
	guards := make(inverseGuards, len(directories))
	for dir, paths := range directories {
		if err := directory(dir, false); err != nil {
			return nil, err
		}
		snapshot, conflicts, err := inspection.ScanKiroProfiles(dir, paths)
		if err != nil {
			return nil, err
		}
		if len(conflicts) != 0 {
			return nil, fmt.Errorf("%s: %s; preserve recovery evidence", conflicts[0].Destination, conflicts[0].Reason)
		}
		guards[dir] = &kiroGuard{dir, paths[0], snapshot}
	}
	return guards, nil
}

func (guards inverseGuards) verify() error {
	for _, g := range guards {
		if err := g.verify(plan.ObservedOutput{}); err != nil {
			return err
		}
	}
	return nil
}
