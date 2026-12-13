package skills

import (
	"context"
	"os/exec"
	"path/filepath"
)

func npxCommand(ctx context.Context, args []string) *exec.Cmd {
	// Use Node directly instead of interpolating catalog data into cmd.exe.
	path, _ := exec.LookPath("npx")
	cli := filepath.Join(filepath.Dir(path), "node_modules", "npm", "bin", "npx-cli.js")
	return exec.CommandContext(ctx, "node", append([]string{cli}, args...)...)
}
