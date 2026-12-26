package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWindowAlertsAndInstallRecovery(t *testing.T) {
	testHome(t)
	c := Defaults()
	c.Updates.Timezone = "Asia/Shanghai"
	c.Updates.WindowStart, c.Updates.WindowEnd = "23:00", "02:00"
	c.Updates.Models.Enabled, c.Updates.Envpilot, c.Updates.AutoApply = false, false, true
	c.Updates.Components = []string{"codex"}
	path := filepath.Join(Dir(), "config.yaml")
	now := time.Date(2026, 12, 20, 15, 5, 0, 0, time.UTC)
	v := "1.0.0"
	u := updateRunner{now: func() time.Time { return now }, installed: func(Config, string, string) (string, error) { return v, nil }, latest: func(Config, string) (string, error) { return "2.0.0", nil }, apply: func(Config, string, string, string) error {
		return errors.New("sensitive diagnostic must not be recorded")
	}}
	check := func(hours int, manual bool, fail bool, windows int, active bool, n int) {
		t.Helper()
		now = now.Add(time.Duration(hours) * time.Hour)
		state, err := u.run(c, ".", path, manual)
		if (err != nil) != fail || len(state.Results) != 1 {
			t.Fatal(now, err, state)
		}
		got := state.Results[0]
		if got.FailedWindows != windows || got.AlertActive != active {
			t.Fatal(now, got)
		}
		raw, e := os.ReadFile(updateStatePath(path) + ".trigger")
		var beat scheduledTrigger
		if e != nil || json.Unmarshal(raw, &beat) != nil || len(beat.Notices) != n || !beat.At.IsZero() {
			t.Fatal(e, beat)
		}
		pending := pendingAlerts(beat, 0)
		if (len(pending) > 0) != active || len(pending) > 1 || len(pendingAlerts(beat, beat.LastNotice)) != 0 {
			t.Fatal(beat, pending)
		}
	}
	check(0, false, true, 1, false, 0)
	check(1, false, true, 1, false, 0) // local midnight
	check(1, true, false, 1, false, 0) // a successful metadata check is not a repair
	check(22, false, true, 2, false, 0)
	check(24, false, true, 3, true, 1)
	check(24, false, true, 4, true, 1)
	check(5, false, false, 4, true, 1)
	v = "2.0.0"
	check(0, true, false, 0, false, 2)
	v = "1.0.0"
	check(0, true, false, 0, false, 2)
	check(19, false, true, 1, false, 2)
	check(24, false, true, 2, false, 2)
	check(24, false, true, 3, true, 3)
}

func TestModelRetryIsIsolatedFromComponentWork(t *testing.T) {
	testHome(t)
	c := Defaults()
	c.Updates.Components = []string{}
	c.Updates.Models.Enabled = true
	c.Updates.Models.IntervalDays = 3
	path := filepath.Join(Dir(), "config.yaml")
	now := time.Now().UTC()
	calls := 0
	u := updateRunner{now: func() time.Time { return now }, installed: func(Config, string, string) (string, error) { return "1.0.0", nil }, latest: func(Config, string) (string, error) { return "1.0.0", nil }, task: func(Config, string, string, string) error { calls++; return errors.New("provider offline") }}
	st, err := u.run(c, ".", path, false)
	if err == nil || !st.Results[0].NextCheck.Equal(now.Add(72*time.Hour)) {
		t.Fatal(st, err)
	}
	now = now.Add(time.Hour)
	c.Updates.IntervalDays = 1
	now = now.Add(23 * time.Hour)
	st, err = u.run(c, ".", path, false)
	if err != nil || calls != 1 || st.Results[1].Status != "current" || !st.Results[1].LastSuccess.Equal(now) {
		t.Fatal(calls, err, st)
	}
}

func TestLegacyFailureCountsAreNotWindows(t *testing.T) {
	p := Defaults().Updates
	r := UpdateResult{Component: "models", Status: "failed", ConsecutiveFailures: 271, ErrorCode: "E_CODEX_MODELS_HTTP_401"}
	r.observeMaintenance(p, time.Now(), true)
	if r.FailedWindows != 0 || r.AlertActive {
		t.Fatal(r)
	}
	r.observeMaintenance(p, time.Now(), false)
	if r.FailedWindows != 1 || r.AlertActive {
		t.Fatal(r)
	}
	r.Status = "checked"
	r.LastAttempt = time.Now()
	r.observeMaintenance(p, r.LastAttempt, true)
	if r.FailedWindows != 0 || r.LastRecovery.IsZero() {
		t.Fatal(r)
	}
}
