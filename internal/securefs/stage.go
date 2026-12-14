package securefs

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
)

// StagePermit has no production constructor until durable journal intent is
// implemented. It prevents staging from being enabled accidentally.
type StagePermit struct {
	journalDurable bool
	transaction    string
	planID         string
	destination    string
	stageName      string
	contentSHA256  string
}

// PublicationPermit has no production constructor until exact staged-object
// evidence is durably journaled and verified.
type PublicationPermit struct {
	journalDurable bool
	transaction    string
	planID         string
	destination    string
	stageName      string
	identity       string
	contentSHA256  string
}

type StageEvidence struct {
	Transaction   string
	PlanID        string
	Name          string
	Identity      string
	ContentSHA256 string
}

func validStagePlanID(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

// NewStageName creates a random candidate name; generating a name does not
// write state or replace the required durable journal intent.
func NewStageName() (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return ".harness-sync-stage-" + hex.EncodeToString(random[:]), nil
}

// ValidStageName validates the reserved, random stage-name format.
func ValidStageName(name string) bool {
	const prefix = ".harness-sync-stage-"
	hexPart, ok := strings.CutPrefix(name, prefix)
	if !ok || len(hexPart) != 32 || strings.ToLower(hexPart) != hexPart {
		return false
	}
	_, err := hex.DecodeString(hexPart)
	return err == nil
}
