//go:build darwin

package handoff

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// systemEffectiveHome uses the local Directory Services database, not HOME.
// Every dscl operation is bounded so an unavailable directory cannot hang.
func systemEffectiveHome() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	uid := strconv.Itoa(os.Getuid())
	out, err := exec.CommandContext(ctx, "/usr/bin/dscl", "-q", ".", "-search", "/Users", "UniqueID", uid).Output()
	if err != nil {
		return "", fmt.Errorf("resolve account uid: %w", err)
	}
	fields := strings.Fields(string(out))
	if len(fields) < 2 || fields[len(fields)-1] != uid || strings.ContainsAny(fields[0], "/\\\n\r") {
		return "", errors.New("Directory Services returned no unambiguous account for uid")
	}
	ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	home, err := exec.CommandContext(ctx, "/usr/bin/dscl", "-q", ".", "-read", "/Users/"+fields[0], "NFSHomeDirectory").Output()
	if err != nil {
		return "", fmt.Errorf("resolve account home: %w", err)
	}
	line := strings.TrimSpace(string(home))
	line = strings.TrimPrefix(line, "NFSHomeDirectory:")
	line = strings.TrimSpace(line)
	if line == "" || strings.ContainsAny(line, "\x00\r\n") {
		return "", errors.New("Directory Services returned malformed account home")
	}
	return line, nil
}
