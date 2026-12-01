package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"syscall"
	"time"
)

// LockCodexLifecycle locks the description shared with the Unix manager's fd 9.
// The manager holds its own copy and closes it before launching the daemon.
func LockCodexLifecycle(timeout string) error {
	seconds, err := strconv.Atoi(timeout)
	if err != nil || seconds <= 0 || int64(seconds) > int64((1<<63-1)/time.Second) {
		return fmt.Errorf("invalid Codex lifecycle lock timeout: %s", timeout)
	}
	file := os.NewFile(9, "Codex lifecycle lock")
	if file == nil {
		return fmt.Errorf("Codex lifecycle lock file is not open")
	}
	defer file.Close()
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	for {
		err = lockUpdateFile(file)
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			return err
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("timed out waiting for Codex lifecycle lock")
		}
		time.Sleep(100 * time.Millisecond)
	}
}
