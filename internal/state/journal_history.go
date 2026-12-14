package state

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
)

// JournalRevision is one immutable evidence update. Its previous hash binds
// the canonical preceding journal or revision; it does not prove persistence.
type JournalRevision struct {
	Version        int     `json:"version"`
	Sequence       uint64  `json:"sequence"`
	PreviousSHA256 string  `json:"previous_sha256"`
	Journal        Journal `json:"journal"`
}

// EncodeJournalRevision constructs the next canonical revision after checking
// one monotonic transition. Previous bytes must be the canonical base journal
// for sequence 1 or the canonical preceding revision for subsequent sequences.
// The caller must validate the complete existing history before appending.
func EncodeJournalRevision(sequence uint64, previous []byte, next Journal) ([]byte, error) {
	if sequence == 0 {
		return nil, fmt.Errorf("journal revision sequence must be positive")
	}
	prior, err := revisionPrevious(sequence, previous)
	if err != nil {
		return nil, err
	}
	if err := ValidateJournalAdvance(prior, next); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(previous)
	revision := JournalRevision{Version: 1, Sequence: sequence, PreviousSHA256: fmt.Sprintf("%x", sum), Journal: next}
	encoded, err := json.Marshal(revision)
	if err != nil {
		return nil, err
	}
	if len(encoded) > MaxJournalBaseBytes {
		return nil, fmt.Errorf("journal revision exceeds read limit")
	}
	return encoded, nil
}

// ValidateJournalHistory checks an ordered complete chain and returns its last
// journal. The caller must establish root identity, locking, durable storage,
// filename ordering and absence of unrecognized files separately.
func ValidateJournalHistory(initial []byte, revisions [][]byte) (Journal, error) {
	history, err := newJournalHistory(initial)
	if err != nil {
		return Journal{}, err
	}
	if len(revisions) > maxLegacyRevisions {
		return Journal{}, fmt.Errorf("legacy history exceeds revision limit")
	}
	total := int64(len(initial))
	for _, data := range revisions {
		total += int64(len(data))
		if total > MaxJournalTotalBytes {
			return Journal{}, fmt.Errorf("legacy history exceeds total byte limit")
		}
		if err := history.advance(data); err != nil {
			return Journal{}, err
		}
	}
	return history.current, nil
}

type journalHistory struct {
	current      Journal
	previousHash [sha256.Size]byte
	sequence     uint64
}

func newJournalHistory(initial []byte) (*journalHistory, error) {
	if len(initial) > MaxJournalBaseBytes {
		return nil, fmt.Errorf("initial journal exceeds read limit")
	}
	base, err := ParseJournal(initial)
	if err != nil {
		return nil, err
	}
	canonical, err := json.Marshal(base)
	if err != nil || !bytes.Equal(canonical, initial) {
		return nil, fmt.Errorf("initial journal is not canonical")
	}
	if base.Version != 1 {
		return nil, fmt.Errorf("legacy full-record history requires a v1 initial journal")
	}
	if base.ManifestSHA256 != "" {
		return nil, fmt.Errorf("initial journal has final evidence")
	}
	for _, op := range base.Operations {
		if op.StageEvidenceRecorded || op.StagedIdentity != "" || op.CompletionRecorded {
			return nil, fmt.Errorf("initial journal has operation evidence")
		}
	}
	return &journalHistory{current: base, previousHash: sha256.Sum256(initial)}, nil
}

func (history *journalHistory) advance(data []byte) error {
	revision, err := parseJournalRevision(data)
	if err != nil {
		return err
	}
	if revision.Sequence != history.sequence+1 {
		return fmt.Errorf("journal revision sequence is incomplete")
	}
	if revision.PreviousSHA256 != fmt.Sprintf("%x", history.previousHash) {
		return fmt.Errorf("journal revision predecessor changed")
	}
	if err := ValidateJournalAdvance(history.current, revision.Journal); err != nil {
		return err
	}
	history.sequence, history.previousHash, history.current = revision.Sequence, sha256.Sum256(data), revision.Journal
	return nil
}

func revisionPrevious(sequence uint64, previous []byte) (Journal, error) {
	if sequence == 1 {
		journal, err := ValidateJournalHistory(previous, nil)
		return journal, err
	}
	revision, err := parseJournalRevision(previous)
	if err != nil {
		return Journal{}, err
	}
	if revision.Sequence != sequence-1 {
		return Journal{}, fmt.Errorf("journal revision predecessor has wrong sequence")
	}
	return revision.Journal, nil
}

func parseJournalRevision(data []byte) (JournalRevision, error) {
	if len(data) > MaxJournalBaseBytes {
		return JournalRevision{}, fmt.Errorf("journal revision exceeds read limit")
	}
	if err := uniqueJSON(data); err != nil {
		return JournalRevision{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var revision JournalRevision
	if err := decoder.Decode(&revision); err != nil {
		return JournalRevision{}, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return JournalRevision{}, fmt.Errorf("journal revision contains trailing data")
	}
	canonical, err := json.Marshal(revision)
	if err != nil || !bytes.Equal(canonical, data) || revision.Version != 1 || revision.Sequence == 0 || !validHash(revision.PreviousSHA256) {
		return JournalRevision{}, fmt.Errorf("invalid or noncanonical journal revision")
	}
	return revision, nil
}
