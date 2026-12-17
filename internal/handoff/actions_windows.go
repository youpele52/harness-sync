//go:build windows

package handoff

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/term"
)

var isTerminal = func(file *os.File) bool { return term.IsTerminal(int(file.Fd())) }
var runLauncher = func(path, home string, args ...string) (bool, error) {
	cmd := exec.Command(path, args...)
	cmd.Dir, cmd.Env = home, launcherEnvironment(home)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return false, err
	}
	return true, nil
}
var copyText = copyWindows

func clipboardLabel() string { return "Windows clipboard (native Unicode; history excluded)" }

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
	gmemZeroInit  = 0x0040
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	openClipboardProc       = user32.NewProc("OpenClipboard")
	emptyClipboardProc      = user32.NewProc("EmptyClipboard")
	setClipboardDataProc    = user32.NewProc("SetClipboardData")
	closeClipboardProc      = user32.NewProc("CloseClipboard")
	registerClipboardFormat = user32.NewProc("RegisterClipboardFormatW")
	createWindowExProc      = user32.NewProc("CreateWindowExW")
	destroyWindowProc       = user32.NewProc("DestroyWindow")
	getModuleHandleProc     = kernel32.NewProc("GetModuleHandleW")
	globalAllocProc         = kernel32.NewProc("GlobalAlloc")
	globalLockProc          = kernel32.NewProc("GlobalLock")
	globalUnlockProc        = kernel32.NewProc("GlobalUnlock")
	globalFreeProc          = kernel32.NewProc("GlobalFree")
	rtlMoveMemoryProc       = kernel32.NewProc("RtlMoveMemory")
)

func copyWindows(_ string, text string) (bool, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	utf16, err := syscall.UTF16FromString(text)
	if err != nil {
		return false, err
	}
	owner, created, err := clipboardOwnerWindow()
	if err != nil {
		return false, err
	}
	if err := openClipboardBounded(owner); err != nil {
		if created {
			destroyWindowProc.Call(owner)
		}
		return false, err
	}
	defer func() {
		closeClipboardProc.Call()
		if created {
			destroyWindowProc.Call(owner)
		}
	}()
	if ok, _, callErr := emptyClipboardProc.Call(); ok == 0 {
		return false, winCallError(callErr, "Windows clipboard operation failed")
	}
	historyFormat, err := syscall.UTF16PtrFromString("ExcludeClipboardContentFromMonitorProcessing")
	if err != nil {
		return false, err
	}
	format, _, callErr := registerClipboardFormat.Call(uintptr(unsafe.Pointer(historyFormat)))
	if format == 0 {
		return false, winCallError(callErr, "could not register clipboard history exclusion")
	}
	if err := setClipboardBytes(uintptr(format), nil); err != nil {
		return false, err
	}
	buffer := make([]byte, len(utf16)*2)
	for i, unit := range utf16 {
		buffer[i*2] = byte(unit)
		buffer[i*2+1] = byte(unit >> 8)
	}
	if err := setClipboardBytes(cfUnicodeText, buffer); err != nil {
		return false, err
	}
	return true, nil
}

func clipboardOwnerWindow() (uintptr, bool, error) {
	className, _ := syscall.UTF16PtrFromString("STATIC")
	windowName, _ := syscall.UTF16PtrFromString("harness-sync clipboard")
	module, _, _ := getModuleHandleProc.Call(0)
	const wsPopup = 0x80000000
	owner, _, callErr := createWindowExProc.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(windowName)), wsPopup, 0, 0, 0, 0, 0, 0, module, 0)
	if owner == 0 {
		return 0, false, winCallError(callErr, "could not create clipboard owner window")
	}
	return owner, true, nil
}

func openClipboardBounded(owner uintptr) error {
	for attempt := 0; attempt < 20; attempt++ {
		if ok, _, _ := openClipboardProc.Call(owner); ok != 0 {
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	return errors.New("could not open Windows clipboard within 500 milliseconds")
}

func winCallError(err error, fallback string) error {
	if err == nil || err == syscall.Errno(0) {
		return errors.New(fallback)
	}
	return err
}

func setClipboardBytes(format uintptr, data []byte) error {
	size := uintptr(len(data))
	if size == 0 {
		size = 1
	}
	handle, _, callErr := globalAllocProc.Call(gmemMoveable|gmemZeroInit, size)
	if handle == 0 {
		return winCallError(callErr, "Windows clipboard memory operation failed")
	}
	locked, _, callErr := globalLockProc.Call(handle)
	if locked == 0 {
		globalFreeProc.Call(handle)
		return winCallError(callErr, "Windows clipboard memory operation failed")
	}
	if len(data) > 0 {
		rtlMoveMemoryProc.Call(locked, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	}
	globalUnlockProc.Call(handle)
	result, _, callErr := setClipboardDataProc.Call(format, handle)
	if result == 0 {
		globalFreeProc.Call(handle)
		return winCallError(callErr, "could not publish clipboard data")
	}
	return nil
}
