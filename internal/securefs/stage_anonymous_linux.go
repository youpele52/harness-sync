//go:build linux

package securefs

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// AnonymousStagedFile is an unwired Linux candidate for regular-file creation.
// An interrupted process loses the unnamed inode: recovery must conflict when
// it cannot prove the result. No production permit constructor exists.
type AnonymousStagedFile struct {
	parent   *PinnedParent
	file     *os.File
	evidence StageEvidence
	length   int64
}

// StageAnonymousNewFile creates an unnamed inode under a pinned parent. The
// logical stage name binds journal evidence; no stage pathname is created.
func (p *PinnedParent) StageAnonymousNewFile(permit *StagePermit, content []byte) (*AnonymousStagedFile, error) {
	if p == nil || permit == nil || !permit.journalDurable || permit.transaction == "" || !validStagePlanID(permit.planID) || !ValidStageName(permit.stageName) {
		return nil, fmt.Errorf("durable journal authorization is unavailable")
	}
	sum := sha256.Sum256(content)
	digest := fmt.Sprintf("%x", sum)
	if permit.destination != p.destination || permit.contentSHA256 != digest {
		return nil, fmt.Errorf("journal permit does not match staged operation")
	}
	if err := p.Revalidate(); err != nil {
		return nil, err
	}
	directory := p.directories[len(p.directories)-1]
	if err := checkAnonymousStageNameAbsent(directory, permit.stageName); err != nil {
		return nil, err
	}
	fd, err := unix.Openat(int(directory.Fd()), ".", unix.O_TMPFILE|unix.O_RDWR|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, fmt.Errorf("unnamed staging unavailable: %w", err)
	}
	file := os.NewFile(uintptr(fd), "anonymous-stage")
	if file == nil {
		unix.Close(fd)
		return nil, fmt.Errorf("invalid unnamed stage descriptor")
	}
	fail := func(err error) (*AnonymousStagedFile, error) { file.Close(); return nil, err }
	if _, err := io.Copy(file, bytes.NewReader(content)); err != nil {
		return fail(err)
	}
	if err := file.Sync(); err != nil {
		return fail(err)
	}
	var info unix.Stat_t
	if err := unix.Fstat(fd, &info); err != nil || info.Mode&unix.S_IFMT != unix.S_IFREG {
		return fail(fmt.Errorf("unnamed stage is not a regular file"))
	}
	identity, err := stableLinuxIdentity(fd, "", unix.AT_EMPTY_PATH|unix.AT_SYMLINK_NOFOLLOW, info)
	if err != nil {
		return fail(err)
	}
	stage := &AnonymousStagedFile{parent: p, file: file, length: int64(len(content)), evidence: StageEvidence{Transaction: permit.transaction, PlanID: permit.planID, Name: permit.stageName, Identity: identity, ContentSHA256: digest}}
	if err := stage.verify(0); err != nil {
		return fail(err)
	}
	return stage, nil
}

func checkAnonymousStageNameAbsent(directory *os.File, name string) error {
	var info unix.Stat_t
	err := unix.Fstatat(int(directory.Fd()), name, &info, unix.AT_SYMLINK_NOFOLLOW)
	if err == unix.ENOENT {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect logical stage name: %w", err)
	}
	return fmt.Errorf("logical stage name is occupied")
}

func (s *AnonymousStagedFile) Evidence() StageEvidence {
	if s == nil {
		return StageEvidence{}
	}
	return s.evidence
}

func (s *AnonymousStagedFile) Close() error {
	if s == nil || s.file == nil {
		return fmt.Errorf("unnamed stage is closed")
	}
	err := s.file.Close()
	s.file = nil
	return err
}

func (s *AnonymousStagedFile) verify(expectedLinks uint64) error {
	if s == nil || s.file == nil || s.parent == nil {
		return fmt.Errorf("unnamed stage is unavailable")
	}
	fd := int(s.file.Fd())
	var before, after unix.Stat_t
	if err := unix.Fstat(fd, &before); err != nil || before.Mode&unix.S_IFMT != unix.S_IFREG || before.Size != s.length || uint64(before.Nlink) != expectedLinks {
		return fmt.Errorf("unnamed stage changed")
	}
	identity, err := stableLinuxIdentity(fd, "", unix.AT_EMPTY_PATH|unix.AT_SYMLINK_NOFOLLOW, before)
	if err != nil || identity != s.evidence.Identity {
		return fmt.Errorf("unnamed stage identity changed")
	}
	if _, err := s.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(s.file, s.length))
	if err != nil {
		return err
	}
	if err := unix.Fstat(fd, &after); err != nil || n != s.length || !sameUnixObject(before, after) || fmt.Sprintf("%x", hash.Sum(nil)) != s.evidence.ContentSHA256 {
		return fmt.Errorf("unnamed stage content changed")
	}
	return s.parent.Revalidate()
}
