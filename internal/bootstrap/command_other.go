//go:build !windows

package bootstrap

import (
	"context"
	"os/exec"
)

func makeCommand(ctx context.Context, binary string, args ...string) (*exec.Cmd, error) {
	return exec.CommandContext(ctx, binary, args...), nil
}
