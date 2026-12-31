package syncer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"harness-sync/internal/jsoncheck"
	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/state"
)

const (
	receiptVersion        = 2
	cleanupReceiptVersion = 3
)

type RunReceipt struct {
	Version             int                   `json:"version"`
	ID                  string                `json:"id"`
	Type                string                `json:"type"`
	Created             time.Time             `json:"created"`
	Source              string                `json:"source"`
	Targets             []string              `json:"targets"`
	Scopes              []receiptScope        `json:"output_scopes,omitempty"`
	Parent              string                `json:"parent_generation,omitempty"`
	ParentRunID         string                `json:"parent_run_id,omitempty"`
	Backup              string                `json:"backup"`
	Ops                 []plan.Intent         `json:"operations"`
	Before              []plan.ObservedOutput `json:"preimages"`
	PriorImports        []state.ImportRecord  `json:"prior_imports,omitempty"`
	PriorManifestSHA256 string                `json:"prior_manifest_sha256,omitempty"`
}

type ReceiptEvent struct {
	Sequence    int                  `json:"sequence"`
	OperationID string               `json:"operation_id,omitempty"`
	State       string               `json:"state"`
	Path        string               `json:"path,omitempty"`
	Observed    *plan.ObservedOutput `json:"observed,omitempty"`
	At          time.Time            `json:"at"`
	Detail      string               `json:"detail,omitempty"`
}

type RecoveryRun struct {
	preimages   map[int]string
	guards      inverseGuards
	pending     bool
	Receipt     RunReceipt     `json:"receipt"`
	Events      []ReceiptEvent `json:"events"`
	Outcome     string         `json:"outcome"`
	Eligibility string         `json:"eligibility"`
	Reason      string         `json:"reason,omitempty"`
}

var receiptWriter struct {
	sync.Mutex
	dir string
	seq int
}

func (b *batch) backup() error {
	dir := b.report.Backup
	if b.prior.Exists {
		data, err := readFile(b.prior.Object.Destination)
		if err != nil || digest(data) != b.prior.Object.ContentSHA256 {
			return fmt.Errorf("manifest changed before backup")
		}
		if err = writeNew(filepath.Join(dir, "manifest.json"), data); err != nil {
			return err
		}
	}
	for i, op := range b.report.Operations {
		out := filepath.Join(dir, fmt.Sprintf("item-%06d", i))
		before := b.observed[op.Destination].Object
		switch before.Kind {
		case "file":
			data, err := readFile(op.Destination)
			if err != nil || digest(data) != before.ContentSHA256 {
				return fmt.Errorf("file changed before backup: %s", op.Destination)
			}
			if err = writeNew(out, data); err != nil {
				return err
			}
		case "copy":
			hash, err := skillcopy.Stage(op.Destination, out)
			if err != nil || hash != before.ContentSHA256 {
				return fmt.Errorf("copy backup failed for %s: %v", op.Destination, err)
			}
		case "link":
			if err := writeNew(out, []byte(before.Target)); err != nil {
				return err
			}
		}
	}
	return syncDir(dir)
}

func beginReceipt(b *batch, id string) error {
	parent := b.manifest.Generation
	if parent == "" {
		parent = "absent"
	}
	before := make([]plan.ObservedOutput, 0, len(b.report.Operations))
	for _, op := range b.report.Operations {
		before = append(before, b.observed[op.Destination])
	}
	var manifestHash string
	if b.prior.Exists {
		manifestHash = b.prior.Object.ContentSHA256
	}
	r := RunReceipt{Version: receiptVersion, ID: id, Type: b.report.Mode, Created: time.Now().UTC(), Source: b.report.Source, Targets: append([]string{}, b.report.Targets...), Parent: parent, Backup: b.report.Backup, Ops: append([]plan.Intent{}, b.report.Operations...), Before: before, PriorImports: append([]state.ImportRecord{}, b.manifest.Imports...), PriorManifestSHA256: manifestHash}
	cleanup := r.cleanupScopes()
	if len(cleanup) != 0 {
		r.Version = cleanupReceiptVersion
	}
	if len(b.Input.Routes) == 0 && len(cleanup) == 0 {
		// Keep receipts readable by prior releases on existing-only runs.
		r.Version = 1
	} else {
		for _, target := range b.Input.Targets {
			scope, err := scopeFor(target)
			if err != nil {
				return err
			}
			r.Scopes = append(r.Scopes, scope)
		}
		r.Scopes = append(r.Scopes, cleanup...)
	}
	dir := filepath.Join(b.Input.State, "backups", id)
	if err := encodeRecord(dir, "receipt.json", r); err != nil {
		return err
	}
	if err := directory(filepath.Join(dir, "events"), true); err != nil {
		return err
	}
	return syncDir(dir)
}

func recordReceiptEvent(stateDir, id string, event ReceiptEvent) error {
	receiptWriter.Lock()
	defer receiptWriter.Unlock()
	dir := filepath.Join(stateDir, "backups", id, "events")
	if receiptWriter.dir != dir {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for i, entry := range entries {
			if entry.Name() != fmt.Sprintf("%06d.json", i+1) {
				return fmt.Errorf("incomplete receipt sequence")
			}
		}
		receiptWriter.dir = dir
		receiptWriter.seq = len(entries)
	}
	event.Sequence = receiptWriter.seq + 1
	if event.At.IsZero() {
		event.At = time.Now().UTC()
	}
	if err := encodeRecord(filepath.Dir(dir), filepath.Join("events", fmt.Sprintf("%06d.json", event.Sequence)), event); err != nil {
		return err
	}
	receiptWriter.seq = event.Sequence
	return syncDir(dir)
}

func readRecoveryRun(root string, id string) (RecoveryRun, error) {
	var result RecoveryRun
	if !validGeneration(id) {
		return result, fmt.Errorf("invalid run ID")
	}
	dir := filepath.Join(root, "backups", id)
	if err := directory(filepath.Dir(dir), false); err != nil {
		return result, err
	}
	if err := directory(dir, false); err != nil {
		return result, err
	}
	data, err := readFile(filepath.Join(dir, "receipt.json"))
	if err != nil {
		return result, err
	}
	if err = jsoncheck.Validate(data); err != nil {
		return result, err
	}
	if err = json.Unmarshal(data, &result.Receipt); err != nil {
		return result, fmt.Errorf("invalid run receipt %s: %w", id, err)
	}
	if result.Receipt.Version < 1 || result.Receipt.Version > cleanupReceiptVersion || result.Receipt.ID != id || result.Receipt.Backup != dir {
		return result, fmt.Errorf("untrusted run receipt %s", id)
	}
	events := filepath.Join(dir, "events")
	if err := directory(events, false); err == nil {
		entries, e := os.ReadDir(events)
		if e != nil {
			return result, e
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			data, e := readFile(filepath.Join(events, entry.Name()))
			if e != nil {
				return result, e
			}
			var event ReceiptEvent
			if e = jsoncheck.Validate(data); e != nil {
				return result, e
			}
			if e = json.Unmarshal(data, &event); e != nil {
				return result, fmt.Errorf("invalid event %s: %w", entry.Name(), e)
			}
			if event.Sequence != len(result.Events)+1 || entry.Name() != fmt.Sprintf("%06d.json", event.Sequence) {
				return result, fmt.Errorf("invalid event sequence for %s", id)
			}
			result.Events = append(result.Events, event)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, err
	}

	result.Outcome = "incomplete"
	for _, event := range result.Events {
		if event.State == "outcome" {
			result.Outcome = event.Detail
		}
	}
	result.Eligibility = "blocked"
	result.Reason = "run evidence or live outputs do not permit a safe inverse"
	if result.Outcome == "committed" && result.Receipt.Type != "rollback" {
		planErr := result.prepareInverse()
		if planErr == nil {
			_, planErr = inversePlan(root, result)
		}
		if planErr == nil {
			result.Eligibility = "eligible"
			result.Reason = "verified inverse available; user confirmation required"
		} else {
			result.Reason = "manual review required: " + planErr.Error()
		}
	}
	return result, nil
}

func ListRecovery(stateDir string) ([]RecoveryRun, error) {
	if !filepath.IsAbs(stateDir) || filepath.Clean(stateDir) != stateDir {
		return nil, fmt.Errorf("state directory must be a clean absolute path")
	}
	if err := directory(filepath.Join(stateDir, "backups"), false); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(stateDir, "backups"))
	if errors.Is(err, os.ErrNotExist) {
		return []RecoveryRun{}, nil
	}
	if err != nil {
		return nil, err
	}
	var runs []RecoveryRun
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		run, err := readRecoveryRun(stateDir, entry.Name())
		if errors.Is(err, os.ErrNotExist) {
			info, statErr := entry.Info()
			if statErr != nil {
				return nil, statErr
			}
			runs = append(runs, RecoveryRun{Receipt: RunReceipt{ID: entry.Name(), Type: "legacy", Created: info.ModTime().UTC(), Backup: filepath.Join(stateDir, "backups", entry.Name())}, Outcome: "legacy evidence", Eligibility: "manual-only", Reason: "legacy backup has no verified recovery receipt; preserve it for manual inspection"})
			continue
		}
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].Receipt.Created.After(runs[j].Receipt.Created) })
	return runs, nil
}

// PreviewRollback reads evidence without authorizing any inverse operation.
func PreviewRollback(stateDir, id string) (RecoveryRun, error) {
	if err := directory(stateDir, false); err != nil {
		return RecoveryRun{}, err
	}
	root, err := securefs.OpenRoot(stateDir)
	if err != nil {
		return RecoveryRun{}, err
	}
	defer root.Close()
	if _, err = state.ReadManifest(root); err != nil {
		return RecoveryRun{}, err
	}
	return readRecoveryRun(stateDir, id)
}

// PendingRecovery returns the run referenced by the marker without mutating it.
func PendingRecovery(stateDir string) (*RecoveryRun, error) {
	if !filepath.IsAbs(stateDir) || filepath.Clean(stateDir) != stateDir {
		return nil, fmt.Errorf("state directory must be a clean absolute path")
	}
	if err := directory(stateDir, false); err != nil {
		return nil, err
	}
	root, err := securefs.OpenRoot(stateDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if err = securefs.CheckStateRoot(root); err != nil {
		return nil, err
	}
	marker, err := readFile(filepath.Join(stateDir, "sync-pending.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var pointer struct {
		ID     string
		Backup string
	}
	if err = jsoncheck.Validate(marker); err != nil {
		return nil, err
	}
	if err = json.Unmarshal(marker, &pointer); err != nil {
		return nil, fmt.Errorf("invalid pending marker: %w", err)
	}
	if !validGeneration(pointer.ID) || pointer.Backup != filepath.Join(stateDir, "backups", pointer.ID) {
		return nil, fmt.Errorf("pending marker has an untrusted run pointer")
	}
	run, err := readRecoveryRun(stateDir, pointer.ID)
	if err != nil {
		return nil, fmt.Errorf("pending run %s needs manual inspection: %w", pointer.ID, err)
	}
	if err = checkPendingReceipt(root, marker, &run); err != nil {
		return nil, err
	}
	return &run, nil
}

func recordDisplacing(b *batch, op plan.Intent, quarantine string) error {
	return recordOperationEvent(b, op, ReceiptEvent{State: stateDisplacing, Path: quarantine})
}

func recordDisplacement(b *batch, op plan.Intent, quarantine string) error {
	return recordOperationEvent(b, op, ReceiptEvent{State: "displaced", Path: quarantine, Detail: "verified prior object held in non-destructive quarantine"})
}

func sameEvidence(a, b plan.ObservedOutput) bool {
	if a.Exists != b.Exists {
		return false
	}
	if !a.Exists {
		return true
	}
	x, y := a.Object, b.Object
	return x.Kind == y.Kind && securefs.SameObject(x.Identity, y.Identity) && x.Target == y.Target && x.ContentSHA256 == y.ContentSHA256 && x.EntryIndex == y.EntryIndex && x.EntryValue == y.EntryValue
}

func recordOperationEvent(b *batch, op plan.Intent, event ReceiptEvent) error {
	i, ok := slices.BinarySearchFunc(b.report.Operations, op.Destination, func(candidate plan.Intent, path string) int { return strings.Compare(candidate.Destination, path) })
	if !ok {
		return fmt.Errorf("operation is missing from its run receipt")
	}
	event.OperationID = fmt.Sprintf("%06d", i)
	if op.Action == "remove" && event.State == "displaced" {
		event.State = "removed"
		event.Observed = &plan.ObservedOutput{}
	}
	return recordReceiptEvent(b.Input.State, filepath.Base(b.report.Backup), event)
}

func recordManifestPostimage(stateDir, id string) error {
	path := filepath.Join(stateDir, "manifest.json")
	observed, err := observe(path, false)
	if err != nil || !observed.Exists || observed.Object.Kind != "file" {
		return fmt.Errorf("cannot verify committed manifest")
	}
	return recordReceiptEvent(stateDir, id, ReceiptEvent{State: "manifest-postimage", Path: path, Observed: &observed})
}
