package state

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const (
	MaxJournalOperations = 4096
	MaxJournalBaseBytes  = 8 << 20
	MaxJournalDeltaBytes = 8 << 10
	MaxJournalDeltas     = 8193
	MaxJournalTotalBytes = 64 << 20
)

// JournalDelta is one immutable, sequenced update to the canonical intent.
// Hash links establish order and integrity, but not persistence or completeness.
type JournalDelta struct {
	Version        int    `json:"version"`
	Sequence       uint64 `json:"sequence"`
	Transaction    string `json:"transaction"`
	PlanID         string `json:"plan_id"`
	PreviousSHA256 string `json:"previous_sha256"`
	OperationID    string `json:"operation_id"`
	Transition     string `json:"transition"`
	StagedIdentity string `json:"staged_identity,omitempty"`
	ManifestSHA256 string `json:"manifest_sha256,omitempty"`
}

// JournalBudget describes conservative encoded storage before staging begins.
type JournalBudget struct {
	BaseBytes  int
	DeltaCount int
	TotalBytes int64
}

// CheckJournalCapacity rejects requests whose base or worst-case delta budget
// cannot fit the journal limits. It only estimates bytes and never writes.
func CheckJournalCapacity(journal Journal) (JournalBudget, error) {
	if len(journal.Operations) > MaxJournalOperations {
		return JournalBudget{}, fmt.Errorf("journal operation count exceeds limit")
	}
	base := journal
	base.ManifestSHA256 = ""
	base.Operations = append([]JournalOperation(nil), journal.Operations...)
	for i := range base.Operations {
		base.Operations[i].StagedIdentity = ""
		base.Operations[i].StageEvidenceRecorded = false
		base.Operations[i].CompletionRecorded = false
	}
	encoded, err := json.Marshal(base)
	if err != nil {
		return JournalBudget{}, err
	}
	if len(encoded) > MaxJournalBaseBytes {
		return JournalBudget{}, fmt.Errorf("journal base exceeds byte limit")
	}
	deltas := 1
	for _, op := range base.Operations {
		if op.Action != "delete" {
			deltas += 2
		}
	}
	if deltas > MaxJournalDeltas {
		return JournalBudget{}, fmt.Errorf("journal delta count exceeds limit")
	}
	total := int64(len(encoded)) + int64(deltas)*MaxJournalDeltaBytes
	if total > MaxJournalTotalBytes {
		return JournalBudget{}, fmt.Errorf("journal worst-case storage exceeds total byte limit")
	}
	return JournalBudget{BaseBytes: len(encoded), DeltaCount: deltas, TotalBytes: total}, nil
}

// EncodeJournalDelta encodes exactly one legal evidence transition.
func EncodeJournalDelta(sequence uint64, previous []byte, before, after Journal) ([]byte, error) {
	if sequence == 0 || sequence > MaxJournalDeltas || before.Version != 2 {
		return nil, fmt.Errorf("journal delta sequence or intent version is invalid")
	}
	if err := ValidateJournalAdvance(before, after); err != nil {
		return nil, err
	}
	delta, err := journalTransition(before, after)
	if err != nil {
		return nil, err
	}
	delta.Version, delta.Sequence = 1, sequence
	delta.Transaction, delta.PlanID = before.Transaction, before.PlanID
	digest := sha256.Sum256(previous)
	delta.PreviousSHA256 = fmt.Sprintf("%x", digest)
	encoded, err := json.Marshal(delta)
	if err != nil {
		return nil, err
	}
	if len(encoded) > MaxJournalDeltaBytes {
		return nil, fmt.Errorf("journal delta exceeds byte limit")
	}
	return encoded, nil
}

// ReplayJournalDeltas applies an entire bounded delta history in one pass.
// A valid prefix remains pending and is never treated as proof of completion.
func ReplayJournalDeltas(initial []byte, deltas [][]byte) (Journal, error) {
	if len(initial) > MaxJournalBaseBytes {
		return Journal{}, fmt.Errorf("initial journal exceeds byte limit")
	}
	if len(deltas) > MaxJournalDeltas {
		return Journal{}, fmt.Errorf("journal delta count exceeds limit")
	}
	current, err := ParseJournal(initial)
	if err != nil {
		return Journal{}, err
	}
	canonical, err := json.Marshal(current)
	if err != nil || !bytes.Equal(canonical, initial) {
		return Journal{}, fmt.Errorf("initial journal is not canonical")
	}
	if current.Version != 2 {
		return Journal{}, fmt.Errorf("legacy v1 journal cannot be replayed as a delta history")
	}
	if current.ManifestSHA256 != "" {
		return Journal{}, fmt.Errorf("initial journal contains final evidence")
	}
	for _, op := range current.Operations {
		if op.StageEvidenceRecorded || op.StagedIdentity != "" || op.CompletionRecorded {
			return Journal{}, fmt.Errorf("initial journal contains operation evidence")
		}
	}
	if _, err := CheckJournalCapacity(current); err != nil {
		return Journal{}, err
	}
	indices := make(map[string]int, len(current.Operations))
	for i, operation := range current.Operations {
		indices[operation.ID] = i
	}
	total := int64(len(initial))
	previous := initial
	for index, data := range deltas {
		if len(data) > MaxJournalDeltaBytes {
			return Journal{}, fmt.Errorf("journal delta exceeds byte limit")
		}
		total += int64(len(data))
		if total > MaxJournalTotalBytes {
			return Journal{}, fmt.Errorf("journal history exceeds total byte limit")
		}
		delta, err := parseJournalDelta(data)
		if err != nil {
			return Journal{}, fmt.Errorf("invalid journal delta %d: %w", index+1, err)
		}
		if delta.Sequence != uint64(index+1) || delta.Transaction != current.Transaction || delta.PlanID != current.PlanID {
			return Journal{}, fmt.Errorf("journal delta sequence or binding is invalid")
		}
		previousHash := sha256.Sum256(previous)
		if delta.PreviousSHA256 != fmt.Sprintf("%x", previousHash) {
			return Journal{}, fmt.Errorf("journal delta predecessor changed")
		}
		next, err := applyJournalDelta(current, delta, indices)
		if err != nil {
			return Journal{}, err
		}
		current, previous = next, data
	}
	return current, nil
}

func parseJournalDelta(data []byte) (JournalDelta, error) {
	if len(data) == 0 || len(data) > MaxJournalDeltaBytes {
		return JournalDelta{}, fmt.Errorf("journal delta has invalid size")
	}
	if err := uniqueJSON(data); err != nil {
		return JournalDelta{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var delta JournalDelta
	if err := decoder.Decode(&delta); err != nil {
		return JournalDelta{}, err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return JournalDelta{}, fmt.Errorf("journal delta contains trailing data")
	}
	canonical, err := json.Marshal(delta)
	if err != nil || !bytes.Equal(canonical, data) || delta.Version != 1 || delta.Sequence == 0 || delta.Sequence > MaxJournalDeltas || !validHash(delta.PlanID) || !validHash(delta.PreviousSHA256) || delta.Transaction == "" {
		return JournalDelta{}, fmt.Errorf("invalid or noncanonical journal delta")
	}
	if len(delta.Transaction) > 128 || len(delta.OperationID) > 128 || len(delta.StagedIdentity) > 512 || strings.IndexByte(delta.OperationID, 0) >= 0 {
		return JournalDelta{}, fmt.Errorf("journal delta binding exceeds field limits")
	}
	return delta, nil
}

func journalTransition(before, after Journal) (JournalDelta, error) {
	changed := 0
	var delta JournalDelta
	for i, old := range before.Operations {
		next := after.Operations[i]
		if old.StageEvidenceRecorded != next.StageEvidenceRecorded {
			changed++
			delta.OperationID, delta.Transition, delta.StagedIdentity = old.ID, "staged", next.StagedIdentity
		} else if old.CompletionRecorded != next.CompletionRecorded {
			changed++
			delta.OperationID, delta.Transition = old.ID, "completed"
		}
	}
	if before.ManifestSHA256 != after.ManifestSHA256 {
		changed++
		delta.OperationID, delta.Transition, delta.ManifestSHA256 = "$manifest", "manifest", after.ManifestSHA256
	}
	if changed != 1 {
		return JournalDelta{}, fmt.Errorf("journal delta must encode exactly one transition")
	}
	return delta, nil
}

func applyJournalDelta(before Journal, delta JournalDelta, indices map[string]int) (Journal, error) {
	next := before
	switch delta.Transition {
	case "staged":
		if delta.OperationID == "$manifest" || delta.StagedIdentity == "" || delta.ManifestSHA256 != "" {
			return Journal{}, fmt.Errorf("invalid staging delta")
		}
		index, found := indices[delta.OperationID]
		if !found || before.Operations[index].Action == "delete" || before.Operations[index].StageEvidenceRecorded || before.Operations[index].CompletionRecorded {
			return Journal{}, fmt.Errorf("staging delta is out of transition order")
		}
		next.Operations[index].StagedIdentity = delta.StagedIdentity
		next.Operations[index].StageEvidenceRecorded = true
	case "completed":
		if delta.OperationID == "$manifest" || delta.StagedIdentity != "" || delta.ManifestSHA256 != "" {
			return Journal{}, fmt.Errorf("invalid completion delta")
		}
		index, found := indices[delta.OperationID]
		if !found || !before.Operations[index].StageEvidenceRecorded || before.Operations[index].CompletionRecorded {
			return Journal{}, fmt.Errorf("completion delta is out of transition order")
		}
		next.Operations[index].CompletionRecorded = true
	case "manifest":
		if delta.OperationID != "$manifest" || !validHash(delta.ManifestSHA256) || delta.StagedIdentity != "" || before.ManifestSHA256 != "" {
			return Journal{}, fmt.Errorf("invalid manifest delta")
		}
		for _, op := range before.Operations {
			if op.Action != "delete" && !op.CompletionRecorded {
				return Journal{}, fmt.Errorf("manifest delta precedes operation completion")
			}
		}
		next.ManifestSHA256 = delta.ManifestSHA256
	default:
		return Journal{}, fmt.Errorf("unsupported journal delta transition")
	}
	return next, nil
}
