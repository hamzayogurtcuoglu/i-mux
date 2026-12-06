//go:build windows

package phone

import (
	"context"
	"os/exec"
	"syscall"
)

// shellCommand is cmd run by this computer's shell (D170): cmd /C, the
// command line given as it is (cmd parses it itself).
func shellCommand(ctx context.Context, cmd string) *exec.Cmd {
	c := exec.CommandContext(ctx, "cmd.exe")
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: "cmd.exe /C " + cmd}
	return c
}
