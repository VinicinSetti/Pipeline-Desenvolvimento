// Package process controls complete Unix process groups, including child test runners.
package process

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

func Run(ctx context.Context, dir string, stdin io.Reader, stdout, stderr io.Writer, started func(int) error, name string, args ...string) (int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = dir, stdin, stdout, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = 3 * time.Second
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	if started != nil {
		if err := started(cmd.Process.Pid); err != nil {
			_ = cmd.Cancel()
			_ = cmd.Wait()
			return -1, err
		}
	}
	err := cmd.Wait()
	// A child may have survived a normally exiting parent; reap its group too.
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	if ctx.Err() != nil {
		return -1, ctx.Err()
	}
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			return e.ExitCode(), err
		}
		return -1, err
	}
	return 0, nil
}

// LimitedWriter drains excess output without retaining it. A single writer can be shared.
type LimitedWriter struct {
	Mu   sync.Mutex
	W    io.Writer
	Left int64
}

func (w *LimitedWriter) Write(p []byte) (int, error) {
	w.Mu.Lock()
	defer w.Mu.Unlock()
	n := len(p)
	if w.Left <= 0 {
		return n, nil
	}
	if int64(len(p)) > w.Left {
		p = p[:w.Left]
	}
	written, err := w.W.Write(p)
	w.Left -= int64(written)
	if err != nil {
		return written, err
	}
	return n, nil
}

func Alive(pid int) bool {
	if pid == 0 || pid == -1 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
