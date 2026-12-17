package syncer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"harness-sync/internal/state"
)

func validAssistFixture() AssistRecord {
	return AssistRecord{Operation: "sync", Code: "conflict", Source: "opencode", Version: "v1.2.3", OS: runtime.GOOS, Arch: runtime.GOARCH, Targets: []string{"codex"}, Exit: 3}
}

func TestAssistStorageRoundTripAndClearIsolation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if settings, records, err := ReadAssist(dir); err != nil || len(records) != 0 || settings != (AssistSettings{}) {
		t.Fatalf("read missing: %#v %#v %v", settings, records, err)
	}
	settings := AssistSettings{Harness: "claude-code", Method: "copy-launch"}
	if err := ConfigureAssist(dir, settings); err != nil {
		t.Fatal(err)
	}
	record, err := SaveAssist(dir, validAssistFixture())
	if err != nil {
		t.Fatal(err)
	}
	if !ValidAssistID(record.ID) || record.Time.Location() != time.UTC {
		t.Fatalf("bad generated identity/time: %#v", record)
	}
	gotSettings, records, err := ReadAssist(dir)
	if err != nil || gotSettings != settings || len(records) != 1 || records[0].ID != record.ID {
		t.Fatalf("read round trip: %#v %#v %v", gotSettings, records, err)
	}
	if err := ConfigureAssist(dir, AssistSettings{}); err != nil {
		t.Fatal(err)
	}
	gotSettings, records, err = ReadAssist(dir)
	if err != nil || gotSettings != (AssistSettings{}) || len(records) != 1 {
		t.Fatalf("settings reset changed history: %#v %#v %v", gotSettings, records, err)
	}
	if err := ConfigureAssist(dir, settings); err != nil {
		t.Fatal(err)
	}
	if err := ClearAssist(dir); err != nil {
		t.Fatal(err)
	}
	gotSettings, records, err = ReadAssist(dir)
	if err != nil || gotSettings != settings || len(records) != 0 {
		t.Fatalf("clear changed settings or retained history: %#v %#v %v", gotSettings, records, err)
	}
}

func TestAssistDisabledAndBounds(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := ConfigureAssist(dir, AssistSettings{HistoryDisabled: true}); err != nil {
		t.Fatal(err)
	}
	record, err := SaveAssist(dir, validAssistFixture())
	if err != nil || record.ID != "" {
		t.Fatalf("disabled write: %#v %v", record, err)
	}
	if _, records, err := ReadAssist(dir); err != nil || len(records) != 0 {
		t.Fatalf("disabled read: %#v %v", records, err)
	}
	if ValidAssistID("../not-an-id") || ValidAssistID("ABCDEF00000000000000000000000000") {
		t.Fatal("accepted malformed ID")
	}
	bad := validAssistFixture()
	bad.Code = "secret text"
	if _, err := SaveAssist(dir, bad); err == nil {
		t.Fatal("accepted free-text code")
	}
	bad = validAssistFixture()
	bad.Source = "unknown"
	if _, err := SaveAssist(dir, bad); err == nil {
		t.Fatal("accepted unknown source")
	}
}

func TestAssistHistoryNewestFirstExpiresAndCaps(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	for i := 0; i < assistHistoryLimit+2; i++ {
		if _, err := SaveAssist(dir, validAssistFixture()); err != nil {
			t.Fatal(err)
		}
	}
	_, records, err := ReadAssist(dir)
	if err != nil || len(records) != assistHistoryLimit {
		t.Fatalf("bounded read: %d %v", len(records), err)
	}
	for i := 1; i < len(records); i++ {
		if records[i].Time.After(records[i-1].Time) {
			t.Fatal("records are not newest first")
		}
	}
	if err := withAssistStore(dir, false, func(root *os.Root, _ *state.MutationLock) error {
		records[0].Time = time.Now().UTC().Add(-assistMaxAge - time.Minute)
		return writeAssistFile(root, assistHistoryFile, mustAssistJSON(assistHistory{Version: 1, Records: records}))
	}); err != nil {
		t.Fatal(err)
	}
	_, records, err = ReadAssist(dir)
	if err != nil || len(records) != assistHistoryLimit-1 {
		t.Fatalf("expiry was not applied: %d %v", len(records), err)
	}
}

func TestAssistMalformedHistoryAndUnsafeStoreFailClosed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if _, err := SaveAssist(dir, validAssistFixture()); err != nil {
		t.Fatal(err)
	}
	if err := withAssistStore(dir, false, func(root *os.Root, _ *state.MutationLock) error {
		return writeAssistFile(root, assistHistoryFile, []byte(`{"version":1,"records":[{"id":"bad"}]}`))
	}); err != nil {
		t.Fatal(err)
	}
	if _, records, err := ReadAssist(dir); err == nil || records != nil {
		t.Fatalf("corruption not rejected: %#v %v", records, err)
	}
	link := filepath.Join(t.TempDir(), "linked-state")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadAssist(link); err == nil {
		t.Fatal("accepted redirected state root")
	}
}

func mustAssistJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return append(data, '\n')
}

func TestAssistJSONRejectsDuplicateKeys(t *testing.T) {
	var settings AssistSettings
	if err := decodeAssist([]byte(`{"method":"display","method":"copy"}`), &settings); err == nil {
		t.Fatal("accepted duplicate JSON key")
	}
}

func TestAssistLockContentionRetriesForReadsAndWrites(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if _, err := SaveAssist(dir, validAssistFixture()); err != nil {
		t.Fatal(err)
	}
	locked := make(chan struct{})
	release := make(chan struct{})
	lockDone := make(chan error, 1)
	go func() {
		lockDone <- withAssistStore(dir, false, func(_ *os.Root, _ *state.MutationLock) error {
			close(locked)
			<-release
			return nil
		})
	}()
	<-locked
	readDone := make(chan error, 1)
	go func() {
		_, records, err := ReadAssist(dir)
		if err == nil && len(records) == 0 {
			err = os.ErrNotExist
		}
		readDone <- err
	}()
	writeDone := make(chan error, 1)
	go func() {
		_, err := SaveAssist(dir, validAssistFixture())
		writeDone <- err
	}()
	time.Sleep(40 * time.Millisecond)
	close(release)
	if err := <-lockDone; err != nil {
		t.Fatal(err)
	}
	if err := <-readDone; err != nil {
		t.Fatalf("contended read failed: %v", err)
	}
	if err := <-writeDone; err != nil {
		t.Fatalf("contended write failed: %v", err)
	}
}

func TestConcurrentFirstAssistWritersRetryLockCreateRace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	const writers = 24
	start := make(chan struct{})
	errs := make(chan error, writers)
	for i := 0; i < writers; i++ {
		go func() {
			<-start
			_, err := SaveAssist(dir, validAssistFixture())
			errs <- err
		}()
	}
	close(start)
	for i := 0; i < writers; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent first write failed: %v", err)
		}
	}
	_, records, err := ReadAssist(dir)
	if err != nil || len(records) != assistHistoryLimit {
		t.Fatalf("concurrent history: %d records, %v", len(records), err)
	}
}
