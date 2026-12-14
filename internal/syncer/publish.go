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
		if op.Kind == "copy" {
			if err := skillcopy.Remove(path, before.Object.ContentSHA256); err != nil {
				return empty, err
			}
		} else if err := os.Remove(path); err != nil {
			return empty, err
		}
		return empty, syncDir(dir)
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
	if err = verify(); err != nil {
		return empty, err
	}
	var old string
	if !before.Exists {
		err = exclusive(stage, path)
	} else if op.Kind == "copy" {
		old = filepath.Join(dir, ".hs-previous-"+token())
		if err = exclusive(path, old); err != nil {
			return empty, err
		}
		if err = exclusive(stage, path); err != nil {
			restore := exclusive(old, path)
			return empty, fmt.Errorf("copy publication failed: %w; restore %s: %v", err, old, restore)
		}
	} else {
		err = os.Rename(stage, path)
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
	prepared.Object.Identity, err = publishedID()
	if err != nil {
		return empty, err
	}
	prepared.Object.Destination = path
	if actual != prepared {
		return empty, fmt.Errorf("published output does not match staged object")
	}
	if old != "" {
		moved, err := observe(old, true)
		if err != nil || moved.Object.Identity != before.Object.Identity {
			return empty, fmt.Errorf("old copy changed; inspect %s", old)
		}
		if err = skillcopy.Remove(old, before.Object.ContentSHA256); err != nil {
			return empty, err
		}
	}
	return actual, nil
}
