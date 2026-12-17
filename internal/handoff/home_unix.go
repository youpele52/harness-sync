//go:build !windows && !darwin

package handoff

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// systemEffectiveHome reads the account database directly. In particular it
// does not use os/user.Current, whose pure-Go fallback may trust $HOME.
func systemEffectiveHome() (string, error) {
	file, err := os.Open("/etc/passwd")
	if err != nil {
		return "", err
	}
	defer file.Close()
	target := strconv.Itoa(os.Getuid())
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), ":")
		if len(fields) >= 6 && fields[2] == target && fields[5] != "" {
			return fields[5], nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("uid %s has no passwd home", target)
}
