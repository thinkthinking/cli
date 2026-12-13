//go:build !windows

package skills

import (
	"context"
	"os/exec"
	"syscall"
)

func npxCommand(ctx context.Context, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "npx", args...)
	// npm spawns the installer and git; do not leave either running on Esc.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	return cmd
}
