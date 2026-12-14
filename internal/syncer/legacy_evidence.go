package syncer

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"

	"harness-sync/internal/legacy"
	"harness-sync/internal/plan"
)

// inspectLegacyEvidence authorizes only records that remain stable across two
// read-only inspections. Paths come from selected roots and validated entries.
func (b *batch) inspectLegacyEvidence() (legacy.Report, map[string]plan.ObservedOutput, error) {
	manifest := filepath.Join(b.LegacyRoots.Source, ".harness-sync", "manifest.json")
	before, err := observe(manifest, false)
	if err != nil {
		return legacy.Report{}, nil, err
	}
	first := legacy.Inspect(b.LegacyRoots)
	if len(first.Errors) != 0 {
		return first, nil, errors.New(strings.Join(first.Errors, "; "))
	}
	firstEvidence, err := b.legacyGeneratedEvidence(first)
	if err != nil {
		return first, nil, err
	}
	second := legacy.Inspect(b.LegacyRoots)
	if len(second.Errors) != 0 {
		return second, nil, errors.New(strings.Join(second.Errors, "; "))
	}
	secondEvidence, err := b.legacyGeneratedEvidence(second)
	if err != nil {
		return second, nil, err
	}
	after, err := observe(manifest, false)
	if err != nil {
		return second, nil, err
	}
	if before != after || !reflect.DeepEqual(first.Entries, second.Entries) || !reflect.DeepEqual(firstEvidence, secondEvidence) {
		return second, nil, fmt.Errorf("Python ownership evidence changed during inspection")
	}
	evidence := map[string]plan.ObservedOutput{manifest: before}
	for path, item := range firstEvidence {
		evidence[path] = item
	}
	return second, evidence, nil
}

func (b *batch) legacyGeneratedEvidence(report legacy.Report) (map[string]plan.ObservedOutput, error) {
	evidence := map[string]plan.ObservedOutput{}
	for _, item := range report.Entries {
		if item.Kind != "generated" || item.Status != "candidate" && item.Status != "changed" {
			continue
		}
		observed, err := observe(item.Path, false)
		if err != nil || !observed.Exists || observed.Object.Kind != "file" {
			return nil, fmt.Errorf("Python generated evidence unavailable: %s", item.Path)
		}
		evidence[item.Path] = observed
	}
	return evidence, nil
}

// verifyLegacyEvidence is checked before backups and again immediately before
// any recognized legacy link is published over.
func (b *batch) verifyLegacyEvidence() error {
	for path, expected := range b.legacyEvidence {
		if err := b.verifyLegacyPath(path, expected); err != nil {
			return err
		}
	}
	return nil
}

func (b *batch) verifyLegacyOutput(destination string) error {
	manifest := filepath.Join(b.LegacyRoots.Source, ".harness-sync", "manifest.json")
	if expected, ok := b.legacyEvidence[manifest]; ok {
		if err := b.verifyLegacyPath(manifest, expected); err != nil {
			return err
		}
	}
	if generated := b.legacy[destination]; generated != "" {
		if expected, ok := b.legacyEvidence[generated]; ok {
			return b.verifyLegacyPath(generated, expected)
		}
	}
	return nil
}

func (b *batch) verifyLegacyPath(path string, expected plan.ObservedOutput) error {
	current, err := observe(path, false)
	if err != nil || current != expected {
		return fmt.Errorf("Python ownership evidence changed; retry sync")
	}
	return nil
}

func (b *batch) verifyLegacyReport() error {
	if len(b.legacyEvidence) == 0 {
		return nil
	}
	current := legacy.Inspect(b.LegacyRoots)
	if len(current.Errors) != 0 || !reflect.DeepEqual(current.Entries, b.legacyEntries) {
		return fmt.Errorf("Python ownership evidence changed; retry sync")
	}
	return nil
}
