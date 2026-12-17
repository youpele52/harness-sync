//go:build windows

package handoff

import "os/user"

func systemEffectiveHome() (string, error) {
	account, err := user.Current() // Windows resolves the token account through the OS.
	if err != nil {
		return "", err
	}
	return account.HomeDir, nil
}
