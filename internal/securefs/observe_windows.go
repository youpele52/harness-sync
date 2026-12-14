//go:build windows

package securefs

import (
	"crypto/sha256"
	"fmt"
	"io"
	"math"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Observe is a Windows candidate that never treats a reparse point as an owned
// symlink. Native Windows validation and exact link-target handling remain
// required before any write path may rely on this observation.
func (p *PinnedParent) Observe() (Observation, error) { return p.observeBounded(0) }

// ObserveBounded is a Windows candidate; native validation remains required.
func (p *PinnedParent) ObserveBounded(limit int64) (Observation, error) {
	if limit <= 0 || limit == math.MaxInt64 {
		return Observation{}, fmt.Errorf("invalid observation limit")
	}
	return p.observeBounded(limit)
}

func (p *PinnedParent) observeBounded(limit int64) (Observation, error) {
	if err := p.Revalidate(); err != nil {
		return Observation{}, err
	}
	parent := p.directories[len(p.directories)-1]
	file, err := openLeafAt(parent, p.leaf)
	if err == windows.STATUS_OBJECT_NAME_NOT_FOUND || err == windows.STATUS_OBJECT_PATH_NOT_FOUND {
		if err := p.Revalidate(); err != nil {
			return Observation{}, err
		}
		return Observation{Kind: "absent"}, nil
	}
	if err != nil {
		return Observation{}, err
	}
	defer file.Close()
	before, err := windowsFileInfo(file)
	if err != nil {
		return Observation{}, err
	}
	if !validWindowsIdentity(before) {
		return Observation{}, fmt.Errorf("Windows file identity is unavailable")
	}
	identity, err := windowsIdentity(before)
	if err != nil {
		return Observation{}, err
	}
	result := Observation{Kind: "other", Device: uint64(before.VolumeSerialNumber), Inode: uint64(before.FileIndexHigh)<<32 | uint64(before.FileIndexLow), HardLinkCount: uint64(before.NumberOfLinks), Identity: identity}
	if before.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		result.Kind = "reparse"
	} else if before.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		result.Kind = "directory"
	} else {
		result.Kind = "file"
		hash := sha256.New()
		var reader io.Reader = file
		if limit > 0 {
			reader = io.LimitReader(file, limit+1)
		}
		count, err := io.Copy(hash, reader)
		if err != nil {
			return Observation{}, err
		}
		if limit > 0 && count > limit {
			return Observation{}, fmt.Errorf("observed file exceeds inspection limit")
		}
		after, err := windowsFileInfo(file)
		if err != nil || !sameWindowsObject(before, after) || before.FileSizeHigh != after.FileSizeHigh || before.FileSizeLow != after.FileSizeLow || before.LastWriteTime != after.LastWriteTime {
			return Observation{}, fmt.Errorf("file changed while reading")
		}
		result.ContentSHA256 = fmt.Sprintf("%x", hash.Sum(nil))
	}
	reopened, err := openLeafAt(parent, p.leaf)
	if err != nil {
		return Observation{}, fmt.Errorf("destination changed while inspecting: %w", err)
	}
	after, err := windowsFileInfo(reopened)
	reopened.Close()
	if err != nil || !sameWindowsObject(before, after) || (result.Kind == "file" && (before.FileSizeHigh != after.FileSizeHigh || before.FileSizeLow != after.FileSizeLow || before.LastWriteTime != after.LastWriteTime)) {
		return Observation{}, fmt.Errorf("destination changed while inspecting")
	}
	if err := p.Revalidate(); err != nil {
		return Observation{}, err
	}
	return result, nil
}

func openLeafAt(parent *os.File, name string) (*os.File, error) {
	unicodeName, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return nil, err
	}
	attributes := windows.OBJECT_ATTRIBUTES{Length: uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})), RootDirectory: windows.Handle(parent.Fd()), ObjectName: unicodeName, Attributes: windows.OBJ_CASE_INSENSITIVE}
	var handle windows.Handle
	var status windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&handle, windows.FILE_GENERIC_READ, &attributes, &status, nil, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN, windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(handle), name)
	if file == nil {
		windows.CloseHandle(handle)
		return nil, fmt.Errorf("invalid leaf handle")
	}
	return file, nil
}

func windowsFileInfo(file *os.File) (windows.ByHandleFileInformation, error) {
	var info windows.ByHandleFileInformation
	err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &info)
	return info, err
}

func windowsIdentity(info windows.ByHandleFileInformation) (string, error) {
	if !validWindowsIdentity(info) || (info.CreationTime.HighDateTime == 0 && info.CreationTime.LowDateTime == 0) {
		return "", fmt.Errorf("Windows file creation identity unavailable")
	}
	return fmt.Sprintf("windows:%d:%d:%d:%d:%d", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow, info.CreationTime.HighDateTime, info.CreationTime.LowDateTime), nil
}

func validWindowsIdentity(info windows.ByHandleFileInformation) bool {
	return info.VolumeSerialNumber != 0 && (info.FileIndexHigh != 0 || info.FileIndexLow != 0)
}

func sameWindowsObject(a, b windows.ByHandleFileInformation) bool {
	return validWindowsIdentity(a) && validWindowsIdentity(b) && a.VolumeSerialNumber == b.VolumeSerialNumber && a.FileIndexHigh == b.FileIndexHigh && a.FileIndexLow == b.FileIndexLow && a.CreationTime == b.CreationTime && a.FileAttributes == b.FileAttributes
}
