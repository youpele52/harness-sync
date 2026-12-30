package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"harness-sync/internal/inspection"
)

func (f syncFlags) selectTargets(source string) ([]inspection.Target, []string, error) {
	var warnings []string
	if f.targetRoot != "" {
		if len(f.targets) != 1 || len(f.named) > 0 || !filepath.IsAbs(f.targetRoot) {
			return nil, nil, fmt.Errorf("--target-root needs one --target and an absolute directory")
		}
		f.named = rootOverrides{f.targets[0]: filepath.Clean(f.targetRoot)}
	}
	if len(f.targets) == 0 {
		for name := range f.named {
			f.targets = append(f.targets, name)
		}
	}
	for name := range f.named {
		if !f.targets.contains(name) {
			return nil, nil, fmt.Errorf("unselected root override for %s", name)
		}
	}
	auto := len(f.targets) == 0
	detection := discover(f.named, desktopDirs)
	if len(detection.Errors) > 0 {
		return nil, nil, errors.New(strings.Join(detection.Errors, "; "))
	}
	var result []inspection.Target
	piRoot := ""
	for _, d := range detection.Harnesses {
		if d.Name == source && f.root == "" {
			warnings = append(warnings, d.RootWarnings...)
		}
		if auto {
			if d.Name == source {
				if d.Name == "pi" {
					piRoot = d.Root
					if f.root != "" {
						piRoot = f.root
					}
				}
				continue
			}
			if !d.AutoTarget || d.State != "unverified" {
				if d.State != "not_found_in_checked_locations" {
					warnings = append(warnings, "skipped "+d.Name+": configuration or ambiguous launcher alone is insufficient; use --target to opt in")
				}
				continue
			}
		} else if !f.targets.contains(d.Name) {
			continue
		}
		if d.Name == source {
			return nil, nil, fmt.Errorf("source cannot target itself")
		}
		if strings.HasPrefix(d.RootResolution, "invalid") || strings.HasPrefix(d.RootResolution, "unknown") {
			return nil, nil, fmt.Errorf("%s: %s", d.Name, d.RootResolution)
		}
		t := inspection.Target{Name: d.Name, Root: d.Root}
		if d.Name == "pi" {
			piRoot = d.Root
		}
		// omp comes after Pi in the detection order.
		if auto && d.Name == "omp" && piRoot != "" && inspection.SharedRoots(piRoot, d.Root) {
			warnings = append(warnings, "Skipped Oh My Pi: it shares "+d.Root+" with Pi. Give omp its own folder with OMP_PROFILE.")
			continue
		}
		warnings = append(warnings, d.RootWarnings...)
		if d.Name == "codex" {
			t.SkillsRoot = f.skillRoot
		}
		result = append(result, t)
	}
	if f.skillRoot != "" && (!filepath.IsAbs(f.skillRoot) || !f.targets.contains("codex")) {
		return nil, nil, fmt.Errorf("--target-skills-root requires an explicit Codex target and absolute path")
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, warnings, nil
}
