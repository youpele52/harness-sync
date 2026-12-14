//go:build darwin || linux

package securefs

import (
	"crypto/sha256"
	"fmt"
	"io"

	"golang.org/x/sys/unix"
)

// PublishNewFile is disabled on Unix until a race-safe publication design and
// native validation are available. No production permit constructor exists.
func (s *StagedFile) PublishNewFile(*PublicationPermit) error {
	return fmt.Errorf("Unix staged-name publication is disabled: foreign replacement race")
}

// publishNewFileFixture retains the name-based candidate solely for isolated
// fixture testing; a replacement can be linked before its post-check fails.
func (s *StagedFile) publishNewFileFixture(permit *PublicationPermit) error {
	if s == nil || s.file == nil || s.parent == nil || permit == nil || !permit.journalDurable {
		return fmt.Errorf("durable publication evidence is unavailable")
	}
	p := s.parent
	if permit.transaction != s.transaction || permit.planID != s.planID || permit.destination != p.destination || permit.stageName != s.name || permit.identity != s.identity || permit.contentSHA256 != s.digest {
		return fmt.Errorf("publication permit does not match staged object")
	}
	if err := p.Revalidate(); err != nil {
		return err
	}
	if err := s.verifyStage(); err != nil {
		return err
	}
	directory := p.directories[len(p.directories)-1]
	if err := unix.Linkat(int(directory.Fd()), s.name, int(directory.Fd()), p.leaf, 0); err != nil {
		return fmt.Errorf("publish absent destination: %w", err)
	}
	if err := s.verifyPublished(); err != nil {
		return fmt.Errorf("destination may exist; journal recovery required: %w", err)
	}
	if err := unix.Fsync(int(directory.Fd())); err != nil {
		return fmt.Errorf("destination may exist; sync directory and recover: %w", err)
	}
	if err := s.verifyPublished(); err != nil {
		return fmt.Errorf("destination may exist; journal recovery required: %w", err)
	}
	if err := p.Revalidate(); err != nil {
		return fmt.Errorf("destination may exist; journal recovery required: %w", err)
	}
	return nil
}

func (s *StagedFile) verifyStage() error {
	p := s.parent
	directory := p.directories[len(p.directories)-1]
	var fdInfo, named unix.Stat_t
	if err := unix.Fstat(int(s.file.Fd()), &fdInfo); err != nil {
		return err
	}
	if err := unix.Fstatat(int(directory.Fd()), s.name, &named, unix.AT_SYMLINK_NOFOLLOW); err != nil || !sameUnixObject(fdInfo, named) || named.Mode&unix.S_IFMT != unix.S_IFREG {
		return fmt.Errorf("staged object changed")
	}
	identity, err := stableUnixIdentity(int(directory.Fd()), s.name, named)
	if err != nil || identity != s.identity {
		return fmt.Errorf("staged identity changed")
	}
	if _, err := s.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, s.file); err != nil {
		return err
	}
	var after unix.Stat_t
	if err := unix.Fstat(int(s.file.Fd()), &after); err != nil || !sameUnixObject(fdInfo, after) {
		return fmt.Errorf("staged object changed while hashing")
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != s.digest {
		return fmt.Errorf("staged content changed")
	}
	return p.Revalidate()
}

func (s *StagedFile) verifyPublished() error {
	p := s.parent
	directory := p.directories[len(p.directories)-1]
	var stageInfo, destinationInfo unix.Stat_t
	if err := unix.Fstatat(int(directory.Fd()), s.name, &stageInfo, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if err := unix.Fstatat(int(directory.Fd()), p.leaf, &destinationInfo, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if !sameUnixObject(stageInfo, destinationInfo) || destinationInfo.Mode&unix.S_IFMT != unix.S_IFREG {
		return fmt.Errorf("published destination is not the staged object")
	}
	identity, err := stableUnixIdentity(int(directory.Fd()), p.leaf, destinationInfo)
	if err != nil || identity != s.identity {
		return fmt.Errorf("published identity differs from staged evidence")
	}
	return s.verifyStage()
}
