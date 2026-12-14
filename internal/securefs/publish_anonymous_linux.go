//go:build linux

package securefs

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// PublishNewFile exclusively links the still-open anonymous inode. It is a
// Linux-only candidate; permits have no production constructor and native
// validation, durable journals, and recovery execution remain required.
func (s *AnonymousStagedFile) PublishNewFile(permit *PublicationPermit) error {
	if s == nil || s.file == nil || s.parent == nil || permit == nil || !permit.journalDurable {
		return fmt.Errorf("durable publication evidence is unavailable")
	}
	evidence := s.evidence
	if permit.transaction != evidence.Transaction || permit.planID != evidence.PlanID || permit.destination != s.parent.destination || permit.stageName != evidence.Name || permit.identity != evidence.Identity || permit.contentSHA256 != evidence.ContentSHA256 {
		return fmt.Errorf("publication permit does not match unnamed staged object")
	}
	if err := s.verify(0); err != nil {
		return err
	}
	p := s.parent
	directory := p.directories[len(p.directories)-1]
	if err := checkAnonymousStageNameAbsent(directory, evidence.Name); err != nil {
		return err
	}
	if err := linkAnonymousTargetLinux(int(s.file.Fd()), int(directory.Fd()), p.leaf); err != nil {
		return fmt.Errorf("publish absent destination: %w", err)
	}
	if err := directory.Sync(); err != nil {
		return fmt.Errorf("destination may exist; journal recovery required: %w", err)
	}
	limit := s.length
	if limit == 0 {
		limit = 1
	}
	observed, err := p.ObserveBounded(limit)
	if err != nil || observed.Kind != "file" || observed.HardLinkCount != 1 || observed.Identity != evidence.Identity || observed.ContentSHA256 != evidence.ContentSHA256 {
		return fmt.Errorf("published object changed; journal recovery required")
	}
	if err := checkAnonymousStageNameAbsent(directory, evidence.Name); err != nil {
		return fmt.Errorf("destination may exist; journal recovery required: %w", err)
	}
	if err := s.verify(1); err != nil {
		return fmt.Errorf("destination may exist; journal recovery required: %w", err)
	}
	if err := p.Revalidate(); err != nil {
		return fmt.Errorf("destination may exist; journal recovery required: %w", err)
	}
	return nil
}

func linkAnonymousTargetLinux(fileFD, directoryFD int, name string) error {
	err := unix.Linkat(fileFD, "", directoryFD, name, unix.AT_EMPTY_PATH)
	if err == nil || (!errors.Is(err, unix.EPERM) && !errors.Is(err, unix.ENOENT)) {
		return err
	}
	proc, err := os.Open("/proc/self/fd")
	if err != nil {
		return err
	}
	defer proc.Close()
	var info unix.Statfs_t
	if err := unix.Fstatfs(int(proc.Fd()), &info); err != nil {
		return err
	}
	if info.Type != unix.PROC_SUPER_MAGIC {
		return fmt.Errorf("descriptor directory is not procfs")
	}
	return unix.Linkat(int(proc.Fd()), strconv.Itoa(fileFD), directoryFD, name, unix.AT_SYMLINK_FOLLOW)
}
