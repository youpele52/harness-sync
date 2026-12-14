package plan

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
)

// PiFilteredViewInspection is a restricted observation, not an apply plan.
// The view and its children require independently verified ownership.
type PiFilteredViewInspection struct {
	Path                   string            `json:"path"`
	Source                 string            `json:"source"`
	Directories            []DirectoryIntent `json:"directories"`
	DirectoryRecordMatches []TargetPath      `json:"directory_record_matches"`
	Intents                IntentPreview     `json:"intents"`
	Excluded               []string          `json:"excluded"`
	Reason                 string            `json:"reason"`
	SharedDiscovery        PiSharedDiscovery `json:"shared_discovery"`
	Warning                string            `json:"warning"`
}

// PiFilteredViewPath isolates distinct target roots. Lexical aliases are not
// silently merged; an existing settings entry requires ownership review.
func PiFilteredViewPath(statePath, piRoot string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(piRoot)))
	return filepath.Join(statePath, "pi-filtered", fmt.Sprintf("%x", sum), "skills")
}
