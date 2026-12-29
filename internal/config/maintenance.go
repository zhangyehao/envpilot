package config

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"time"
)

func (p Updates) forComponent(name string) Updates {
	o := p.Policies[name]
	if o.IntervalDays != nil {
		p.IntervalDays = *o.IntervalDays
	}
	if o.AutoApply != nil {
		p.AutoApply = *o.AutoApply
	}
	if o.WindowStart != nil {
		p.WindowStart = *o.WindowStart
	}
	if o.WindowEnd != nil {
		p.WindowEnd = *o.WindowEnd
	}
	return p
}

func validateMaintenance(u Updates) error {
	if u.AlertAfterWindows < 1 || u.AlertAfterWindows > 365 {
		return fmt.Errorf("updates.alert_after_windows: expected 1-365")
	}
	switch u.Network {
	case "inherit", "direct", "proxy":
	default:
		return fmt.Errorf("updates.network: expected inherit, direct or proxy")
	}
	if strings.ContainsAny(u.MaintenanceHost, " \r\n\t/\\") {
		return fmt.Errorf("updates.maintenance_host: enter a hostname")
	}
	for name := range u.Policies {
		if name != "envpilot" && !containsComponent(Names, name) {
			return fmt.Errorf("unknown updates.policies component: %s", name)
		}
		p := u.forComponent(name)
		if p.IntervalDays < 1 || p.IntervalDays > 365 {
			return fmt.Errorf("updates.policies.%s.interval_days: expected 1-365", name)
		}
		if err := validateUpdateWindow(p); err != nil {
			return fmt.Errorf("updates.policies.%s: %w", name, err)
		}
	}
	for name, p := range map[string]RefreshPolicy{"subscription": u.Subscription, "models": u.Models} {
		if p.IntervalDays < 1 || p.IntervalDays > 365 {
			return fmt.Errorf("updates.%s.interval_days: expected 1-365", name)
		}
	}
	return nil
}

// An explicitly qualified name must match in full (two clusters may share short names).
func maintenanceOwner(configured, host string) bool {
	if configured == "" {
		return true
	}
	configured, host = strings.TrimSuffix(configured, "."), strings.TrimSuffix(host, ".")
	if !strings.Contains(configured, ".") {
		host, _, _ = strings.Cut(host, ".")
	}
	return strings.EqualFold(configured, host)
}

func earlier(a, b time.Time) time.Time {
	if a.IsZero() || (!b.IsZero() && b.Before(a)) {
		return b
	}
	return a
}

func dueAt(prev UpdateResult, p Updates, now time.Time) time.Time {
	if prev.LastAttempt.IsZero() {
		return time.Time{}
	}
	switch prev.Status {
	case "failed":
		if prev.Component == "models" {
			// A rejected provider key will not improve with hourly requests.
			due := prev.LastAttempt.Add(time.Duration(p.IntervalDays) * 24 * time.Hour)
			if prev.RetryAt.After(due) {
				return prev.RetryAt
			}
			return due
		}
		if !prev.RetryAt.IsZero() {
			return prev.RetryAt
		}
		return prev.LastAttempt.Add(time.Hour)
	case "deferred":
		if p.AutoApply {
			if prev.ErrorCode == "E_CODEX_DRIFT" {
				return nextUpdateWindow(p, now)
			}
			return nextUpdateWindow(p, prev.LastAttempt.Add(time.Hour))
		}
	case "available":
		if p.AutoApply {
			return nextUpdateWindow(p, now)
		}
	}
	due := prev.LastAttempt.Add(time.Duration(p.IntervalDays) * 24 * time.Hour)
	if prev.Component == "subscription" {
		return nextUpdateWindow(p, due)
	}
	return due
}

func scheduledNames(c Config, tasks bool) []string {
	names := append([]string(nil), c.Updates.Components...)
	if tasks && c.Updates.Models.Enabled {
		names = append(names, "models")
	}
	if tasks && c.Updates.Subscription.Enabled {
		names = append(names, "subscription")
	}
	// Self-update may replace the command root.
	if c.Updates.Envpilot {
		names = append(names, "envpilot")
	}
	return names
}

func taskPolicy(u Updates, name string) Updates {
	switch name {
	case "models":
		p := u.forComponent("codex")
		p.IntervalDays = u.Models.IntervalDays
		p.AutoApply = false
		return p
	case "subscription":
		p := u.forComponent("mihomo")
		p.IntervalDays = u.Subscription.IntervalDays
		p.AutoApply = true
		return p
	default:
		return u.forComponent(name)
	}
}

var errUpdateConfigChanged = errors.New("E_UPDATE_CONFIG_CHANGED")
var errUpdateConfigInvalid = errors.New("E_UPDATE_CONFIG_INVALID: run envpilot config validate")

func currentPolicyGuard(c Config, path string, overrides map[string]string) func(bool) error {
	_, initial := os.Stat(path)
	return func(requireSavedPolicy bool) error {
		// Load normally supplies defaults for an uninitialized installation.
		// A removed policy must never authorize an installation or refresh.
		if _, err := os.Stat(path); err != nil && (requireSavedPolicy || initial == nil || !os.IsNotExist(err)) {
			return errUpdateConfigInvalid
		}
		r, err := Load(path, overrides)
		if err != nil {
			return errUpdateConfigInvalid
		}
		if !reflect.DeepEqual(c, r.Config) {
			return errUpdateConfigChanged
		}
		return nil
	}
}

func (u updateRunner) verify(requireSavedPolicy bool) error {
	if u.verifyConfig != nil {
		return u.verifyConfig(requireSavedPolicy)
	}
	return nil
}

func (u updateRunner) run(c Config, root, path string, force bool) (UpdateState, error) {
	if u.condaProbe != nil {
		// Share info only within this wake. A reused runner must not reuse a
		// process observation from a previous invocation.
		u.condaProbe = newCondaProbe()
	}
	state, err := readUpdateState(path)
	if err != nil {
		return state, fmt.Errorf("E_UPDATE_STATE: %w", err)
	}
	if !force && !c.Updates.Enabled {
		return state, nil
	}
	if c.Install.Mode == "offline" {
		return state, fmt.Errorf("E_UPDATE_OFFLINE")
	}
	now := u.now().UTC()
	oldState := state
	host, _ := os.Hostname()
	owner := maintenanceOwner(c.Updates.MaintenanceHost, host)
	previous := map[string]UpdateResult{}
	// The status file is authoritative. A crash between its atomic rename and
	// the notice journal is repaired even if no component is due on this wake.
	project := func() error {
		return (scheduledTrigger{Notify: &c.Updates.Notify, results: state.Results}).save(path)
	}
	if len(state.Results) != 0 {
		if err := project(); err != nil {
			return state, err
		}
	}
	checkpoint := func() error {
		if err := writeMaintenanceState(path, state); err != nil {
			return err
		}
		return project()
	}
	for _, r := range state.Results {
		// State files prior to 0.5.0 have only a batch attempt timestamp.
		if r.LastAttempt.IsZero() && r.Status != "never" && r.Status != "other_host" {
			r.LastAttempt = state.LastAttempt
		}
		previous[r.Component] = r
	}
	state.Results = nil
	names := scheduledNames(c, u.task != nil)
	for _, name := range names {
		r := previous[name]
		r.Component = name
		if r.Status == "" {
			r.Status = "never"
		}
		state.Results = append(state.Results, r)
	}
	state.NextCheck = time.Time{}
	didWork, failedThisRun, codexChanged := false, false, false
	for i, name := range names {
		p := taskPolicy(c.Updates, name)
		// The maintenance host owns shared installations. Each node owns its
		// local Codex service and may switch it during its policy window.
		p.AutoApply = p.AutoApply && (owner || name == "codex")
		r := state.Results[i]
		next := dueAt(r, p, now)
		// Models follow Codex in scheduledNames. Let a replacement refresh
		// them once, without overriding a failed provider's backoff.
		if name == "models" && codexChanged && r.Status != "failed" && !now.Before(r.RetryAt) {
			next = time.Time{}
		}
		checked := false
		switch {
		case name == "subscription" && !owner:
			r.Status = "other_host"
			next = time.Time{}
		case name == "subscription" && (force || !inUpdateWindow(p, u.now())):
			// A manual updates check never replaces a subscription or restarts a service.
			if next.IsZero() || next.Before(now) {
				next = nextUpdateWindow(p, now)
			}
		case (force && !now.Before(r.RetryAt)) || !now.Before(next):
			didWork = true
			checked = true
			if err := u.verify(false); err != nil {
				return state, err
			}
			started := u.now()
			r, err = u.check(c, root, path, r, p, !force)
			if err != nil {
				// Finished components were already recorded. Leave the interrupted
				// observation due so the next wake starts with the saved policy.
				return state, err
			}
			r.LastAttempt = u.now().UTC()
			if name == "codex" && r.Status == "updated" {
				codexChanged = true
			}
			r.observeMaintenance(p, started, force)
			failedThisRun = failedThisRun || r.Status == "failed"
			if r.successfulObservation() {
				r.LastSuccess = r.LastAttempt
			}
			if r.Status == "updated" || r.Status == "refreshed" {
				r.LastApplied = r.LastAttempt
			}
			next = dueAt(r, p, r.LastAttempt)
			state.LastAttempt = now
		}
		r.NextCheck = next
		state.NextCheck = earlier(state.NextCheck, next)
		state.Results[i] = r
		// A later component can time out, or the launcher can be interrupted.
		// Commit each completed observation while the update lock is still held.
		if checked && i+1 < len(names) {
			if err := checkpoint(); err != nil {
				return state, err
			}
		}
	}
	if len(names) == 0 {
		// Preserve timestamps for an explicitly empty watch list.
		next := state.LastAttempt.Add(time.Duration(c.Updates.IntervalDays) * 24 * time.Hour)
		if force || !now.Before(next) {
			state.LastAttempt = now
			didWork = true
		}
		state.NextCheck = state.LastAttempt.Add(time.Duration(c.Updates.IntervalDays) * 24 * time.Hour)
	}
	failed := false
	for _, r := range state.Results {
		if r.Status == "failed" {
			failed = true
		}
	}
	if didWork && !failed {
		state.LastSuccess = now
	}
	if !reflect.DeepEqual(oldState, state) {
		err = checkpoint()
	}
	if err == nil && didWork && failedThisRun {
		return state, fmt.Errorf("E_UPDATE_FAILED")
	}
	return state, err
}

func writeMaintenanceState(path string, state UpdateState) error {
	b, err := SafeJSON(state)
	if err != nil {
		return err
	}
	return WriteAtomic(updateStatePath(path), b, 0600)
}

func probeCode(err error) string {
	for _, code := range []string{"E_UPDATE_PROBE_TIMEOUT", "E_UPDATE_PROBE_COMMAND", "E_UPDATE_PROBE_FORMAT", "E_CONDA_PLUGIN"} {
		if err.Error() == code || strings.HasPrefix(err.Error(), code+":") {
			return code
		}
	}
	return "E_UPDATE_PROBE"
}

func actionError(r UpdateResult, err error, code string) UpdateResult {
	if r.Component == "conda" || r.Component == "mamba" {
		if status, detail := condaActionFailure(err); status != "" {
			r.Status, r.ErrorCode = status, detail
			return r
		}
	}
	var exit *exec.ExitError
	if r.Component == "codex" && errors.As(err, &exit) && exit.ExitCode() == 75 {
		r.PendingSwitch = true
		r.Status, r.ErrorCode = "deferred", "E_CODEX_BUSY"
	} else {
		r.Status, r.ErrorCode = "failed", code
	}
	return r
}

func (u updateRunner) check(c Config, root, path string, r UpdateResult, p Updates, allowApply bool) (UpdateResult, error) {
	name := r.Component
	r.ErrorCode = ""
	r.RetryAt = time.Time{}
	r.FailedSource = ""
	tool := name
	if name == "models" {
		tool = "codex"
	}
	if name == "subscription" {
		tool = "mihomo"
	}
	probe := func(verify bool) (string, error) {
		if u.condaProbe != nil && (name == "conda" || name == "mamba") {
			v, info, err := u.condaProbe(c, name, r.CondaProbe, u.now(), verify || r.FailedInstall)
			if verify && info != nil && r.CondaProbe != nil {
				info.Diagnostics = append(r.CondaProbe.Diagnostics, info.Diagnostics...)
			}
			r.CondaProbe = info
			return v, err
		}
		return u.installed(c, root, tool)
	}
	v, err := probe(false)
	r.Installed = v
	if err != nil {
		return actionError(r, err, probeCode(err)), nil
	}
	if v == "" {
		r.Status = "not_installed"
		return r, nil
	}
	if name == "models" || name == "subscription" {
		before := ""
		if name == "subscription" {
			before = subscriptionRevision(c, "")
		}
		if err := u.verify(name == "subscription"); err != nil {
			return r, err
		}
		started := time.Now().UTC()
		if err = u.task(c, root, path, name); err != nil {
			if name == "models" {
				r.Status = "failed"
				r.ErrorCode, r.RetryAt = modelRefreshFailure(c, started)
				return r, nil
			}
			return actionError(r, err, "E_UPDATE_REFRESH"), nil
		}
		r.Status = "checked"
		if name == "subscription" {
			r.Status = "refreshed"
			if before != "" && before == subscriptionRevision(c, "") {
				r.Status = "unchanged"
			}
		}
		return r, nil
	}
	if !knownComponentVersion(name, v) {
		r.Status = "unmanaged_version"
		return r, nil
	}
	if name != "codex" && name != "envpilot" && !managedUpdateComponent(c, name) {
		r.Status = "external"
		return r, nil
	}
	host, _ := os.Hostname()
	owner := maintenanceOwner(c.Updates.MaintenanceHost, host)
	started := time.Now()
	latest, upstreamErr := u.latest(c, name)
	if r.CondaProbe != nil {
		d := CondaDiagnostic{Stage: "upstream", Reason: "ok", DurationMS: time.Since(started).Milliseconds(), TimeoutMS: metadataBudget.Milliseconds()}
		if upstreamErr != nil {
			d.Reason = "other"
			var up *upstreamError
			if errors.As(upstreamErr, &up) {
				switch {
				case strings.HasPrefix(up.Code, "E_UPDATE_HTTP_"):
					d.Reason = "http"
				case up.Code == "E_UPDATE_TIMEOUT":
					d.Reason = "timeout"
				default:
					d.Reason = "network"
				}
			}
		}
		r.CondaProbe.Diagnostics = append(r.CondaProbe.Diagnostics, d)
	}
	newer := upstreamErr == nil && newerComponentVersion(name, latest, v)
	if upstreamErr == nil {
		r.Latest, r.LastUpstreamSuccess = latest, u.now().UTC()
	}
	automatic := allowApply && p.AutoApply && inUpdateWindow(p, u.now())
	if automatic {
		// Upstream and version probes may take minutes on shared filesystems.
		// Re-read the actual file immediately before an install/reconcile.
		if err := u.verify(true); err != nil {
			return r, err
		}
	}
	switched := false
	// Managed CLI upgrades already reconcile the service. In every other
	// case, compare the serving process with the local persistent package.
	if name == "codex" && runtime.GOOS != "windows" && u.task != nil && !(automatic && owner && newer) {
		probeErr := u.task(c, root, path, "codex-verify")
		var exit *exec.ExitError
		drift := errors.As(probeErr, &exit) && exit.ExitCode() == 76
		if probeErr != nil && !drift {
			return actionError(r, probeErr, "E_UPDATE_NODE_VERIFY"), nil
		}
		r.PendingSwitch = drift
		if drift {
			if !automatic || !inUpdateWindow(p, u.now()) {
				r.Status, r.ErrorCode = "deferred", "E_CODEX_DRIFT"
				return r, nil
			}
			if err := u.verify(true); err != nil {
				return r, err
			}
			if err := u.task(c, root, path, "codex-reconcile"); err != nil {
				return actionError(r, err, "E_UPDATE_VERIFY"), nil
			}
			switched = true
			r.PendingSwitch = false
			r.LastApplied = u.now().UTC()
		}
	}
	if upstreamErr != nil {
		r = actionError(r, upstreamErr, "E_UPDATE_CHECK")
		var upstream *upstreamError
		if errors.As(upstreamErr, &upstream) {
			r.ErrorCode, r.RetryAt, r.FailedSource = upstream.Code, upstream.RetryAt, upstream.Host
		}
		return r, nil
	}
	if !newer {
		r.Status = "current"
		if switched {
			r.Status = "updated"
		}
		return r, nil
	}
	if name == "codex" && !owner {
		r.Status = "other_host"
		return r, nil
	}
	r.Status = "available"
	if !automatic {
		return r, nil
	}
	if err = u.apply(c, root, path, name); err != nil {
		if name == "codex" {
			r.PendingSwitch = true
		}
		r = actionError(r, err, "E_UPDATE_APPLY")
		if r.Status == "failed" {
			r.FailedInstall = true
		}
		return r, nil
	}
	if name == "envpilot" {
		if b, e := os.ReadFile(commandRegistryPath()); e == nil {
			root = strings.TrimSpace(string(b))
		}
	}
	actual, err := probe(true)
	if err != nil || !knownComponentVersion(name, actual) {
		r.FailedInstall = true
		r.Status, r.ErrorCode = "failed", "E_UPDATE_VERIFY"
		return r, nil
	}
	r.Installed = actual
	if newerComponentVersion(name, v, actual) || ((name == "codex" || name == "envpilot") && newerVersion(r.Latest, actual)) {
		r.FailedInstall = true
		r.Status, r.ErrorCode = "failed", "E_UPDATE_VERIFY"
		return r, nil
	}
	r.Status = "updated"
	r.PendingSwitch = false
	if !newerComponentVersion(name, actual, v) {
		r.Status = "unchanged"
		if name != "conda" && name != "mamba" {
			r.Status, r.ErrorCode, r.FailedInstall = "failed", "E_UPDATE_VERSION_LAG", true
		}
	}
	return r, nil
}
