package handoff

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// effectiveHomeLookup resolves the OS account home without trusting environment
// variables. Tests inject this boundary so they never need an account fixture.
var effectiveHomeLookup = systemEffectiveHome

func verifiedEffectiveHome() (string, error) {
	home, err := effectiveHomeLookup()
	if err != nil || home == "" || !filepath.IsAbs(home) || filepath.Clean(home) != home {
		return "", errors.New("effective OS account home could not be verified")
	}
	envName := "HOME"
	if runtime.GOOS == "windows" {
		envName = "USERPROFILE"
	}
	if os.Getenv(envName) != home {
		return "", errors.New("environment home differs from the effective OS account home")
	}
	info, err := os.Stat(home)
	if err != nil || !info.IsDir() {
		return "", errors.New("effective OS account home is unavailable")
	}
	return home, nil
}
