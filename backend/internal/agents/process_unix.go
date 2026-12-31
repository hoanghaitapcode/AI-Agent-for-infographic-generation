//go:build !windows

package agents

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

func platformCommand(ctx context.Context, bin string, args []string) (*exec.Cmd, error) {
	c := exec.CommandContext(ctx, bin, args...)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error {
		if c.Process == nil {
			return os.ErrProcessDone
		}
		return syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	}
	return c, nil
}

func attachRenderPipes(c *exec.Cmd, read, write *os.File) error {
	// ExtraFiles map to descriptors 3 and 4 in the child.
	c.ExtraFiles = []*os.File{read, write}
	return nil
}
