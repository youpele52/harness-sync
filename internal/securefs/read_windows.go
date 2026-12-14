//go:build windows

package securefs

import (
	"fmt"
	"io"
	"math"
	"os"

	"golang.org/x/sys/windows"
)

// ReadPrivateRegular adds conservative owner/DACL checks to a no-follow read.
// Native Windows verification and ancestry validation remain required.
func (p *PinnedParent) ReadPrivateRegular(limit int64) ([]byte, error) {
	return p.readRegular(limit, true)
}

// ReadRegular is a no-follow Windows candidate. Native Windows verification
// remains required before any mutation path can rely on its observations.
func (p *PinnedParent) ReadRegular(limit int64) ([]byte, error) {
	return p.readRegular(limit, false)
}

func (p *PinnedParent) readRegular(limit int64, private bool) ([]byte, error) {
	if limit < 0 || limit == math.MaxInt64 {
		return nil, fmt.Errorf("invalid read limit")
	}
	if err := p.Revalidate(); err != nil {
		return nil, err
	}
	parent := p.directories[len(p.directories)-1]
	file, err := openLeafAt(parent, p.leaf)
	if err == windows.STATUS_OBJECT_NAME_NOT_FOUND || err == windows.STATUS_OBJECT_PATH_NOT_FOUND {
		if err := p.Revalidate(); err != nil {
			return nil, err
		}
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	before, err := windowsFileInfo(file)
	if err != nil {
		return nil, err
	}
	if !validWindowsIdentity(before) || before.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return nil, fmt.Errorf("definition must be an identifiable real regular file")
	}
	if private {
		if err := checkWindowsStateACL(file); err != nil {
			return nil, err
		}
	}
	var reader io.Reader = file
	if limit > 0 {
		reader = io.LimitReader(file, limit+1)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	if limit > 0 && int64(len(data)) > limit {
		return nil, fmt.Errorf("definition exceeds inspection limit")
	}
	after, err := windowsFileInfo(file)
	if err != nil || !sameWindowsContent(before, after) {
		return nil, fmt.Errorf("file changed while reading")
	}
	if private {
		if err := checkWindowsStateACL(file); err != nil {
			return nil, err
		}
	}
	reopened, err := openLeafAt(parent, p.leaf)
	if err != nil {
		return nil, fmt.Errorf("definition changed while inspecting: %w", err)
	}
	after, err = windowsFileInfo(reopened)
	reopened.Close()
	if err != nil || !sameWindowsContent(before, after) {
		return nil, fmt.Errorf("definition changed while inspecting")
	}
	if err := p.Revalidate(); err != nil {
		return nil, err
	}
	return data, nil
}

func sameWindowsContent(a, b windows.ByHandleFileInformation) bool {
	return sameWindowsObject(a, b) && a.FileSizeHigh == b.FileSizeHigh && a.FileSizeLow == b.FileSizeLow && a.LastWriteTime == b.LastWriteTime
}
