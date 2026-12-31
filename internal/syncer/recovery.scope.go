package syncer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"harness-sync/internal/inspection"
	"harness-sync/internal/jsoncheck"
	"harness-sync/internal/markdown"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/model"
	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// v2 stores selected roots, including Codex's separately resolved skill
// root. v3 also binds retired removals without making them selected targets.
type receiptScope struct {
	Target string `json:"target"`
	Root   string `json:"root"`
	Skills string `json:"skills_root,omitempty"`
}

func (run *RecoveryRun) prepareInverse() error {
	if err := checkReceiptScope(run.Receipt); err != nil {
		return err
	}
	if run.Receipt.PriorManifestSHA256 == "" {
		if err := checkGeneration(run.Receipt, state.Manifest{}, true); err != nil {
			return err
		}
	}
	var err error
	run.guards, err = guardInverse(run.Receipt.Ops)
	return err
}

func scopeFor(t inspection.Target) (receiptScope, error) {
	s := receiptScope{Target: t.Name, Root: t.Root}
	if t.Name == "codex" {
		skills, _, _, err := inspection.OutputPaths(t)
		if err != nil {
			return s, err
		}
		s.Skills = skills
	}
	return s, nil
}

func (s receiptScope) contains(op plan.Intent) bool {
	if s.Target != op.Target || !filepath.IsAbs(s.Root) || filepath.Clean(s.Root) != s.Root {
		return false
	}
	if (s.Target == "codex") != (s.Skills != "") || s.Skills != "" && (!filepath.IsAbs(s.Skills) || filepath.Clean(s.Skills) != s.Skills) {
		return false
	}
	skills, agents, suffix, err := inspection.OutputPaths(inspection.Target{Name: s.Target, Root: s.Root, SkillsRoot: s.Skills})
	if err != nil {
		return false
	}
	dir, file := filepath.Dir(op.Destination), filepath.Base(op.Destination)
	if op.Kind == "file" || op.Kind == "link" && dir == agents && op.Action == "remove" {
		name, ok := strings.CutSuffix(file, suffix)
		return dir == agents && ok && mdsource.ValidName(name) && (op.Kind == "file" || !model.OfflineAdapter(op.Target))
	}
	return dir == skills && (op.Kind == "link" || op.Kind == "copy") && mdsource.ValidName(file)
}

func legacyScope(op plan.Intent) receiptScope {
	dir := filepath.Dir(op.Destination)
	s := receiptScope{Target: op.Target, Root: filepath.Dir(dir)}
	if op.Target == "codex" {
		s.Skills = dir
	}
	return s
}

// Retired outputs are direct children of agents or skills. Capture only
// roots the planner actually pruned, not every possible home on the machine.
func (r RunReceipt) cleanupScopes() []receiptScope {
	var scopes []receiptScope
	for _, op := range r.Ops {
		if state.Retired(op.Target) && !slices.Contains(r.Targets, op.Target) {
			scope := legacyScope(op)
			if !slices.Contains(scopes, scope) {
				scopes = append(scopes, scope)
			}
		}
	}
	return scopes
}

func (r RunReceipt) binds(op plan.Intent) bool {
	if !filepath.IsAbs(op.Destination) || filepath.Clean(op.Destination) != op.Destination || !state.Known(op.Target) {
		return false
	}
	if !slices.Contains(r.Targets, op.Target) {
		// Cleanup of a retired harness isn't a selected destination. It can
		// only remove a prior owned entry at a documented retirement root.
		if !state.Retired(op.Target) || op.Action != "remove" || r.Type == "import" {
			return false
		}
		if r.Version == cleanupReceiptVersion {
			return slices.ContainsFunc(r.Scopes, func(s receiptScope) bool {
				return filepath.Base(s.Root) == "."+op.Target && s.contains(op)
			})
		}
		// v1 and v2 have no independent cleanup scope. Keep their stricter
		// environment check rather than trusting an arbitrary backup path.
		home, err := os.UserHomeDir()
		if err != nil {
			return false
		}
		for _, root := range retiredRoots(op.Target, home) {
			if (receiptScope{Target: op.Target, Root: root}).contains(op) {
				return true
			}
		}
		return false
	}
	if r.Version == 1 {
		// Legacy changes.json also binds the target to this exact operation.
		// Never use a v1 record for an adapter introduced with v2.
		if model.OfflineAdapter(op.Target) {
			return false
		}
		return legacyScope(op).contains(op)
	}
	return slices.ContainsFunc(r.Scopes, func(s receiptScope) bool { return s.contains(op) })
}

// Validate the independent operation list even for completed runs. The pending
// marker is no longer present when undoing one generation or crossing a range.
func checkReceiptScope(r RunReceipt) error {
	if len(r.Before) != len(r.Ops) || len(r.Targets) == 0 || !state.Known(r.Source) || r.Type != "import" && r.Type != "sync" && r.Type != "rollback" {
		return fmt.Errorf("invalid run target evidence; manual review required: %s", r.ID)
	}
	var record struct {
		ID, Backup string
		Operations []plan.Intent
	}
	data, err := readFile(filepath.Join(r.Backup, "changes.json"))
	if err != nil || jsoncheck.Validate(data) != nil || json.Unmarshal(data, &record) != nil || record.ID != r.ID || record.Backup != r.Backup || !slices.Equal(record.Operations, r.Ops) {
		return fmt.Errorf("operations differ from backup; manual review required: %s", r.ID)
	}
	expected := len(r.Targets)
	if r.Version == cleanupReceiptVersion {
		expected += len(r.cleanupScopes())
	}
	if r.Version == 1 && len(r.Scopes) != 0 || r.Version >= receiptVersion && r.Type != "rollback" && len(r.Scopes) != expected {
		return fmt.Errorf("invalid output scopes for %s", r.ID)
	}
	for i, target := range r.Targets {
		if !state.Known(target) || slices.Contains(r.Targets[:i], target) || r.Type != "rollback" && target == r.Source {
			return fmt.Errorf("invalid selected target in %s", r.ID)
		}
		if r.Version == cleanupReceiptVersion && r.Type != "rollback" && state.Retired(target) {
			return fmt.Errorf("retired target selected in %s", r.ID)
		}
		if r.Version >= receiptVersion && r.Type != "rollback" && !slices.ContainsFunc(r.Scopes, func(s receiptScope) bool { return s.Target == target }) {
			return fmt.Errorf("missing %s output scope for %s", target, r.ID)
		}
	}
	seen := make(map[string]bool, len(r.Ops))
	for i, op := range r.Ops {
		path, before := op.Destination, r.Before[i]
		if !r.binds(op) || seen[key(path)] || before.Exists && before.Object.Destination != path {
			return fmt.Errorf("unverified target for %s in %s; manual review required", path, r.ID)
		}
		seen[key(path)] = true
		if r.Type == "rollback" {
			continue
		}
		p := op.Precondition
		if before.Exists {
			b := before.Object
			if p.Kind != b.Kind || !securefs.SameObject(p.Identity, b.Identity) || p.ContentSHA256 != b.ContentSHA256 || p.Target != b.Target || (op.Action != "remove" && op.Action != "update" && op.Action != "migrate") {
				return fmt.Errorf("preimage contradicts operation: %s", path)
			}
			if b.Kind == "file" {
				if err := checkProfileTarget(filepath.Join(r.Backup, fmt.Sprintf("item-%06d", i)), op, b.ContentSHA256); err != nil {
					return err
				}
			}
		} else if op.Action != "create" || p.Kind != "absent" {
			return fmt.Errorf("missing preimage: %s", path)
		}
	}
	return nil
}

func checkProfileTarget(path string, op plan.Intent, hash string) error {
	return verifyProfileTarget(path, op, hash, false)
}

func verifyProfileTarget(path string, op plan.Intent, hash string, requireMarker bool) error {
	data, err := readFile(path)
	if err != nil || digest(data) != hash {
		return fmt.Errorf("cannot verify profile evidence for %s", op.Destination)
	}
	if op.Target == "kiro" {
		if _, err := mdsource.KiroAgentName(filepath.Base(op.Destination), data); err != nil {
			return fmt.Errorf("ambiguous Kiro profile identity for %s", op.Destination)
		}
	}
	marker := markdown.MarkerTarget(data)
	if marker == "" && requireMarker {
		return fmt.Errorf("missing managed %s profile marker for %s", op.Target, op.Destination)
	}
	if marker != "" && marker != op.Target && marker != inspection.Renderer(op.Target) {
		return fmt.Errorf("contradictory agent target for %s; manual review required", op.Destination)
	}
	return nil
}

func checkGeneration(r RunReceipt, m state.Manifest, prior bool) error {
	if r.Type == "rollback" {
		return nil
	}
	if prior && !slices.Equal(r.PriorImports, m.Imports) {
		return fmt.Errorf("prior import evidence differs from manifest: %s", r.ID)
	}
	objects := manifestObjects(m)
	imports := make(map[string]state.ImportRecord, len(m.Imports))
	for _, record := range m.Imports {
		imports[record.Output.Destination] = record
	}
	for i, op := range r.Ops {
		path := op.Destination
		owned, exists := objects[path]
		if imported, ok := imports[path]; ok {
			if r.Type != "import" || imported.Into != op.Target || imported.From != r.Source {
				return fmt.Errorf("contradictory import evidence for %s", path)
			}
		} else if exists && r.Type == "import" {
			return fmt.Errorf("missing import evidence for %s", path)
		}
		if prior {
			before := r.Before[i]
			if before.Exists && !sameEvidence(before, plan.ObservedOutput{Exists: exists, Object: owned}) {
				// The legacy Python migration can displace an unowned link.
				if exists || before.Object.Kind != "link" || r.Source != "opencode" || model.OfflineAdapter(op.Target) || state.Retired(op.Target) {
					return fmt.Errorf("cannot verify prior ownership of %s", path)
				}
			}
		} else if exists != (op.Action != "remove") || exists && (owned.Kind != op.Kind || owned.Kind == "link" && owned.Target != op.Value || owned.Kind != "link" && owned.ContentSHA256 != op.Value) {
			return fmt.Errorf("operation differs from committed manifest: %s", path)
		}
	}
	return nil
}
