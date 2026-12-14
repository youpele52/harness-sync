//go:build darwin || linux

package securefs

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// StagedFile is a fixture-tested low-level primitive, not an authorization.
// The caller must durably journal intent before creation and durable identity
// evidence before publication. No current CLI command invokes it.
type StagedFile struct {
	parent      *PinnedParent
	file        *os.File
	name        string
	transaction string
	planID      string
	identity    string
	digest      string
}

// StageNewFile creates a unique sibling and fsyncs its bytes and directory.
// On any failure after creation, the file is left in place for explicit
// journal-based recovery rather than deleting an object of uncertain identity.
func (p *PinnedParent) StageNewFile(permit *StagePermit, name string, content []byte) (*StagedFile, error) {
	if p == nil || permit == nil || !permit.journalDurable || permit.transaction == "" || !validStagePlanID(permit.planID) {
		return nil, fmt.Errorf("durable journal authorization is unavailable")
	}
	expectedContent := sha256.Sum256(content)
	if permit.destination != p.destination || permit.stageName != name || permit.contentSHA256 != fmt.Sprintf("%x", expectedContent) {
		return nil, fmt.Errorf("journal permit does not match staged operation")
	}
	if !ValidStageName(name) {
		return nil, fmt.Errorf("invalid staged filename")
	}
	if err := p.Revalidate(); err != nil {
		return nil, err
	}
	directory := p.directories[len(p.directories)-1]
	fd, err := unix.Openat(int(directory.Fd()), name, unix.O_RDWR|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, fmt.Errorf("create stage: %w", err)
	}
	file := os.NewFile(uintptr(fd), name)
	if file == nil {
		unix.Close(fd)
		return nil, fmt.Errorf("stage %s has invalid descriptor; inspect manually", name)
	}
	fail := func(err error) (*StagedFile, error) {
		file.Close()
		return nil, fmt.Errorf("stage %s remains for recovery: %w", name, err)
	}
	if _, err := io.Copy(file, bytes.NewReader(content)); err != nil {
		return fail(err)
	}
	if err := file.Sync(); err != nil {
		return fail(err)
	}
	var beforeHash unix.Stat_t
	if err := unix.Fstat(fd, &beforeHash); err != nil {
		return fail(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return fail(err)
	}
	actual := sha256.New()
	if _, err := io.Copy(actual, file); err != nil {
		return fail(err)
	}
	if !bytes.Equal(actual.Sum(nil), expectedContent[:]) {
		return fail(fmt.Errorf("staged content differs"))
	}
	var opened, named unix.Stat_t
	if err := unix.Fstat(fd, &opened); err != nil {
		return fail(err)
	}
	if !sameUnixObject(beforeHash, opened) {
		return fail(fmt.Errorf("staged object changed while verifying"))
	}
	if err := unix.Fstatat(int(directory.Fd()), name, &named, unix.AT_SYMLINK_NOFOLLOW); err != nil || !sameUnixObject(opened, named) {
		return fail(fmt.Errorf("staged object identity changed"))
	}
	identity, err := stableUnixIdentity(int(directory.Fd()), name, named)
	if err != nil {
		return fail(err)
	}
	if err := p.Revalidate(); err != nil {
		return fail(err)
	}
	if err := unix.Fsync(int(directory.Fd())); err != nil {
		return fail(fmt.Errorf("sync stage directory: %w", err))
	}
	var finalFD, finalPath unix.Stat_t
	if err := unix.Fstat(fd, &finalFD); err != nil || !sameUnixObject(opened, finalFD) {
		return fail(fmt.Errorf("staged object changed after sync"))
	}
	if err := unix.Fstatat(int(directory.Fd()), name, &finalPath, unix.AT_SYMLINK_NOFOLLOW); err != nil || !sameUnixObject(finalFD, finalPath) {
		return fail(fmt.Errorf("staged path changed after sync"))
	}
	finalIdentity, err := stableUnixIdentity(int(directory.Fd()), name, finalPath)
	if err != nil || finalIdentity != identity {
		return fail(fmt.Errorf("staged identity changed after sync"))
	}
	if err := p.Revalidate(); err != nil {
		return fail(err)
	}
	return &StagedFile{parent: p, file: file, name: name, transaction: permit.transaction, planID: permit.planID, identity: identity, digest: fmt.Sprintf("%x", expectedContent)}, nil
}

func (s *StagedFile) Evidence() StageEvidence {
	if s == nil {
		return StageEvidence{}
	}
	return StageEvidence{Transaction: s.transaction, PlanID: s.planID, Name: s.name, Identity: s.identity, ContentSHA256: s.digest}
}

// Close releases the handle but deliberately does not delete the staged path.
func (s *StagedFile) Close() error {
	if s == nil || s.file == nil {
		return fmt.Errorf("staged file is closed")
	}
	err := s.file.Close()
	s.file = nil
	return err
}
