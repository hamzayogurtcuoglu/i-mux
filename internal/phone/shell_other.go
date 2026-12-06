//go:build !windows

package phone

import (
	"context"
	"os/exec"
)

// shellCommand is cmd run by this computer's shell (D170): sh -c.
func shellCommand(ctx context.Context, cmd string) *exec.Cmd {
	return exec.CommandContext(ctx, "/bin/sh", "-c", cmd)
}
