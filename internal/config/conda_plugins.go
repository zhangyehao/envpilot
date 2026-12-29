package config

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Keep subprocess output confined to the probe. Diagnostics carry only
// process measurements and fixed, non-secret failure categories.
func runCondaProbe(ctx context.Context, cmd *exec.Cmd, d *CondaDiagnostic) ([]byte, error) {
	stdout, stderr, result, err := runCondaCommand(ctx, cmd, d.Stage)
	*d = result
	switch {
	case d.Reason == "timeout":
		return nil, fmt.Errorf("E_UPDATE_PROBE_TIMEOUT")
	case d.Reason == "start" || d.Reason == "signal":
		return nil, fmt.Errorf("E_UPDATE_PROBE_COMMAND")
	case condaPluginError.Match(stderr):
		d.Reason = "plugin"
		return nil, condaPlugin
	case err != nil:
		return nil, fmt.Errorf("E_UPDATE_PROBE_COMMAND")
	}
	return stdout, nil
}

func checkCondaPlugins(conda, rc, version string) error {
	return checkCondaPluginsDiagnostic(conda, rc, version, nil)
}

func checkCondaPluginsDiagnostic(conda, rc, version string, diagnostics *[]CondaDiagnostic) error {
	return probeCondaPlugins(conda, rc, version, condaProbeTimeout, diagnostics)
}

func probeCondaPlugins(conda, rc, version string, timeout time.Duration, diagnostics *[]CondaDiagnostic) error {
	d := CondaDiagnostic{Stage: "plugins"}
	if diagnostics != nil {
		defer func() { *diagnostics = append(*diagnostics, d) }()
	}
	prefix := condaBasePrefix(conda)
	metadata := filepath.Join(prefix, "conda-meta")
	// A standalone launcher may lack a conventional prefix. Never cache
	// this case as a successful plugin check.
	if st, err := os.Stat(metadata); os.IsNotExist(err) {
		d.Reason = "no_metadata"
		return nil
	} else if err != nil || !st.IsDir() {
		d.Reason = "metadata_unreadable"
		return fmt.Errorf("E_UPDATE_PROBE_COMMAND")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, conda, "info", "--json")
	cmd.Env = cleanCondaEnvironment(os.Environ(), rc)
	data, err := runCondaProbe(ctx, cmd, &d)
	if err != nil {
		return err
	}
	var info struct {
		Version string `json:"conda_version"`
		Root    string `json:"root_prefix"`
		Solver  struct {
			UserAgent string `json:"user_agent"`
		}
	}
	if json.Unmarshal(data, &info) != nil {
		d.Reason = "invalid_json"
		return fmt.Errorf("E_UPDATE_PROBE_FORMAT")
	}
	if info.Version == "" || info.Version != version {
		d.Reason = "version_mismatch"
		return fmt.Errorf("E_UPDATE_PROBE_FORMAT")
	}
	if info.Root != "" {
		want, e1 := os.Stat(prefix)
		actual, e2 := os.Stat(info.Root)
		if e1 != nil || e2 != nil || !os.SameFile(want, actual) {
			d.Reason = "prefix_mismatch"
			return fmt.Errorf("E_UPDATE_PROBE_FORMAT")
		}
	}
	// Do not interpret metacharacters in a user's prefix as a glob.
	files, err := os.ReadDir(metadata)
	if err != nil {
		d.Reason = "metadata_unreadable"
		return fmt.Errorf("E_UPDATE_PROBE_COMMAND")
	}
	for _, field := range strings.Fields(info.Solver.UserAgent) {
		name, v, _ := strings.Cut(field, "/")
		if name != "conda-libmamba-solver" && name != "libmambapy" {
			continue
		}
		found := false
		for _, file := range files {
			rest, ok := strings.CutPrefix(file.Name(), name+"-")
			if !ok || !strings.HasSuffix(rest, ".json") || rest[0] < '0' || rest[0] > '9' {
				continue
			}
			if found || !strings.HasPrefix(rest, v+"-") {
				d.Reason = "metadata_mismatch"
				return condaPlugin
			}
			found = true
		}
	}
	return nil
}
