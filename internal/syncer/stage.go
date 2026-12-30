package syncer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/skillcopy"
)

// stage writes an output beside its destination under a new private name.
// created identifies what it made, even when it fails partway.
func (b *batch) stage(op plan.Intent, stage string) (created os.FileInfo, err error) {
	switch op.Kind {
	case "file":
		f, err := securefs.CreatePrivate(stage)
		if err != nil {
			return nil, err
		}
		if created, err = f.Stat(); err == nil {
			_, err = f.Write(b.payload[op.Destination])
		}
		if err == nil {
			err = flush(f)
		}
		return created, errors.Join(err, f.Close())
	case "link":
		if err = os.Symlink(op.Value, stage); err != nil {
			return nil, err
		}
		return identify(stage)
	case "copy":
		_, err = b.copies[op.Destination].StageNoting(stage, func(info os.FileInfo) { created = info })
		return created, err
	}
	return nil, fmt.Errorf("invalid output type")
}

// identify reads which object is at path now. Windows otherwise looks that up
// at the first comparison, when another object may have taken the name.
func identify(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err == nil && !os.SameFile(info, info) {
		err = fmt.Errorf("cannot identify %s", path)
	}
	return info, err
}

// discardStage takes an unpublished stage out of the harness's folder, where it
// could be loaded. It touches only the object that this run created: it moves
// it into the run's backup folder, or deletes it if that is on another disk.
func (b *batch) discardStage(stage, kind string, created os.FileInfo) error {
	left := func(reason any) error { return fmt.Errorf("unpublished files stay at %s: %v", stage, reason) }
	ours := func(path string) error {
		current, err := os.Lstat(path)
		if err == nil && !os.SameFile(created, current) {
			err = fmt.Errorf("another item took this name")
		}
		return err
	}
	if err := ours(stage); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return left(err)
	}
	held := filepath.Join(b.report.Backup, "unpublished-"+token())
	if err := exclusive(stage, held); err == nil {
		if err = ours(held); err != nil {
			return left(errors.Join(err, exclusive(held, stage)))
		}
		return errors.Join(syncDir(b.report.Backup), syncDir(filepath.Dir(stage)))
	}
	if err := ours(stage); err != nil {
		return left(err)
	}
	if kind != "copy" {
		if err := os.Remove(stage); err != nil {
			return left(err)
		}
		return nil
	}
	hash, err := skillcopy.Digest(stage)
	if err == nil {
		err = skillcopy.Remove(stage, hash)
	}
	if err != nil {
		return left(err)
	}
	return nil
}
