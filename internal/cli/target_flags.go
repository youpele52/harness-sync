package cli

import (
	"fmt"

	"harness-sync/internal/inspection"
	"harness-sync/internal/state"
)

type targetSpec = inspection.Target

type targetNames []string

func (targets *targetNames) String() string { return "HARNESS" }

func (targets *targetNames) Set(name string) error {
	if err := state.RetiredError(name); err != nil {
		return err
	}
	if inspection.Renderer(name) == "" {
		return fmt.Errorf("unknown target %q", name)
	}
	for _, existing := range *targets {
		if existing == name {
			return fmt.Errorf("duplicate target %q", name)
		}
	}
	*targets = append(*targets, name)
	return nil
}

func resolveTargetSpecs(targets targetNames, singleRoot string, roots rootOverrides, skillRoot string) ([]targetSpec, error) {
	if skillRoot != "" && !targets.contains("codex") {
		return nil, fmt.Errorf("target skill-root override requires Codex")
	}
	if singleRoot != "" {
		if len(targets) != 1 || len(roots) != 0 {
			return nil, fmt.Errorf("--target-root requires exactly one selected target and no named overrides")
		}
		roots = rootOverrides{targets[0]: singleRoot}
	}
	if len(roots) != len(targets) {
		return nil, fmt.Errorf("each target requires a matching root")
	}
	specs := make([]targetSpec, 0, len(targets))
	for _, name := range targets {
		if roots[name] == "" {
			return nil, fmt.Errorf("missing target root for %q", name)
		}
		spec := targetSpec{Name: name, Root: roots[name]}
		if name == "codex" {
			spec.SkillsRoot = skillRoot
		}
		specs = append(specs, spec)
	}
	return specs, nil
}

func (targets targetNames) contains(name string) bool {
	for _, target := range targets {
		if target == name {
			return true
		}
	}
	return false
}
