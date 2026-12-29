//go:build linux || darwin

package config

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

// A launcher may fork Python, a solver or a driver probe. Bound the whole
// read-only job without terminating the scheduler or other Conda processes.
func configureCondaCancellation(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
}

func recordCondaResources(p *os.ProcessState, d *CondaDiagnostic) {
	if status, ok := p.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		d.Signal = int(status.Signal())
	}
	if usage, ok := p.SysUsage().(*syscall.Rusage); ok {
		d.PeakRSSKiB = int64(usage.Maxrss)
		if runtime.GOOS == "darwin" {
			d.PeakRSSKiB /= 1024
		}
	}
}
