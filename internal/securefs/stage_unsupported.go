//go:build !darwin && !linux && !windows

package securefs

import "fmt"

// StagedFile fails closed until native staging and durability are implemented.
type StagedFile struct{}

func (*PinnedParent) StageNewFile(*StagePermit, string, []byte) (*StagedFile, error) {
	return nil, fmt.Errorf("native durable staging is not implemented on this platform")
}

func (*StagedFile) PublishNewFile(*PublicationPermit) error {
	return fmt.Errorf("native durable publication is not implemented on this platform")
}

func (*StagedFile) Evidence() StageEvidence { return StageEvidence{} }
func (*StagedFile) Close() error {
	return fmt.Errorf("native durable staging is not implemented on this platform")
}
