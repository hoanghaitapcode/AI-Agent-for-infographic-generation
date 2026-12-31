package agents

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

func platformCommand(ctx context.Context, bin string, args []string) (*exec.Cmd, error) {
	var c *exec.Cmd
	ext := strings.ToLower(filepath.Ext(bin))
	if ext == ".cmd" || ext == ".bat" {
		// Only server-owned arguments enter the shell; prompts are stdin. Refuse
		// shell expansion/control metacharacters. Prefer native Codex executable.
		all := append([]string{bin}, args...)
		for i, a := range all {
			if strings.ContainsAny(a, "%!\r\n&|<>^") {
				return nil, errors.New("Unsupported Windows shim arguments; configure a native CLI executable.")
			}
			all[i] = "\"" + strings.ReplaceAll(a, "\"", "\"\"") + "\""
		}
		shell := first(os.Getenv("ComSpec"), "cmd.exe")
		c = exec.CommandContext(ctx, shell)
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CmdLine: "cmd.exe /d /v:off /s /c \"" + strings.Join(all, " ") + "\""}
	} else {
		c = exec.CommandContext(ctx, bin, args...)
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	}
	var killOnce sync.Once
	var killErr error
	c.Cancel = func() error {
		if c.Process == nil {
			return os.ErrProcessDone
		}
		killOnce.Do(func() {
			killCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			kill := exec.CommandContext(killCtx, "taskkill.exe", "/PID", fmt.Sprint(c.Process.Pid), "/T", "/F")
			kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			_ = kill.Run()
			killErr = c.Process.Kill()
		})
		return killErr
	}
	return c, nil
}

// Chromium accepts two explicit inherited handles on Windows. The Go
// child handle list contains these handles only, in addition to stdio.
func attachRenderPipes(c *exec.Cmd, read, write *os.File) error {
	r, w := syscall.Handle(read.Fd()), syscall.Handle(write.Fd())
	if e := syscall.SetHandleInformation(r, syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT); e != nil {
		return e
	}
	if e := syscall.SetHandleInformation(w, syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT); e != nil {
		return e
	}
	c.SysProcAttr.AdditionalInheritedHandles = append(c.SysProcAttr.AdditionalInheritedHandles, r, w)
	c.Args = append(c.Args, fmt.Sprintf("--remote-debugging-io-pipes=%d,%d", uintptr(r), uintptr(w)))
	return nil
}
