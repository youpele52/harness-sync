package syncer

import (
	"fmt"
	"os"
	"path/filepath"

	"harness-sync/internal/plan"
	"harness-sync/internal/skillcopy"
)

func (b *batch) perform(op plan.Intent) (plan.ObservedOutput, error) {
	empty := plan.ObservedOutput{}
	path := op.Destination
	dir := filepath.Dir(path)
	before := b.observed[path]
	if err := directory(dir, op.Action != "remove"); err != nil {
		return empty, err
	}
	verify := func() error {
		now, err := observe(path, op.Kind == "copy")
		if err != nil {
			return err
		}
		if now != before {
			return fmt.Errorf("destination changed after preflight")
		}
		if _, ok := b.legacy[path]; ok {
			if err := b.verifyLegacyOutput(path); err != nil {
				return err
			}
		}
		return nil
	}
	if err := verify(); err != nil {
		return empty, err
	}
	if op.Action == "migrate" && op.Kind == "link" {
		return before, nil
	}
	if op.Action == "remove" {
		quarantine := filepath.Join(b.report.Backup, "held-"+token())
		if err := exclusive(path, quarantine); err != nil {
			return empty, err
		}
		moved, err := observe(quarantine, op.Kind == "copy")
		if err != nil || !sameEvidence(moved, before) {
			return empty, fmt.Errorf("removed destination displaced ambiguously; preserve %s", quarantine)
		}
		if err = syncDir(b.report.Backup); err != nil {
			return empty, err
		}
		if err = recordDisplacement(b, op, quarantine); err != nil {
			restore := exclusive(quarantine, path)
			return empty, fmt.Errorf("cannot persist removal evidence: %w; restore %s: %v", err, quarantine, restore)
		}
		if err = syncDir(dir); err != nil {
			return empty, err
		}
		return empty, nil
	}
	stage := filepath.Join(dir, ".hs-"+token())
	var err error
	switch op.Kind {
	case "file":
		err = writeNew(stage, b.payload[path])
	case "link":
		err = os.Symlink(op.Value, stage)
	case "copy":
		_, err = skillcopy.Stage(b.copies[path], stage)
	default:
		return empty, fmt.Errorf("invalid output type")
	}
	if err != nil {
		return empty, err
	}
	prepared, err := observe(stage, op.Kind == "copy")
	if err != nil {
		return empty, err
	}
	if prepared.Object.Kind != op.Kind || op.Kind == "link" && prepared.Object.Target != op.Value || op.Kind != "link" && prepared.Object.ContentSHA256 != op.Value {
		return empty, fmt.Errorf("staged output differs from plan: %s", stage)
	}
	publishedID, release, err := pinStage(stage, prepared.Object.Identity, op.Kind == "copy")
	if err != nil {
		return empty, err
	}
	defer release()
	prepared.Object.Identity, err = publishedID()
	if err != nil {
		return empty, err
	}
	if err = recordOperationEvent(b, op, ReceiptEvent{State: "staged", Path: stage, Observed: &prepared}); err != nil {
		return empty, fmt.Errorf("persist staged identity: %w", err)
	}
	if err = verify(); err != nil {
		return empty, err
	}
	var old string
	if !before.Exists {
		err = exclusive(stage, path)
	} else {
		old = filepath.Join(b.report.Backup, "held-"+token())
		if err = exclusive(path, old); err != nil {
			return empty, err
		}
		moved, moveErr := observe(old, op.Kind == "copy")
		if moveErr != nil || !sameEvidence(moved, before) {
			return empty, fmt.Errorf("destination displacement is ambiguous; preserve %s", old)
		}
		if err = syncDir(b.report.Backup); err != nil {
			return empty, err
		}
		if err = recordDisplacement(b, op, old); err != nil {
			restore := exclusive(old, path)
			return empty, fmt.Errorf("cannot persist displacement evidence: %w; restore %s: %v", err, old, restore)
		}
		if err = exclusive(stage, path); err != nil {
			restore := exclusive(old, path)
			return empty, fmt.Errorf("publication failed: %w; restore %s: %v", err, old, restore)
		}
	}
	if err != nil {
		return empty, err
	}
	if err = syncDir(dir); err != nil {
		return empty, err
	}
	actual, err := observe(path, op.Kind == "copy")
	if err != nil {
		return empty, err
	}
	stagedIdentity := prepared.Object.Identity
	prepared.Object.Identity, err = publishedID()
	if err != nil {
		return empty, err
	}
	prepared.Object.Destination = path
	if actual != prepared {
		return empty, fmt.Errorf("published output does not match staged object")
	}
	// NTFS can change the creation time on rename. Only the pinned handle
	// can authorize this identity transition before the final observation.
	if prepared.Object.Identity != stagedIdentity {
		if err = recordOperationEvent(b, op, ReceiptEvent{State: "renamed", Path: stage, Observed: &prepared}); err != nil {
			return empty, err
		}
	}
	// Keep the verified displacement as recovery evidence. Deleting it would
	// require a conditional unlink primitive that is not enabled here.
	return actual, nil
}
