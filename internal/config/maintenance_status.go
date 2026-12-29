package config

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type schedulerStatus struct {
	Backend            string    `json:"backend"`
	Registration       string    `json:"registration"`
	TriggerState       string    `json:"trigger_state"`
	LastTrigger        time.Time `json:"last_trigger"`
	LastOutcome        string    `json:"last_outcome,omitempty"`
	LastWork           time.Time `json:"last_work"`
	LastWorkOutcome    string    `json:"last_work_outcome,omitempty"`
	ConfigInvalidSince time.Time `json:"config_invalid_since,omitempty"`
	ConfigRecovered    time.Time `json:"config_recovered,omitempty"`
}

// The marker previously written by updates enable is only a hint. Query the live
// scheduler on this node, which may no longer contain the recorded timer/job.
func queryScheduler(backend, launcher string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch backend {
	case "cron":
		cmd = exec.CommandContext(ctx, "crontab", "-l")
	case "systemd":
		cmd = exec.CommandContext(ctx, "systemctl", "--user", "show", "envpilot-updates.timer", "-p", "LoadState", "-p", "ActiveState", "-p", "UnitFileState")
	case "launchd":
		cmd = exec.CommandContext(ctx, "launchctl", "print", "gui/"+strconv.Itoa(os.Getuid())+"/com.envpilot.updates")
	case "tasks":
		shell, err := exec.LookPath("pwsh")
		if err != nil {
			shell = "powershell.exe"
		}
		script := `$ErrorActionPreference='Stop'
try { $task=Get-ScheduledTask -TaskName 'envpilot-updates' -TaskPath '\' }
catch { if ($_.CategoryInfo.Category -eq 'ObjectNotFound') { 'absent'; exit 0 }; throw }
if ($task.State -eq 'Disabled') { 'inactive' }
elseif ($task.Actions.Count -ne 1 -or $task.Actions[0].Arguments -notin @(` + PSQuote(taskArguments(launcher)) + "," + PSQuote("-NoProfile -NonInteractive -File "+strconv.Quote(launcher)) + `)) { 'mismatch' }
else { 'registered' }`
		cmd = exec.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-Command", script)
	default:
		return "unknown"
	}
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	b, err := cmd.CombinedOutput()
	s := string(b)
	if err != nil {
		if backend == "cron" && strings.Contains(s, "no crontab for") || backend == "launchd" && strings.Contains(s, "Could not find service") || backend == "systemd" && strings.Contains(s, "LoadState=not-found") {
			return "absent"
		}
		return "unavailable"
	}
	switch backend {
	case "cron":
		block, e := cronUpdateBlock("", launcher, true)
		if e != nil {
			return "unknown"
		}
		if strings.Contains("\n"+strings.TrimRight(s, "\n")+"\n", "\n"+block) {
			return "registered"
		}
		if strings.Contains("\n"+strings.TrimRight(s, "\n")+"\n", "\n"+strings.Replace(block, "* * * * * /bin/bash", "17 * * * * /bin/bash", 1)) {
			return "registered_hourly"
		}
		if strings.Contains(s, "# >>> envpilot updates >>>") {
			return "mismatch"
		}
		return "absent"
	case "systemd":
		if strings.Contains(s, "LoadState=not-found") {
			return "absent"
		}
		if strings.Contains(s, "ActiveState=active") && strings.Contains(s, "UnitFileState=enabled") {
			return "registered"
		}
		return "inactive"
	case "tasks":
		switch strings.TrimSpace(s) {
		case "absent", "registered", "inactive", "mismatch":
			return strings.TrimSpace(s)
		}
		return "unknown"
	case "launchd":
		if !strings.Contains(s, launcher) {
			return "mismatch"
		}
	}
	return "registered"
}

func scheduleDirectory() string {
	host, _ := os.Hostname()
	sum := sha256.Sum256([]byte(strings.ToLower(host)))
	return filepath.Join(Dir(), "updates", "schedulers", hex.EncodeToString(sum[:8]))
}
func launcherName() string {
	name := "run.sh"
	if runtime.GOOS == "windows" {
		name = "run.ps1"
	}
	return name
}
func scheduleLauncher() string       { return filepath.Join(scheduleDirectory(), launcherName()) }
func legacyScheduleLauncher() string { return filepath.Join(Dir(), "updates", launcherName()) }

func inspectScheduler(path string, now time.Time) schedulerStatus {
	dir := scheduleDirectory()
	launcher := scheduleLauncher()
	s := schedulerStatus{Registration: "unavailable", TriggerState: "never"}
	if b, err := os.ReadFile(updateStatePath(path) + ".trigger"); err == nil {
		var beat scheduledTrigger
		if json.Unmarshal(b, &beat) == nil {
			s.LastTrigger = beat.At
			s.LastOutcome = beat.Outcome
			s.LastWork, s.LastWorkOutcome = beat.WorkAt, beat.WorkOutcome
			s.ConfigInvalidSince, s.ConfigRecovered = beat.ConfigInvalidSince, beat.ConfigRecovered
		}
	}
	if !s.LastTrigger.IsZero() {
		s.TriggerState = "recent"
		if now.Sub(s.LastTrigger) > 2*time.Hour {
			s.TriggerState = "stale"
		}
	}
	record, e := os.ReadFile(filepath.Join(dir, "scheduler"))
	if os.IsNotExist(e) {
		old, _ := os.ReadFile(filepath.Join(Dir(), "updates", "scheduler"))
		if len(old) > 0 {
			record = old
			launcher = legacyScheduleLauncher()
		}
	}
	previous := strings.TrimSpace(string(record))
	backends := []string{"systemd", "cron"}
	switch runtime.GOOS {
	case "windows":
		backends = []string{"tasks"}
	case "darwin":
		backends = []string{"launchd"}
	}
	if containsComponent(backends, previous) {
		// Give a previously registered backend priority even if it reports inactive.
		backends = []string{previous}
	}
	for _, backend := range backends {
		status := queryScheduler(backend, launcher)
		if status != "unavailable" || s.Backend == "" {
			s.Backend, s.Registration = backend, status
		}
		if status == "registered" || status == "registered_hourly" || status == "mismatch" || status == "inactive" {
			break
		}
	}
	if s.Registration == "registered" || s.Registration == "registered_hourly" {
		body, err := os.ReadFile(launcher)
		path, _ = filepath.Abs(Expand(path))
		flag := " --config " + Quote(path) + "\n"
		if runtime.GOOS == "windows" {
			flag = " -Config " + PSQuote(path) + "\n"
		}
		switch {
		case err != nil:
			s.Registration = "missing_launcher"
		case !strings.Contains(string(body), flag):
			s.Registration = "other_config"
		case !strings.Contains(string(body), " updates tick"+flag):
			s.Registration = "legacy_launcher"
		}
	}
	return s
}

// Refresh only launchers for this configuration. 0.4.x invoked updates run;
// 0.5.0 also embedded shell.paths. Keep unrelated custom lines intact.
func refreshScheduleLauncher(path string) error {
	if path == "" {
		path = filepath.Join(Dir(), "config.yaml")
	}
	path, err := filepath.Abs(Expand(path))
	if err != nil {
		return err
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	command := filepath.Join(h, ".local", "bin", "envpilot")
	if runtime.GOOS == "windows" {
		command += ".ps1"
	}
	canonical := launcherBody(h, path, command)
	for _, launcher := range []string{legacyScheduleLauncher(), scheduleLauncher()} {
		b, err := os.ReadFile(launcher)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		body := string(b)
		line := "exec " + Quote(command) + " updates tick --config " + Quote(path) + "\n"
		if runtime.GOOS == "windows" {
			line = "& " + PSQuote(command) + " updates tick -Config " + PSQuote(path) + "\n"
		}
		oldLine := strings.Replace(line, " updates tick ", " updates run ", 1)
		if strings.Count(body, "\n"+oldLine) == 1 {
			body = strings.Replace(body, "\n"+oldLine, "\n"+line, 1)
		}
		if runtime.GOOS != "windows" && strings.HasSuffix(body, "\n"+line) {
			// Normalize a previous generated PATH only if both the command and
			// surrounding template match. Preserve a backup of the replaced file.
			template, base, _ := strings.Cut(strings.TrimSuffix(canonical, "\n"+line), "export PATH=")
			value := strings.TrimPrefix(strings.TrimSuffix(body, "\n"+line), template+"export PATH=")
			if strings.HasPrefix(body, template+"export PATH=") && !strings.ContainsAny(value, "\r\n") && strings.HasPrefix(value, strings.TrimSuffix(base, "'")+":") && strings.HasSuffix(value, "'") {
				literal := strings.ReplaceAll(value[1:len(value)-1], "'\\''", "'")
				if Quote(literal) == value {
					body = canonical
				}
			}
		}
		if body != string(b) {
			if err := installLauncher(launcher, body, os.Getenv("ENVPILOT_LANG")); err != nil {
				return err
			}
		}
	}
	return nil
}

type maintenanceReport struct {
	UpdateState
	Transactions     map[string]condaTransactionSummary `json:"last_conda_transactions,omitempty"`
	Policy           Updates                            `json:"policy"`
	Host             string                             `json:"host"`
	MaintenanceOwner bool                               `json:"maintenance_owner"`
	Scheduler        schedulerStatus                    `json:"scheduler"`
	NextWindow       time.Time                          `json:"next_window"`
	Network          []sourceObservation                `json:"scheduled_network,omitempty"`
}

func firstInstallationWindow(c Config, host string, now time.Time) time.Time {
	var next time.Time
	if c.Updates.Enabled && maintenanceOwner(c.Updates.MaintenanceHost, host) {
		for _, name := range scheduledNames(c, true) {
			p := taskPolicy(c.Updates, name)
			if p.AutoApply {
				next = earlier(next, nextUpdateWindow(p, now))
			}
		}
	}
	return next
}

func printMaintenance(c Config, path, format string, state UpdateState) error {
	transactions := make(map[string]condaTransactionSummary)
	if err := includeInstallationHistory(c, &state, transactions); err != nil {
		return err
	}
	names := scheduledNames(c, true)
	seen := map[string]bool{}
	for _, r := range state.Results {
		seen[r.Component] = true
	}
	for _, name := range names {
		if !seen[name] {
			state.Results = append(state.Results, UpdateResult{Component: name, Status: "never"})
		}
	}
	now := time.Now()
	host, _ := os.Hostname()
	report := maintenanceReport{UpdateState: state, Policy: c.Updates, Host: host, MaintenanceOwner: maintenanceOwner(c.Updates.MaintenanceHost, host), Scheduler: inspectScheduler(path, now), NextWindow: firstInstallationWindow(c, host, now)}
	report.Transactions = transactions
	observations, err := readScheduledNetwork(path)
	if err != nil {
		return err
	}
	for _, name := range []string{"api.github.com", "registry.npmjs.org", "gitee.com"} {
		if v, ok := observations[name]; ok {
			report.Network = append(report.Network, v)
		}
	}
	if format == "json" {
		b, e := SafeJSON(report)
		if e == nil {
			fmt.Println(string(b))
		}
		return e
	}
	tr := func(en, zh string) string { return Text(c.Language, en, zh) }
	mode := tr("check only", "仅检查")
	if c.Updates.AutoApply {
		mode = tr("nightly installation", "窗口内自动安装")
	}
	if !c.Updates.Enabled {
		mode = tr("disabled", "已禁用")
	}
	nextWindow := "-"
	if !report.NextWindow.IsZero() {
		loc, _ := time.LoadLocation(c.Updates.Timezone)
		nextWindow = report.NextWindow.In(loc).Format(time.RFC3339)
	}
	fmt.Printf("%s: %s | %d %s | %s–%s %s | %s %s\n", tr("Default update policy", "默认更新策略"), mode, c.Updates.IntervalDays, tr("days", "天"), c.Updates.WindowStart, c.Updates.WindowEnd, c.Updates.Timezone, tr("next window", "下次窗口"), nextWindow)
	if c.Updates.MaintenanceHost != "" {
		fmt.Printf("%s: %s (%s: %s)\n", tr("Maintenance host", "维护节点"), c.Updates.MaintenanceHost, tr("current host", "本节点"), host)
	}
	s := report.Scheduler
	reg := s.Registration
	regs := map[string]string{"registered": "已登记", "absent": "未登记", "inactive": "已停用", "mismatch": "登记内容不匹配", "unavailable": "系统调度器不可查询", "missing_launcher": "登记脚本缺失", "legacy_launcher": "旧脚本缺少触发记录", "other_config": "已登记其他配置", "unknown": "无法判断"}
	if IsChinese(c.Language) {
		reg = regs[reg]
		if s.Registration == "registered_hourly" {
			reg = "已登记（旧版每小时）"
		}
	}
	trigger := s.TriggerState
	if IsChinese(c.Language) {
		trigger = map[string]string{"never": "尚无记录", "stale": "超过两小时未触发", "recent": "最近两小时已触发"}[trigger]
	}
	outcome := s.LastOutcome
	if IsChinese(c.Language) {
		switch outcome {
		case "ok":
			outcome = "正常"
		case "running":
			outcome = "进行中"
		case "idle":
			outcome = "已唤醒，本次无到期任务"
		case "disabled":
			outcome = "已禁用"
		case "config_changed":
			outcome = "配置已变更，下次唤醒继续"
		}
	}
	fmt.Printf("%s: %s %s | %s: %s (%s) %s\n", tr("Scheduler", "定时任务"), s.Backend, reg, tr("Last scheduled trigger", "上次定时触发"), updateTime(s.LastTrigger), trigger, outcome)
	if !s.LastWork.IsZero() {
		fmt.Printf("%s: %s %s\n", tr("Last scheduled work", "最近实际维护"), updateTime(s.LastWork), s.LastWorkOutcome)
	}
	if !s.ConfigRecovered.IsZero() {
		fmt.Printf("%s: %s\n", tr("Configuration recovered", "配置恢复时间"), updateTime(s.ConfigRecovered))
	}
	if s.Registration != "registered" && s.Registration != "registered_hourly" {
		fmt.Println(tr("Register or repair: envpilot updates enable", "登记或修复：envpilot updates enable"))
	}
	fmt.Printf("%s: %s / %s\n", tr("Last check / next check", "上次检查 / 下次检查"), updateTime(state.LastAttempt), updateTime(state.NextCheck))
	fmt.Printf("%s: %d | %s: %t | envpilot updates notices\n", tr("Failed windows before alert", "连续失败告警窗口数"), c.Updates.AlertAfterWindows, tr("Interactive notices", "交互提醒"), c.Updates.Notify)
	for _, source := range report.Network {
		fmt.Printf("%s %s: %s (%s) %s", tr("Scheduled network", "定时任务联网"), source.Source, source.Status, source.Route, updateTime(source.Checked))
		if !source.RetryAt.IsZero() {
			fmt.Printf(" | %s %s", tr("retry", "下次重试"), updateTime(source.RetryAt))
		}
		fmt.Println()
	}
	results := map[string]UpdateResult{}
	for _, v := range state.Results {
		results[v.Component] = v
	}
	for _, name := range names {
		v := results[name]
		p := taskPolicy(c.Updates, name)
		label := v.Status
		if label == "" {
			label = "never"
		}
		if IsChinese(c.Language) {
			labels := map[string]string{"never": "尚未执行", "current": "已是当前稳定版或更高版本", "available": "有新版本", "updated": "已更新", "failed": "失败", "not_installed": "未安装", "unmanaged_version": "非稳定版", "compatible": "保留兼容版本", "external": "外部安装", "checked": "已检查", "refreshed": "已刷新", "unchanged": "内容未变", "deferred": "切换已延后", "other_host": "在维护节点执行"}
			labels["blocked"] = "受依赖或安全策略限制"
			if value, ok := labels[label]; ok {
				label = value
			}
		}
		versions := v.Installed
		if v.Latest != "" {
			versions += " → " + v.Latest
		}
		if v.ConsecutiveFailures > 0 {
			alert := ""
			if v.AlertActive {
				alert = tr("ALERT ", "告警中 ")
			}
			fmt.Printf("  %s%s %s: %d/%d | %s: %d %s %s | %s %s\n", alert, name, tr("failed windows", "连续失败窗口"), v.FailedWindows, p.AlertAfterWindows, tr("attempts", "失败次数"), v.ConsecutiveFailures, v.FailureCode, v.FailedSource, tr("next check", "下次检查"), updateTime(v.NextCheck))
		} else if !v.LastRecovery.IsZero() {
			fmt.Printf("  %s %s: %s\n", name, tr("last recovered", "最近恢复"), updateTime(v.LastRecovery))
		}
		settings := fmt.Sprintf("%d%s %s", p.IntervalDays, tr("d", "天"), tr("check", "检查"))
		if p.AutoApply {
			settings = fmt.Sprintf("%d%s %s–%s", p.IntervalDays, tr("d", "天"), p.WindowStart, p.WindowEnd)
		}
		fmt.Printf("  %-12s %-16s %s %s | %s | %s %s / %s %s\n", name, versions, label, v.ErrorCode, settings, tr("success", "最近成功"), updateTime(v.LastSuccess), tr("applied", "安装或刷新"), updateTime(v.LastApplied))
		if probe := v.CondaProbe; probe != nil {
			fmt.Printf("    %s | %s: %s | %s: %s | %s: %s %s %s\n", probe.Distribution,
				tr("version", "版本探测"), probe.VersionStatus, tr("probe", "本次检查"), probe.Mode,
				tr("last full probe", "最近完整检查"), updateTime(probe.LastFullCheck), probe.LastFullStatus, probe.LastFullError)
			printCondaDiagnostics(c.Language, probe.Diagnostics)
		}
		if t, ok := transactions[name]; ok && (t.Status == "blocked" || t.Status == "failed") {
			fmt.Printf("    %s: %s %s %s\n", tr("Last base transaction", "上次 base 事务"), updateTime(t.Finished), t.Status, t.ErrorCode)
			printCondaDiagnostics(c.Language, t.Diagnostics)
		}
	}
	return nil
}

func UpdatesCommand(c Config, root, path, action, format string, overrides map[string]string) error {
	switch action {
	case "enable", "disable":
		return ConfigureUpdateSchedule(c, path, action == "enable")
	case "status":
		state, err := readUpdateState(path)
		if err != nil {
			return err
		}
		return printMaintenance(c, path, format, state)
	case "check", "run", "tick":
		restoreRoute := maintenanceRoute(c)
		defer restoreRoute()
		beat := scheduledTrigger{At: time.Now().UTC(), Outcome: "running", Notify: &c.Updates.Notify}
		if action == "tick" {
			oldPath := os.Getenv("PATH")
			if err := os.Setenv("PATH", scheduledPath(oldPath, c.Shell.Paths)); err != nil {
				return err
			}
			defer os.Setenv("PATH", oldPath)
			if err := beat.save(path); err != nil {
				return err
			}
		}
		var state UpdateState
		err := WithUpdateLock(func() error {
			var e error
			u := defaultUpdateRunner()
			u.verifyConfig = currentPolicyGuard(c, path, overrides)
			state, e = u.run(c, root, path, action == "check")
			if action == "tick" && !state.LastAttempt.Before(beat.At) {
				if networkErr := recordScheduledNetwork(c, path, beat.At, state); e == nil && networkErr != nil {
					return networkErr
				}
			}
			return e
		})
		if errors.Is(err, errUpdateConfigChanged) {
			beat.Outcome = "config_changed"
			// Queued work will be reconsidered with the new settings on the next
			// wake. Keep completed results and avoid counting this as a failure.
			fresh, loadErr := Load(path, overrides)
			if loadErr != nil {
				err = errUpdateConfigInvalid
			} else {
				c, err = fresh.Config, nil
				if action != "tick" {
					fmt.Fprintln(os.Stderr, Text(c.Language, "Configuration changed during maintenance. Remaining work will use the saved policy on the next run.", "维护期间主配置已变更。其余操作将在下次运行时采用已保存的策略。"))
				}
			}
		}
		if action == "tick" {
			switch {
			case errors.Is(err, ErrUpdateBusy):
				beat.Outcome = "E_UPDATE_BUSY"
			case errors.Is(err, errUpdateConfigInvalid):
				beat.Outcome = "E_UPDATE_CONFIG_INVALID"
			case err != nil && err.Error() == "E_UPDATE_OFFLINE":
				beat.Outcome = "E_UPDATE_OFFLINE"
			case err != nil:
				beat.Outcome = "E_UPDATE_FAILED"
			case !c.Updates.Enabled:
				beat.Outcome = "disabled"
			case beat.Outcome == "running":
				beat.Outcome = "idle"
				if !state.LastAttempt.Before(beat.At) {
					beat.Outcome = "ok"
				}
			}
			if beat.Outcome == "ok" || beat.Outcome == "E_UPDATE_FAILED" || beat.Outcome == "E_UPDATE_OFFLINE" {
				beat.WorkAt, beat.WorkOutcome = beat.At, beat.Outcome
			}
			if saveErr := beat.save(path); err == nil {
				err = saveErr
			}
		}
		if !errors.Is(err, ErrUpdateBusy) && action != "tick" {
			if printErr := printMaintenance(c, path, format, state); err == nil {
				err = printErr
			}
		}
		return err
	default:
		return fmt.Errorf("use envpilot updates check|run|status|history|notices|enable|disable")
	}
}

type scheduledTrigger struct {
	Notify             *bool               `json:"notify,omitempty"`
	LastNotice         uint64              `json:"last_notice,omitempty"`
	Notices            []maintenanceNotice `json:"notices,omitempty"`
	Active             map[string]bool     `json:"active,omitempty"`
	results            []UpdateResult
	newNotices         []maintenanceNotice
	At                 time.Time `json:"at"`
	Outcome            string    `json:"outcome"`
	WorkAt             time.Time `json:"work_at,omitempty"`
	WorkOutcome        string    `json:"work_outcome,omitempty"`
	ConfigInvalidSince time.Time `json:"config_invalid_since,omitempty"`
	ConfigRecovered    time.Time `json:"config_recovered,omitempty"`
}

// Invalid YAML prevents the normal command from loading its policy. Record a
// scheduled wake using the selected path only; never echo a sensitive scalar.
func InvalidMaintenanceConfig(path, action, format, lang string) error {
	if action == "tick" {
		b := scheduledTrigger{At: time.Now().UTC(), Outcome: "E_UPDATE_CONFIG_INVALID"}
		if err := b.save(path); err != nil {
			return err
		}
	} else if action == "status" {
		s := inspectScheduler(path, time.Now())
		state, err := readUpdateState(path)
		if err != nil {
			return err
		}
		if format == "json" {
			err = json.NewEncoder(os.Stdout).Encode(map[string]any{"config_error": "E_UPDATE_CONFIG_INVALID", "scheduler": s, "results": state.Results})
			if err != nil {
				return err
			}
		} else {
			fmt.Printf("%s: E_UPDATE_CONFIG_INVALID | %s: %s %s | %s: %s %s\n", Text(lang, "Configuration", "配置"), Text(lang, "Last scheduled trigger", "上次定时触发"), updateTime(s.LastTrigger), s.LastOutcome, Text(lang, "Last scheduled work", "最近实际维护"), updateTime(s.LastWork), s.LastWorkOutcome)
		}
	}
	return errUpdateConfigInvalid
}

func (b scheduledTrigger) save(path string) error {
	file := updateStatePath(path) + ".trigger"
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(file+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	// A long-running tick may finish after a later tick reported a busy lock.
	for n := 0; ; n++ {
		err = lockUpdateFile(lock)
		if err == nil {
			break
		}
		if n >= 20 {
			return err
		}
		time.Sleep(5 * time.Millisecond)
	}
	defer unlockUpdateFile(lock)
	previous, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil {
		var stored scheduledTrigger
		if err := json.Unmarshal(previous, &stored); err != nil {
			return fmt.Errorf("E_UPDATE_TRIGGER_STATE")
		}
		b.Notices, b.LastNotice, b.Active = stored.Notices, stored.LastNotice, stored.Active
		if b.Notify == nil || (!b.At.IsZero() && stored.At.After(b.At)) {
			b.Notify = stored.Notify
		}
		if stored.WorkAt.After(b.WorkAt) {
			b.WorkAt, b.WorkOutcome = stored.WorkAt, stored.WorkOutcome
		}
		if stored.At.After(b.At) {
			// A busy wake can be newer than the active job. Preserve the latest
			// wake while recording the finished job independently.
			b.At, b.Outcome = stored.At, stored.Outcome
		}
		b.ConfigInvalidSince, b.ConfigRecovered = stored.ConfigInvalidSince, stored.ConfigRecovered
	}
	if b.Outcome == "E_UPDATE_CONFIG_INVALID" && b.ConfigInvalidSince.IsZero() {
		b.ConfigInvalidSince = b.At
		b.newNotices = append(b.newNotices, maintenanceNotice{At: b.At, Component: "config", Status: b.Outcome})
	} else if b.Outcome != "E_UPDATE_CONFIG_INVALID" && b.Outcome != "running" && b.Outcome != "E_UPDATE_BUSY" && !b.ConfigInvalidSince.IsZero() {
		b.ConfigInvalidSince, b.ConfigRecovered = time.Time{}, b.At
		b.newNotices = append(b.newNotices, maintenanceNotice{At: b.At, Component: "config", Status: "recovered"})
	}
	// Project durable component state under the same lock as the sequence.
	// Replaying after an interrupted write cannot duplicate an alert.
	for _, r := range b.results {
		if b.Active[r.Component] == r.AlertActive {
			continue
		}
		n := maintenanceNotice{At: r.LastAttempt, Component: r.Component, Status: "recovered"}
		if r.AlertActive {
			if b.Active == nil {
				b.Active = make(map[string]bool)
			}
			b.Active[r.Component] = true
			n.Status, n.FailedWindows = r.FailureCode, r.FailedWindows
		} else {
			delete(b.Active, r.Component)
			if !r.LastRecovery.IsZero() {
				n.At = r.LastRecovery
			}
		}
		b.newNotices = append(b.newNotices, n)
	}
	if len(b.newNotices) != 0 {
		for _, n := range b.newNotices {
			b.LastNotice++
			n.ID = b.LastNotice
			b.Notices = append(b.Notices, n)
		}
		if len(b.Notices) > 64 {
			b.Notices = b.Notices[len(b.Notices)-64:]
		}
	}
	data, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if bytes.Equal(data, previous) {
		return nil
	}
	return WriteAtomic(file, data, 0600)
}
