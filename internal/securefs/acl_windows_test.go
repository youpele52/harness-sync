//go:build windows

package securefs

import (
	"fmt"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsStateACLRejectsUntrustedWriters(t *testing.T) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		t.Fatal(err)
	}
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		t.Fatal(err)
	}
	owner := user.User.Sid.String()
	good, err := windows.SecurityDescriptorFromString(fmt.Sprintf("O:%sD:P(A;;FA;;;%s)(A;;FA;;;SY)(A;;FA;;;BA)", owner, owner))
	if err != nil {
		t.Fatal(err)
	}
	if err := validateWindowsStateACL(good, user.User.Sid, system, admins); err != nil {
		t.Fatalf("private ACL rejected: %v", err)
	}
	bad, err := windows.SecurityDescriptorFromString(fmt.Sprintf("O:%sD:P(A;;FA;;;%s)(A;;GW;;;WD)", owner, owner))
	if err != nil {
		t.Fatal(err)
	}
	if err := validateWindowsStateACL(bad, user.User.Sid, system, admins); err == nil {
		t.Fatal("Everyone write grant accepted")
	}
}
