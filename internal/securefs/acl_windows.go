//go:build windows

package securefs

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// checkWindowsStateACL conservatively rejects unrecognized ACE formats and
// write grants to principals other than the current user, SYSTEM or local
// Administrators. It is a candidate pending native Windows validation and does
// not establish ancestry trust or authorize writes.
func checkWindowsStateACL(file *os.File) error {
	security, err := windows.GetSecurityInfo(windows.Handle(file.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("read state security descriptor: %w", err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || user == nil || user.User.Sid == nil {
		return fmt.Errorf("current user identity is unavailable")
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return err
	}
	administrators, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return err
	}
	return validateWindowsStateACL(security, user.User.Sid, system, administrators)
}

func validateWindowsStateACL(security *windows.SECURITY_DESCRIPTOR, user, system, administrators *windows.SID) error {
	if security == nil || user == nil || system == nil || administrators == nil {
		return fmt.Errorf("state security identities are unavailable")
	}
	owner, _, err := security.Owner()
	if err != nil || owner == nil {
		return fmt.Errorf("state owner is unavailable")
	}
	if !owner.Equals(user) {
		return fmt.Errorf("state object must be owned by the current user")
	}
	dacl, _, err := security.DACL()
	if err != nil || dacl == nil {
		return fmt.Errorf("state object has no verifiable discretionary ACL")
	}
	const deleteChild = 0x00000040
	const writeMask = uint32(windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | windows.FILE_WRITE_EA | windows.FILE_WRITE_ATTRIBUTES | deleteChild | windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER | windows.GENERIC_WRITE | windows.GENERIC_ALL | windows.MAXIMUM_ALLOWED)
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil || ace == nil {
			return fmt.Errorf("state ACL entry could not be inspected")
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE && ace.Header.AceType != windows.ACCESS_DENIED_ACE_TYPE {
			return fmt.Errorf("state ACL contains an unsupported entry type")
		}
		if ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE || ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 || uint32(ace.Mask)&writeMask == 0 {
			continue
		}
		if uintptr(ace.Header.AceSize) < unsafe.Offsetof(ace.SidStart)+8 {
			return fmt.Errorf("state ACL entry is malformed")
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if !sid.IsValid() {
			return fmt.Errorf("state ACL contains an invalid principal")
		}
		if !sid.Equals(user) && !sid.Equals(system) && !sid.Equals(administrators) {
			return fmt.Errorf("state ACL grants write access to an untrusted principal")
		}
	}
	return nil
}
