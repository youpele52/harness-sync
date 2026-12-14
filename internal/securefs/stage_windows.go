//go:build windows

package securefs

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// StagedFile is a Windows candidate with no production permit constructor.
// Native Windows durability and restricted-user testing remain required.
type StagedFile struct {
	parent      *PinnedParent
	file        *os.File
	name        string
	transaction string
	planID      string
	identity    string
	digest      string
}

// StageNewFile requires a journal-bound permit and never overwrites an entry.
// Failures after creation leave the staged object for explicit recovery.
func (p *PinnedParent) StageNewFile(permit *StagePermit, name string, content []byte) (*StagedFile, error) {
	if p == nil || permit == nil || !permit.journalDurable || permit.transaction == "" || !validStagePlanID(permit.planID) {
		return nil, fmt.Errorf("durable journal authorization is unavailable")
	}
	expected := sha256.Sum256(content)
	digest := fmt.Sprintf("%x", expected)
	if permit.destination != p.destination || permit.stageName != name || permit.contentSHA256 != digest {
		return nil, fmt.Errorf("journal permit does not match staged operation")
	}
	if !ValidStageName(name) {
		return nil, fmt.Errorf("invalid staged filename")
	}
	if err := p.Revalidate(); err != nil {
		return nil, err
	}
	directory := p.directories[len(p.directories)-1]
	file, err := createWindowsStage(directory, name)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*StagedFile, error) {
		file.Close()
		return nil, fmt.Errorf("stage %s remains for recovery: %w", name, err)
	}
	if _, err := io.Copy(file, bytes.NewReader(content)); err != nil {
		return fail(err)
	}
	if err := file.Sync(); err != nil {
		return fail(err)
	}
	if err := checkWindowsStateACL(file); err != nil {
		return fail(err)
	}
	before, err := windowsFileInfo(file)
	if err != nil {
		return fail(err)
	}
	identity, err := windowsIdentity(before)
	if err != nil {
		return fail(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return fail(err)
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return fail(err)
	}
	after, err := windowsFileInfo(file)
	if err != nil || !sameWindowsContent(before, after) || !bytes.Equal(hash.Sum(nil), expected[:]) {
		return fail(fmt.Errorf("staged object changed while verifying"))
	}
	reopened, err := openLeafAt(directory, name)
	if err != nil {
		return fail(err)
	}
	named, namedErr := windowsFileInfo(reopened)
	reopened.Close()
	if namedErr != nil || !sameWindowsContent(before, named) {
		return fail(fmt.Errorf("staged path changed"))
	}
	if err := p.Revalidate(); err != nil {
		return fail(err)
	}
	if err := windows.FlushFileBuffers(windows.Handle(directory.Fd())); err != nil {
		return fail(fmt.Errorf("directory flush unavailable: %w", err))
	}
	reopened, err = openLeafAt(directory, name)
	if err != nil {
		return fail(err)
	}
	named, namedErr = windowsFileInfo(reopened)
	reopened.Close()
	if namedErr != nil || !sameWindowsContent(before, named) {
		return fail(fmt.Errorf("staged path changed after flush"))
	}
	if err := checkWindowsStateACL(file); err != nil {
		return fail(err)
	}
	if err := p.Revalidate(); err != nil {
		return fail(err)
	}
	return &StagedFile{parent: p, file: file, name: name, transaction: permit.transaction, planID: permit.planID, identity: identity, digest: digest}, nil
}

func createWindowsStage(parent *os.File, name string) (*os.File, error) {
	unicodeName, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return nil, err
	}
	attributes := windows.OBJECT_ATTRIBUTES{Length: uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})), RootDirectory: windows.Handle(parent.Fd()), ObjectName: unicodeName, Attributes: windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE}
	var handle windows.Handle
	var status windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&handle, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE, &attributes, &status, nil, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_CREATE, windows.FILE_NON_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("create stage: %w", err)
	}
	file := os.NewFile(uintptr(handle), name)
	if file == nil {
		windows.CloseHandle(handle)
		return nil, fmt.Errorf("stage %s has invalid handle; inspect manually", name)
	}
	return file, nil
}

func (s *StagedFile) Evidence() StageEvidence {
	if s == nil {
		return StageEvidence{}
	}
	return StageEvidence{Transaction: s.transaction, PlanID: s.planID, Name: s.name, Identity: s.identity, ContentSHA256: s.digest}
}

func (s *StagedFile) Close() error {
	if s == nil || s.file == nil {
		return fmt.Errorf("staged file is closed")
	}
	err := s.file.Close()
	s.file = nil
	return err
}
