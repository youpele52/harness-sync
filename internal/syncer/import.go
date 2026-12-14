package syncer

import (
	"fmt"
	"path/filepath"
	"strings"

	"harness-sync/internal/inspection"
	"harness-sync/internal/markdown"
	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// Import receipts are deliberately separate from managed outputs. They can
// refresh an unchanged local copy, never retarget or prune an authored item.
func (b *batch) beginImport() error {
	q := b.Input
	if len(q.Targets) != 1 || q.Prune || b.Bootstrap || b.Migrate || b.Switch || !b.Copy {
		return fmt.Errorf("import requires one default destination and copy-only mode")
	}
	target := q.Targets[0]
	if target.Name != b.ImportInto {
		return fmt.Errorf("import destination differs from default")
	}
	// A mixed default may have managed siblings. importGroup checks each
	// destination individually and refuses any managed or unrelated object.
	if b.manifest.Generation == "" {
		b.manifest.LastAppliedSource = target.Name
		for _, path := range b.ImportRoots {
			root, err := securefs.OpenRoot(path)
			if err != nil {
				return err
			}
			id, err := securefs.RootIdentity(root)
			root.Close()
			if err != nil {
				return err
			}
			b.manifest.LastAppliedRoots = append(b.manifest.LastAppliedRoots, state.SourceRoot{Path: path, Identity: id})
		}
	}
	return nil
}

// Native renderers insert one managed marker before the prompt. Only that
// generated header is removed, never arbitrary content from inside the body.
func editable(content string) (string, error) {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if markdown.GeneratedMarker([]byte(line)) {
			lines = append(lines[:i], lines[i+1:]...)
			out := strings.Join(lines, "\n")
			if markdown.GeneratedMarker([]byte(out)) {
				return "", fmt.Errorf("ambiguous generated agent markers")
			}
			return out, nil
		}
	}
	return "", fmt.Errorf("rendered agent lacks its expected header")
}

func (b *batch) importGroup(target, suffix string, wanted []plan.DesiredOutput) error {
	var prior []state.OwnedEntry
	for _, item := range wanted {
		path := item.Destination
		if _, ok := b.owned[path]; ok {
			return fmt.Errorf("cannot import over managed output %s", path)
		}
		current, err := observe(path, item.Kind == "copy")
		if err != nil {
			return err
		}
		b.observed[path] = current
		name := strings.TrimSuffix(filepath.Base(path), suffix)
		receipt := state.ImportRecord{From: b.Input.Source, Root: b.Input.Roots[0], Into: target, Name: name}
		if item.Kind == "copy" {
			receipt.Root = b.Input.Skills
		}
		if old, ok := b.imports[path]; ok {
			if old.From != receipt.From || old.Root != receipt.Root || old.Into != target || old.Name != name {
				return fmt.Errorf("another import already owns %s", path)
			}
			prior = append(prior, old.Output)
		}
		b.pendingImports[path] = receipt
	}
	preview, err := plan.BuildIntents(wanted, prior, b.observed, false, false)
	if err != nil {
		return err
	}
	b.appendIntents(target, preview)
	return nil
}

// Do not send imported definitions straight back to their original author.
func (b *batch) fromOrigin(target, name, kind string) bool {
	for _, record := range b.imports {
		if record.Into != b.Input.Source || record.From != target || record.Name != name || record.Output.Kind != kind {
			continue
		}
		for _, spec := range b.Input.Targets {
			if spec.Name != target {
				continue
			}
			root := spec.Root
			if kind == "copy" {
				skills, _, _, err := inspection.OutputPaths(spec)
				if err != nil {
					continue
				}
				root = skills
			}
			if key(record.Root) == key(root) {
				b.report.Warnings = append(b.report.Warnings, "preserved original "+target+" item: "+name)
				return true
			}
		}
	}
	return false
}
