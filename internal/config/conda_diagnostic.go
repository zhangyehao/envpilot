package config

import (
	"bytes"
	"context"
	"os/exec"
	"time"
)

// CondaDiagnostic contains only EnvPilot enums and process measurements.
// Neither solver output (including exception names) nor arguments are safe
// to store. A missing exit code means there was no normal process exit.
type CondaDiagnostic struct {
	Stage      string `json:"stage"`
	Reason     string `json:"reason"`
	ExitCode   *int   `json:"exit_code,omitempty"`
	Signal     int    `json:"signal,omitempty"`
	DurationMS int64  `json:"duration_ms"`
	TimeoutMS  int64  `json:"timeout_ms,omitempty"`
	PeakRSSKiB int64  `json:"peak_rss_kib,omitempty"`
	PeerPolicy string `json:"peer_policy,omitempty"`
}

// Callers own the timeout and use CommandContext with the same ctx. A
// transaction which is already writing base uses an unbounded context.
func runCondaCommand(ctx context.Context, cmd *exec.Cmd, stage string) ([]byte, []byte, CondaDiagnostic, error) {
	start := time.Now()
	d := CondaDiagnostic{Stage: stage, Reason: "ok"}
	if until, ok := ctx.Deadline(); ok {
		d.TimeoutMS = max(1, until.Sub(start).Round(time.Millisecond).Milliseconds())
		configureCondaCancellation(cmd)
	}
	cmd.WaitDelay = time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	d.DurationMS = time.Since(start).Milliseconds()
	if p := cmd.ProcessState; p != nil {
		recordCondaResources(p, &d)
		if code := p.ExitCode(); code >= 0 {
			d.ExitCode = &code
		}
	}
	switch {
	case ctx.Err() == context.DeadlineExceeded && err != nil:
		d.Reason = "timeout"
	case cmd.ProcessState == nil:
		d.Reason = "start"
	case d.Signal != 0:
		d.Reason = "signal"
	case d.ExitCode != nil && *d.ExitCode != 0:
		d.Reason = "exit"
	case err != nil:
		d.Reason = "command"
	}
	return stdout, stderr.Bytes(), d, err
}
