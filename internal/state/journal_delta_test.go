package state

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func deltaFixtureJournal(t *testing.T, count int) Journal {
	t.Helper()
	journal := Journal{Version: 2, Transaction: "fixture-txn", PlanID: strings.Repeat("a", 64), ManifestGeneration: "absent", Operations: make([]JournalOperation, count)}
	for i := range journal.Operations {
		journal.Operations[i] = JournalOperation{ID: fmt.Sprintf("op-%05d", i), Destination: filepath.Join(os.TempDir(), "journal-fixture", fmt.Sprintf("target-%05d", i)), Action: "create", Kind: "file", Precondition: JournalPrecondition{Kind: "absent"}, Desired: strings.Repeat("b", 64), StageName: fmt.Sprintf(".harness-sync-stage-%032x", i)}
	}
	return journal
}

func applyTestDelta(t *testing.T, sequence uint64, prior []byte, current, next Journal) []byte {
	t.Helper()
	encoded, err := EncodeJournalDelta(sequence, prior, current, next)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func TestJournalDeltaReplayAndRejectsBrokenHistories(t *testing.T) {
	base := deltaFixtureJournal(t, 1)
	initial, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	staged := base
	staged.Operations = append([]JournalOperation(nil), base.Operations...)
	staged.Operations[0].StageEvidenceRecorded, staged.Operations[0].StagedIdentity = true, "device:inode:42"
	first := applyTestDelta(t, 1, initial, base, staged)
	completed := staged
	completed.Operations = append([]JournalOperation(nil), staged.Operations...)
	completed.Operations[0].CompletionRecorded = true
	second := applyTestDelta(t, 2, first, staged, completed)
	final := completed
	final.ManifestSHA256 = strings.Repeat("d", 64)
	third := applyTestDelta(t, 3, second, completed, final)
	got, err := ReplayJournalDeltas(initial, [][]byte{first, second, third})
	if err != nil || got.ManifestSHA256 != final.ManifestSHA256 || !got.Operations[0].CompletionRecorded {
		t.Fatalf("replay result %+v: %v", got, err)
	}
	if pending, err := ReplayJournalDeltas(initial, [][]byte{first}); err != nil || pending.Operations[0].CompletionRecorded {
		t.Fatalf("valid interruption prefix was not pending: %+v %v", pending, err)
	}
	for name, chain := range map[string][][]byte{
		"truncated": {first, second[:len(second)-1]},
		"gap":       {first, third},
		"reordered": {second, first},
		"duplicate": {first, first},
		"tail":      {first, append(append([]byte(nil), second...), ' ')},
		"oversized": {make([]byte, MaxJournalDeltaBytes+1)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReplayJournalDeltas(initial, chain); err == nil {
				t.Fatal("invalid history accepted")
			}
		})
	}
	duplicateKey := strings.Replace(string(first), `"version":1`, `"version":1,"version":1`, 1)
	if _, err := ReplayJournalDeltas(initial, [][]byte{[]byte(duplicateKey)}); err == nil {
		t.Fatal("duplicate JSON key accepted")
	}
}

func TestJournalDeltaRejectsInvalidTransitionsAndBindings(t *testing.T) {
	base := deltaFixtureJournal(t, 1)
	initial, _ := json.Marshal(base)
	staged := base
	staged.Operations = append([]JournalOperation(nil), base.Operations...)
	staged.Operations[0].StageEvidenceRecorded, staged.Operations[0].StagedIdentity = true, "identity"
	delta, err := EncodeJournalDelta(1, initial, base, staged)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*JournalDelta){
		func(d *JournalDelta) { d.Transaction = "other" },
		func(d *JournalDelta) { d.PlanID = strings.Repeat("e", 64) },
		func(d *JournalDelta) { d.OperationID = "other" },
		func(d *JournalDelta) { d.Transition = "completed" },
		func(d *JournalDelta) { d.StagedIdentity = "" },
	} {
		var parsed JournalDelta
		if err := json.Unmarshal(delta, &parsed); err != nil {
			t.Fatal(err)
		}
		mutate(&parsed)
		data, _ := json.Marshal(parsed)
		if _, err := ReplayJournalDeltas(initial, [][]byte{data}); err == nil {
			t.Fatal("invalid delta transition or binding accepted")
		}
	}
}

func TestJournalCapacityWorstCaseEdges(t *testing.T) {
	if _, err := CheckJournalCapacity(deltaFixtureJournal(t, MaxJournalOperations+1)); err == nil {
		t.Fatal("operation count beyond limit accepted")
	}
	low, high := 0, MaxJournalOperations
	for low < high {
		middle := (low + high + 1) / 2
		if _, err := CheckJournalCapacity(deltaFixtureJournal(t, middle)); err == nil {
			low = middle
		} else {
			high = middle - 1
		}
	}
	budget, err := CheckJournalCapacity(deltaFixtureJournal(t, low))
	if err != nil || budget.TotalBytes > MaxJournalTotalBytes {
		t.Fatalf("exact accepted capacity %d: %+v %v", low, budget, err)
	}
	if _, err := CheckJournalCapacity(deltaFixtureJournal(t, low+1)); err == nil {
		t.Fatal("one-past worst-case capacity accepted")
	}
}

func benchmarkJournalHistory(b *testing.B, count int) ([]byte, [][]byte) {
	b.Helper()
	journal := Journal{Version: 2, Transaction: "benchmark", PlanID: strings.Repeat("a", 64), ManifestGeneration: "absent", Operations: make([]JournalOperation, count)}
	for i := range journal.Operations {
		journal.Operations[i] = JournalOperation{ID: fmt.Sprintf("op-%05d", i), Destination: filepath.Join(filepath.VolumeName(os.TempDir())+string(filepath.Separator), "benchmark", fmt.Sprintf("target-%05d", i)), Action: "create", Kind: "file", Precondition: JournalPrecondition{Kind: "absent"}, Desired: strings.Repeat("b", 64), StageName: fmt.Sprintf(".harness-sync-stage-%032x", i)}
	}
	initial, err := json.Marshal(journal)
	if err != nil {
		b.Fatal(err)
	}
	deltas := make([][]byte, 0, 2*count+1)
	previous := initial
	appendDelta := func(delta JournalDelta) {
		delta.Version, delta.Sequence = 1, uint64(len(deltas)+1)
		delta.Transaction, delta.PlanID = journal.Transaction, journal.PlanID
		digest := sha256.Sum256(previous)
		delta.PreviousSHA256 = fmt.Sprintf("%x", digest)
		encoded, err := json.Marshal(delta)
		if err != nil {
			b.Fatal(err)
		}
		deltas, previous = append(deltas, encoded), encoded
	}
	for i, operation := range journal.Operations {
		appendDelta(JournalDelta{OperationID: operation.ID, Transition: "staged", StagedIdentity: fmt.Sprintf("id:%d", i)})
		appendDelta(JournalDelta{OperationID: operation.ID, Transition: "completed"})
	}
	appendDelta(JournalDelta{OperationID: "$manifest", Transition: "manifest", ManifestSHA256: strings.Repeat("d", 64)})
	return initial, deltas
}

func BenchmarkJournalReplaySizes(b *testing.B) {
	for _, item := range []struct {
		name  string
		count int
	}{
		{name: "current-26", count: 26},
		{name: "large-3500", count: 3500},
		{name: "interrupted-1750-of-3500", count: 3500},
	} {
		b.Run(item.name, func(b *testing.B) {
			initial, deltas := benchmarkJournalHistory(b, item.count)
			if strings.HasPrefix(item.name, "interrupted") {
				deltas = deltas[:len(deltas)/2]
			}
			var bytes int
			for _, delta := range deltas {
				bytes += len(delta)
			}
			b.ResetTimer()
			b.ReportMetric(float64(len(initial)+bytes), "history-B")
			b.ReportMetric(float64(len(deltas)), "deltas/op")
			for i := 0; i < b.N; i++ {
				if _, err := ReplayJournalDeltas(initial, deltas); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestV2IntentBoundsEscapedDeltaEvidence(t *testing.T) {
	journal := deltaFixtureJournal(t, 1)
	journal.Transaction = strings.Repeat("<", 128)
	journal.Operations[0].ID = strings.Repeat("<", 128)
	initial, err := json.Marshal(journal)
	if err != nil {
		t.Fatal(err)
	}
	staged := journal
	staged.Operations = append([]JournalOperation(nil), journal.Operations...)
	staged.Operations[0].StageEvidenceRecorded = true
	staged.Operations[0].StagedIdentity = strings.Repeat("<", 512)
	delta, err := EncodeJournalDelta(1, initial, journal, staged)
	if err != nil {
		t.Fatal(err)
	}
	if len(delta) > MaxJournalDeltaBytes {
		t.Fatalf("worst-case escaped allowed evidence exceeds limit: %d bytes", len(delta))
	}
}

func TestReadJournalRequiresCanonicalEvidenceFreeV2Intent(t *testing.T) {
	base := t.TempDir()
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	journal := deltaFixtureJournal(t, 1)
	journal.Operations[0].StageEvidenceRecorded = true
	journal.Operations[0].StagedIdentity = "linux:1:2:3:4:5"
	data, err := json.Marshal(journal)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "pending.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadJournal(root); err == nil {
		t.Fatal("v2 intent with pre-recorded evidence accepted without deltas")
	}
	if err := os.WriteFile(filepath.Join(base, "pending.json"), append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadJournal(root); err == nil {
		t.Fatal("noncanonical v2 intent accepted")
	}
}
