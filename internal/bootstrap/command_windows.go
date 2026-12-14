//go:build windows

package bootstrap

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func makeCommand(ctx context.Context, binary string, args ...string) (*exec.Cmd, error) {
	extension := strings.ToLower(filepath.Ext(binary))
	if extension != ".cmd" && extension != ".bat" {
		return exec.CommandContext(ctx, binary, args...), nil
	}
	for _, value := range append([]string{binary}, args...) {
		if strings.ContainsAny(value, `"%!`) {
			return nil, fmt.Errorf("Pi command wrapper path or argument contains unsafe shell characters")
		}
	}
	shell, err := exec.LookPath("cmd.exe")
	if err != nil {
		return nil, fmt.Errorf("Windows command interpreter was not found")
	}
	parts := []string{`"` + binary + `"`}
	for _, argument := range args {
		parts = append(parts, `"`+argument+`"`)
	}
	line := `"` + strings.Join(parts, " ") + `"`
	// cmd.exe does not implement CommandLineToArgvW backslash escaping.
	command := exec.CommandContext(ctx, shell)
	command.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /v:off /s /c ` + line}
	return command, nil
}
