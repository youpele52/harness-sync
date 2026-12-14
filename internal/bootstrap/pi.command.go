package bootstrap

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const piTimeout = 30 * time.Second
const maxOutput = 64 * 1024

type systemRunner struct{}

func (systemRunner) run(root string, args ...string) (commandResult, error) {
	binary, err := exec.LookPath("pi")
	if err != nil {
		return commandResult{}, errors.New("Pi CLI was not found; install Pi or run without bootstrap")
	}
	ctx, cancel := context.WithTimeout(context.Background(), piTimeout)
	defer cancel()
	command, err := makeCommand(ctx, binary, args...)
	if err != nil {
		return commandResult{}, err
	}
	command.Dir = root
	command.Env = piEnvironment(root)
	var stdout, stderr cappedBuffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err = command.Run()
	result := commandResult{
		stdout: stdout.String(), stderr: stderr.String(),
		truncated: stdout.truncated || stderr.truncated,
	}
	if ctx.Err() == context.DeadlineExceeded {
		return commandResult{}, fmt.Errorf("Pi command timed out after %s: %s", piTimeout, args[0])
	}
	if err == nil {
		return result, nil
	}
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		result.code = exitError.ExitCode()
		return result, nil
	}
	return commandResult{}, fmt.Errorf("could not run Pi CLI: %w", err)
}

func piEnvironment(root string) []string {
	allowed := map[string]bool{"HOME": true, "PATH": true, "PI_CODING_AGENT_DIR": true, "LANG": true, "LC_ALL": true}
	if runtime.GOOS == "windows" {
		for _, key := range []string{"SYSTEMROOT", "WINDIR", "TEMP", "TMP", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "PATHEXT", "COMSPEC"} {
			allowed[key] = true
		}
	}
	result := make([]string, 0, len(allowed)+1)
	for _, entry := range os.Environ() {
		key, _, ok := strings.Cut(entry, "=")
		if ok && allowed[strings.ToUpper(key)] && !strings.EqualFold(key, "PI_CODING_AGENT_DIR") {
			result = append(result, entry)
		}
	}
	return append(result, "PI_CODING_AGENT_DIR="+root)
}

type cappedBuffer struct {
	bytes.Buffer
	truncated bool
}

func (buffer *cappedBuffer) Write(value []byte) (int, error) {
	originalLength := len(value)
	remaining := maxOutput - buffer.Len()
	if remaining <= 0 {
		buffer.truncated = buffer.truncated || originalLength > 0
		return originalLength, nil
	}
	if len(value) > remaining {
		value = value[:remaining]
		buffer.truncated = true
	}
	_, _ = buffer.Buffer.Write(value)
	return originalLength, nil
}

func sanitizeDiagnostic(value string) string {
	for _, marker := range []string{"api_key", "api-key", "authorization", "password", "secret", "token"} {
		lower := strings.ToLower(value)
		for offset := 0; offset < len(lower); {
			index := strings.Index(lower[offset:], marker)
			if index < 0 {
				break
			}
			index += offset + len(marker)
			end := index
			for end < len(value) && (value[end] == ' ' || value[end] == '\t') {
				end++
			}
			if end >= len(value) || value[end] != ':' && value[end] != '=' {
				offset = index
				continue
			}
			end++
			for end < len(value) && (value[end] == ' ' || value[end] == '\t') {
				end++
			}
			secretEnd := end
			for secretEnd < len(value) && value[secretEnd] != '\n' && value[secretEnd] != '\r' {
				if !strings.EqualFold(marker, "authorization") && (value[secretEnd] == ' ' || value[secretEnd] == '\t') {
					break
				}
				secretEnd++
			}
			value = value[:end] + "[redacted]" + value[secretEnd:]
			lower = strings.ToLower(value)
			offset = end + len("[redacted]")
		}
	}
	value = strings.TrimSpace(value)
	if len(value) > 4096 {
		value = value[len(value)-4096:]
	}
	return strings.TrimSpace(value)
}
