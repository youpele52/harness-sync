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
	uid := strconv.Itoa(os.Geteuid())
	out, err := exec.CommandContext(ctx, "/usr/bin/dscl", "-q", ".", "-search", "/Users", "UniqueID", uid).Output()
	if err != nil {
		return "", fmt.Errorf("resolve account uid: %w", err)
	}
	account, err := accountForUID(string(out), uid)
	if err != nil {
		return "", err
	}
	ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	home, err := exec.CommandContext(ctx, "/usr/bin/dscl", "-q", ".", "-read", "/Users/"+account, "NFSHomeDirectory").Output()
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

func accountForUID(output, uid string) (string, error) {
	fields := strings.Fields(output)
	// dscl prints either a scalar UID or a parenthesized, multiline UniqueID array.
	switch {
	case len(fields) == 6 && fields[1] == "UniqueID" && fields[2] == "=" && fields[3] == "(" && fields[5] == ")":
		fields = []string{fields[0], fields[4]}
	case len(fields) == 4 && fields[1] == "UniqueID" && fields[2] == "=":
		fields = []string{fields[0], fields[3]}
	}
	if len(fields) != 2 || fields[1] != uid || fields[0] == "." || fields[0] == ".." || strings.ContainsAny(fields[0], "/\\\x00") {
		return "", errors.New("Directory Services returned no unambiguous account for uid")
	}
	return fields[0], nil
}
