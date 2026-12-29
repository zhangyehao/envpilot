package config

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var ErrUpdateBusy = errors.New("E_UPDATE_BUSY: another envpilot installation or update is running")

// A kernel lock is released even after a crash. Never unlink its inode.
func WithUpdateLock(fn func() error) error {
	if err := os.MkdirAll(Dir(), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(Dir(), "update.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = lockUpdateFile(f); err != nil {
		return ErrUpdateBusy
	}
	defer unlockUpdateFile(f)
	return fn()
}

func LockedCommand(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("update-lock requires a command")
	}
	return WithUpdateLock(func() error {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Env = append(os.Environ(), "ENVPILOT_UPDATE_LOCK_HELD=1")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run()
	})
}

type UpdateResult struct {
	CondaProbe          *CondaProbeResult `json:"conda_probe,omitempty"`
	RetryAt             time.Time         `json:"retry_at,omitempty"`
	FailedSource        string            `json:"failed_source,omitempty"`
	ConsecutiveFailures int               `json:"consecutive_failures,omitempty"`
	FailedWindows       int               `json:"failed_windows"`
	LastFailedWindow    string            `json:"last_failed_window,omitempty"`
	FailureCode         string            `json:"failure_code,omitempty"`
	FailedInstall       bool              `json:"failed_install,omitempty"`
	AlertActive         bool              `json:"alert_active"`
	LastRecovery        time.Time         `json:"last_recovery,omitempty"`
	LastUpstreamSuccess time.Time         `json:"last_upstream_success"`
	PendingSwitch       bool              `json:"pending_switch,omitempty"`
	LastAttempt         time.Time         `json:"last_attempt"`
	LastSuccess         time.Time         `json:"last_success"`
	LastApplied         time.Time         `json:"last_applied"`
	NextCheck           time.Time         `json:"next_check"`
	Component           string            `json:"component"`
	Installed           string            `json:"installed,omitempty"`
	Latest              string            `json:"latest,omitempty"`
	Status              string            `json:"status"`
	ErrorCode           string            `json:"error_code,omitempty"`
}
type UpdateState struct {
	LastAttempt time.Time      `json:"last_attempt"`
	LastSuccess time.Time      `json:"last_success"`
	NextCheck   time.Time      `json:"next_check"`
	Results     []UpdateResult `json:"results"`
}

// Stable JSON is also consumed by monitoring tools. Do not store raw errors,
// headers, authentication or installer output in this public status file.
func updateStatePath(path string) string {
	path, _ = filepath.Abs(path)
	host, _ := os.Hostname()
	sum := sha256.Sum256([]byte(path + "\x00" + host))
	return filepath.Join(Dir(), "updates", hex.EncodeToString(sum[:8])+".json")
}
func readUpdateState(path string) (UpdateState, error) {
	var state UpdateState
	b, err := os.ReadFile(updateStatePath(path))
	if os.IsNotExist(err) {
		return state, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &state)
		// Older releases used "compatible" for all successful no-op installs.
		for i := range state.Results {
			if state.Results[i].Status == "compatible" {
				state.Results[i].Status = "unchanged"
			}
		}
	}
	return state, err
}

var stableVersion = regexp.MustCompile(`^v?([0-9]+)\.([0-9]+)\.([0-9]+)$`)

func newerVersion(latest, installed string) bool {
	a, b := stableVersion.FindStringSubmatch(latest), stableVersion.FindStringSubmatch(installed)
	if a == nil || b == nil {
		return false // Unknown/development builds must never be downgraded.
	}
	for i := 1; i <= 3; i++ {
		av, ae := strconv.ParseUint(a[i], 10, 64)
		bv, be := strconv.ParseUint(b[i], 10, 64)
		if ae != nil || be != nil {
			return false
		}
		if av != bv {
			return av > bv
		}
	}
	return false
}

// Metadata checks are bounded separately from package downloads. No provider
// credentials or GitHub tokens are attached to these public requests.
func fetchUpdateJSON(endpoint string, dst any) error {
	b, err := fetchReleaseBytes(endpoint, 4<<20, true)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

const metadataBudget = 20 * time.Second

// Release metadata, checksums and packages share rate-limit and retry handling.
// A short read must never be mistaken for a complete checksum file.
func fetchReleaseBytes(endpoint string, limit int64, metadata bool) ([]byte, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("E_UPDATE_URL")
	}
	timeout, budget := 90*time.Second, 180*time.Second
	if metadata {
		timeout, budget = 8*time.Second, metadataBudget
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	client := maintenanceClient(timeout)
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
		if err != nil {
			return nil, fmt.Errorf("E_UPDATE_URL")
		}
		if metadata {
			req.Header.Set("Accept", "application/json")
		}
		req.Header.Set("User-Agent", "envpilot-update-check")
		resp, err := client.Do(req)
		retry, delay := false, time.Duration(1<<attempt)*time.Second
		if err != nil {
			err = &upstreamError{Code: networkErrorCode(err), Host: parsed.Hostname()}
			retry = true
		} else if resp.StatusCode == http.StatusOK {
			b, readErr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
			_ = resp.Body.Close()
			if int64(len(b)) > limit {
				return nil, fmt.Errorf("E_UPDATE_RESPONSE: release response exceeds size limit")
			}
			if readErr == nil {
				return b, nil
			}
			err = &upstreamError{Code: networkErrorCode(readErr), Host: parsed.Hostname()}
			retry = true
		} else {
			retry = resp.StatusCode == 408 || resp.StatusCode == 429 || resp.StatusCode == 502 || resp.StatusCode == 503 || resp.StatusCode == 504 || resp.StatusCode == 500
			e := responseError(resp, parsed.Hostname(), time.Now())
			err = e
			if !e.RetryAt.IsZero() {
				delay = time.Until(e.RetryAt)
			}
			_ = resp.Body.Close()
		}
		if !retry || attempt == 2 || delay > 8*time.Second {
			return nil, err // Long rate limits are deferred to the next scheduled attempt.
		}
		select {
		case <-ctx.Done():
			return nil, &upstreamError{Code: "E_UPDATE_TIMEOUT", Host: parsed.Hostname()}
		case <-time.After(max(delay, 0)):
		}
	}
	return nil, fmt.Errorf("E_UPDATE_NETWORK")
}

func latestUpdate(c Config, component string) (string, error) {
	if component != "codex" && component != "envpilot" {
		return latestComponent(component)
	}
	if component == "codex" {
		var data struct {
			Version string `json:"version"`
		}
		if err := fetchUpdateJSON("https://registry.npmjs.org/@openai/codex/latest", &data); err != nil {
			return "", err
		}
		if !stableVersion.MatchString(data.Version) {
			return "", fmt.Errorf("E_UPDATE_RELEASE")
		}
		return data.Version, nil
	}
	release, err := envpilotRelease(c.Install.ReleaseSource)
	return strings.TrimPrefix(release.Tag, "v"), err
}

func installedUpdate(c Config, root, component string) (string, error) {
	if component != "codex" && component != "envpilot" {
		return installedComponent(c, component)
	}
	if component == "envpilot" {
		b, err := os.ReadFile(filepath.Join(root, "VERSION"))
		return strings.TrimSpace(string(b)), err
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	h, _ := os.UserHomeDir()
	candidates := []string{
		filepath.Join(Expand(c.Codex.Home), "packages", "standalone", "current", "bin", "codex"+suffix),
		filepath.Join(Expand(c.Codex.Home), "packages", "standalone", "current", "codex"+suffix),
		filepath.Join(h, ".local", "bin", "codex"+suffix),
	}
	if p, err := exec.LookPath("codex"); err == nil {
		candidates = append(candidates, p)
	}
	for _, dir := range c.Shell.Paths {
		candidates = append(candidates, filepath.Join(Expand(dir), "codex"+suffix))
	}
	npm, _ := filepath.Glob(filepath.Join(h, ".nvm", "versions", "node", "*", "bin", "codex"))
	candidates = append(candidates, npm...)
	candidates = append(candidates, filepath.Join(h, "software", "node22", "bin", "codex"))
	if runtime.GOOS == "windows" {
		candidates = append(candidates, filepath.Join(os.Getenv("APPDATA"), "npm", "codex.cmd"))
	}
	for _, p := range candidates {
		st, err := os.Stat(p)
		if err != nil || st.IsDir() {
			continue
		}
		b, err := versionOutput(p, "--version")
		if err != nil {
			return "", fmt.Errorf("E_UPDATE_PROBE")
		}
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "codex-cli ") {
				return strings.TrimSpace(strings.TrimPrefix(line, "codex-cli ")), nil
			}
		}
		return "", fmt.Errorf("E_UPDATE_PROBE")
	}
	return "", nil // Not installed: automatic checks never install a new component.
}

type updateRunner struct {
	condaProbe   func(Config, string, *CondaProbeResult, time.Time, bool) (string, *CondaProbeResult, error)
	now          func() time.Time
	latest       func(Config, string) (string, error)
	installed    func(Config, string, string) (string, error)
	apply        func(Config, string, string, string) error
	task         func(Config, string, string, string) error
	verifyConfig func(bool) error
}

func defaultUpdateRunner() updateRunner {
	return updateRunner{now: time.Now, latest: latestUpdate, installed: installedUpdate, apply: applyUpdate, task: applyUpdate, condaProbe: newCondaProbe()}
}
func applyUpdate(c Config, root, path, component string) error {
	command := []string{"update", component}
	if component == "envpilot" {
		command = []string{"self-update"}
	}
	switch component {
	case "subscription":
		command = []string{"mihomo", "update-subscription"}
	case "models":
		command = []string{"codex", "models", "refresh"}
	case "codex-reconcile":
		command = []string{"codex", "remote", "reconcile"}
	case "codex-verify":
		command = []string{"codex", "remote", "verify-if-running"}
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		shell, err := exec.LookPath("pwsh")
		if err != nil {
			shell = "powershell"
		}
		args := append([]string{"-NoProfile", "-File", filepath.Join(root, "envpilot.ps1")}, command...)
		args = append(args, "-Yes", "-NonInteractive", "-Config", path)
		cmd = exec.Command(shell, args...)
	} else {
		args := append([]string{filepath.Join(root, "envpilot.sh")}, command...)
		args = append(args, "--yes", "--non-interactive", "--config", path)
		cmd = exec.Command("bash", args...)
	}
	cmd.Env = append(os.Environ(), "ENVPILOT_UPDATE_LOCK_HELD=1", "ENVPILOT_UPDATE_ORIGIN=automatic")
	logPath := filepath.Join(Dir(), "updates", "install.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0700); err != nil {
		return err
	}
	if st, err := os.Stat(logPath); err == nil && st.Size() > 2<<20 {
		if err = os.Rename(logPath, logPath+".previous"); err != nil {
			return err
		}
	}
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	_, _ = fmt.Fprintf(log, "\n%s %s\n", time.Now().UTC().Format(time.RFC3339), component)
	// stdout is reserved for the structured updates report.
	cmd.Stdout, cmd.Stderr = io.MultiWriter(os.Stderr, log), io.MultiWriter(os.Stderr, log)
	// No stdin: unattended updates cannot prompt for input.
	return cmd.Run()
}
func updateTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format(time.RFC3339)
}
