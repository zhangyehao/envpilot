package config

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// A journal represents one explicit installation. The old per-component "done"
// file cannot tell us which components an interrupted command was asked to install.
type installJournal struct {
	Action       string   `json:"action"`
	Mode         string   `json:"mode"`
	Prefix       string   `json:"prefix"`
	Asset        string   `json:"asset,omitempty"`
	Distribution string   `json:"conda_distribution,omitempty"`
	Remaining    []string `json:"remaining"`
}

var journalName = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}\.[0-9]{9}\.json$`)

func (j installJournal) valid() bool {
	if (j.Action != "install" && j.Action != "update" && j.Action != "apply") || (j.Mode != "online" && j.Mode != "offline") || j.Prefix == "" {
		return false
	}
	if j.Distribution != "" && j.Distribution != "miniconda" && j.Distribution != "anaconda" {
		return false
	}
	seen := map[string]bool{}
	for _, name := range j.Remaining {
		integration := j.Action == "apply" && (name == "apply-shell" || name == "codex-enable")
		if (!containsComponent(Names, name) && !integration) || seen[name] {
			return false
		}
		seen[name] = true
	}
	return true
}

func saveJournal(file string, j installJournal) error {
	if len(j.Remaining) == 0 {
		return os.Remove(file)
	}
	data, err := json.Marshal(j)
	if err != nil {
		return err
	}
	return WriteAtomic(file, data, 0600)
}

func loadJournal(file string) (installJournal, error) {
	var j installJournal
	data, err := os.ReadFile(file)
	if err != nil {
		return j, err
	}
	if json.Unmarshal(data, &j) != nil || !j.valid() || len(j.Remaining) == 0 {
		return j, fmt.Errorf("E_INSTALL_PROGRESS: invalid installation journal")
	}
	return j, nil
}

func finishStage(dir, id, stage string) error {
	if !journalName.MatchString(id) {
		return fmt.Errorf("E_INSTALL_PROGRESS: invalid operation ID")
	}
	file := filepath.Join(dir, id)
	j, err := loadJournal(file)
	if err != nil {
		return err
	}
	if j.Remaining[0] != stage {
		return fmt.Errorf("E_INSTALL_PROGRESS: unexpected stage %s", stage)
	}
	j.Remaining = j.Remaining[1:]
	return saveJournal(file, j)
}

func InstallProgress(r Resolved, root string, args []string, out io.Writer) error {
	dir := filepath.Join(Dir(), "install-progress", filepath.Base(updateStatePath(r.Path)))
	if len(args) == 0 {
		return fmt.Errorf("E_INSTALL_PROGRESS: missing operation")
	}
	switch args[0] {
	case "start":
		if len(args) < 3 || !strings.HasPrefix(args[2], "asset=") {
			return fmt.Errorf("E_INSTALL_PROGRESS: start ACTION asset=PATH [STAGES...]")
		}
		j := installJournal{Action: args[1], Mode: r.Config.Install.Mode, Prefix: Expand(r.Config.Install.Prefix), Asset: strings.TrimPrefix(args[2], "asset="), Remaining: args[3:]}
		if containsComponent(j.Remaining, "conda") || containsComponent(j.Remaining, "mamba") {
			j.Distribution = r.Config.Conda.Distribution
		}
		if !j.valid() {
			return fmt.Errorf("E_INSTALL_PROGRESS: invalid installation plan")
		}
		if len(j.Remaining) == 0 || os.Getenv("ENVPILOT_UPDATE_ORIGIN") == "automatic" || os.Getenv("ENVPILOT_RESUMING_INSTALL") == "1" {
			return nil
		}
		if j.Asset != "" {
			absolute, err := filepath.Abs(j.Asset)
			if err != nil {
				return err
			}
			j.Asset = absolute
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		id := time.Now().UTC().Format("20060102T150405.000000000") + ".json"
		if err := saveJournal(filepath.Join(dir, id), j); err != nil {
			return err
		}
		fmt.Fprintln(out, id)
		return nil
	case "done":
		if len(args) != 3 {
			return fmt.Errorf("E_INSTALL_PROGRESS: done ID STAGE")
		}
		return finishStage(dir, args[1], args[2])
	case "reset", "resume":
	default:
		return fmt.Errorf("E_INSTALL_PROGRESS: unknown operation")
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var last string
	for _, de := range entries {
		if de.Type().IsRegular() && journalName.MatchString(de.Name()) {
			last = de.Name()
			if args[0] == "reset" {
				if err := os.Remove(filepath.Join(dir, last)); err != nil {
					return err
				}
			}
		}
	}
	if args[0] == "reset" {
		return nil
	}
	if last == "" {
		fmt.Fprintln(out, Text(r.Config.Language, "No recorded installation to resume. For installations interrupted before 0.6.0, repeat the original command.", "没有记录到待续跑的安装。对于 0.6.0 之前中断的安装，请重新执行原命令。"))
		return nil
	}
	j, err := loadJournal(filepath.Join(dir, last))
	if err != nil {
		return err
	}
	fmt.Fprintln(out, Text(r.Config.Language, "Remaining stages:", "剩余阶段："), strings.Join(j.Remaining, ", "))
	for _, stage := range j.Remaining {
		cmd := journalCommand(j, stage, root, r.Path, containsComponent(args[1:], "--yes"), containsComponent(args[1:], "--non-interactive"))
		cmd.Env = append(os.Environ(), "ENVPILOT_RESUMING_INSTALL=1", "ENVPILOT_UPDATE_LOCK_HELD=1")
		if j.Distribution != "" && (stage == "conda" || stage == "mamba") {
			cmd.Env = append(cmd.Env, "ENVPILOT_CONDA_DISTRIBUTION="+j.Distribution, "ENVPILOT_MANAGED_ENVPILOT_CONDA_DISTRIBUTION=")
		}
		if j.Action == "apply" {
			cmd.Env = append(cmd.Env, "EP_CONFIG_APPLY=1")
		}
		cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("resume %s: %w", stage, err)
		}
		if err := finishStage(dir, last, stage); err != nil {
			return err
		}
	}
	return nil
}

func journalCommand(j installJournal, stage, root, configPath string, yes, unattended bool) *exec.Cmd {
	action := j.Action
	if action == "apply" {
		action = "install"
	}
	cmd := []string{action, stage}
	switch stage {
	case "apply-shell":
		cmd = []string{"apply-shell"}
	case "codex-enable":
		cmd = []string{"codex", "remote", "enable"}
	}
	if runtime.GOOS == "windows" {
		cmd = append(cmd, "-Config", configPath, "-Mode", j.Mode, "-Prefix", j.Prefix)
		if j.Asset != "" {
			cmd = append(cmd, "-AssetPath", j.Asset)
		}
		if yes || j.Action == "apply" {
			cmd = append(cmd, "-Yes")
		}
		if unattended {
			cmd = append(cmd, "-NonInteractive")
		}
		shell, err := exec.LookPath("pwsh")
		if err != nil {
			shell = "powershell"
		}
		return exec.Command(shell, append([]string{"-NoProfile", "-File", filepath.Join(root, "envpilot.ps1")}, cmd...)...)
	}
	cmd = append(cmd, "--config", configPath, "--mode", j.Mode, "--prefix", j.Prefix)
	if j.Asset != "" {
		cmd = append(cmd, "--asset-path", j.Asset)
	}
	if yes || j.Action == "apply" {
		cmd = append(cmd, "--yes")
	}
	if unattended {
		cmd = append(cmd, "--non-interactive")
	}
	return exec.Command("bash", append([]string{filepath.Join(root, "envpilot.sh")}, cmd...)...)
}
