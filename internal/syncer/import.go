package syncer

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"harness-sync/internal/inspection"
	"harness-sync/internal/markdown"
	"harness-sync/internal/model"
	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// ErrImportOverManaged means that hs itself wrote the file an import needs.
var ErrImportOverManaged = errors.New("cannot import over managed output")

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
			return fmt.Errorf("%w %s", ErrImportOverManaged, path)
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
		if source := b.sources[path]; source != name {
			receipt.OriginalName = source
		}
		if old, ok := b.imports[path]; ok {
			if old.From != receipt.From || old.Root != receipt.Root || old.Into != target || old.Name != name || old.OriginalName != receipt.OriginalName {
				earlier, item := old.OriginalName, b.sources[path]
				if earlier == "" {
					earlier = old.Name
				}
				return fmt.Errorf("another import already owns %s: it holds `%s`, imported earlier from %s; rename `%s` in %s, then import again", path, earlier, old.From, item, b.Input.Source)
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

func (b *batch) sourceDir(kind string) string {
	if kind == "copy" {
		return b.Input.Skills
	}
	return filepath.Join(b.Input.Roots[0], model.AgentDir(b.Input.Source))
}

// Do not send imported definitions straight back to their original author.
// Both ends of the receipt must match the selected folders.
func (b *batch) fromOrigin(target inspection.Target, name, kind string) bool {
	if len(b.imports) == 0 {
		return false
	}
	dir := b.sourceDir(kind)
	for _, record := range b.imports {
		if record.Name == name && matchesOrigin(record, b.Input.Source, dir, target, kind) {
			b.report.Warnings = append(b.report.Warnings, "preserved original "+target.Name+" item: "+name)
			return true
		}
	}
	return false
}

func matchesOrigin(record state.ImportRecord, source, dir string, target inspection.Target, kind string) bool {
	if record.Into != source || record.From != target.Name || record.Output.Kind != kind || key(filepath.Dir(record.Output.Destination)) != key(dir) {
		return false
	}
	root := target.Root
	if kind == "copy" {
		skills, _, _, err := inspection.OutputPaths(target)
		if err != nil {
			return false
		}
		root = skills
	}
	return key(record.Root) == key(root)
}

// PreservedOrigins lists items in dir whose original still belongs to target.
func PreservedOrigins(records []state.ImportRecord, source, dir string, target inspection.Target, kind string) map[string]bool {
	var names map[string]bool
	for _, record := range records {
		if matchesOrigin(record, source, dir, target, kind) {
			if names == nil {
				names = map[string]bool{}
			}
			names[record.Name] = true
		}
	}
	return names
}
