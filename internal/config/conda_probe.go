package config

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Stored inside the component's existing per-node, per-config update state.
// A light observation never moves the last full verification timestamp.
type CondaProbeResult struct {
	Distribution   string            `json:"distribution"`
	Mode           string            `json:"mode,omitempty"`
	VersionStatus  string            `json:"version_status"`
	LastFullCheck  time.Time         `json:"last_full_check,omitempty"`
	LastFullStatus string            `json:"last_full_status,omitempty"`
	LastFullError  string            `json:"last_full_error,omitempty"`
	Fingerprint    string            `json:"fingerprint,omitempty"`
	Diagnostics    []CondaDiagnostic `json:"diagnostics,omitempty"`
}

func condaBasePrefix(conda string) string {
	bin := filepath.Dir(conda)
	dir := filepath.Dir(bin)
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(bin), "bin") && strings.EqualFold(filepath.Base(dir), "Library") {
		return filepath.Dir(dir)
	}
	return dir
}

// No imports or package content reads on slow shared storage. Directory
// timestamps cover package additions/removals; include the relevant records
// and launchers to catch in-place replacements. On any ambiguity do a full
// probe. Never store raw paths, channel names or environment values.
func condaBaseFingerprint(conda, rc string) string {
	prefix := condaBasePrefix(conda)
	real, err := filepath.EvalSymlinks(prefix)
	if err != nil {
		return ""
	}
	metadata := filepath.Join(prefix, "conda-meta")
	files, err := os.ReadDir(metadata)
	if err != nil {
		return ""
	}
	hash := sha256.New()
	fmt.Fprintf(hash, "base-v1\x00%s\x00%s\x00", prefix, real)
	paths := []string{conda, mambaInBase(conda), rc, filepath.Join(prefix, ".condarc"), metadata, filepath.Join(metadata, "history")}
	for _, file := range files {
		name := file.Name()
		if strings.HasSuffix(name, ".json") {
			fmt.Fprintf(hash, "%s\x00", name)
			if strings.HasPrefix(name, "conda-") || strings.HasPrefix(name, "mamba-") ||
				strings.HasPrefix(name, "libmamba") || strings.HasPrefix(name, "python-") {
				paths = append(paths, filepath.Join(metadata, name))
			}
		}
	}
	for _, path := range paths {
		if path == "" {
			continue
		}
		st, err := os.Stat(path)
		if os.IsNotExist(err) {
			fmt.Fprintf(hash, "%s\x00missing\x00", path)
			continue
		}
		if err != nil {
			return ""
		}
		fmt.Fprintf(hash, "%s\x00%d:%d:%d\x00", path, st.Size(), st.Mode(), st.ModTime().UnixNano())
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

// One runner checks both commands in sequence. Share an actual info --json
// observation once across the peer, never across different bases or installs.
func newCondaProbe() func(Config, string, *CondaProbeResult, time.Time, bool) (string, *CondaProbeResult, error) {
	type observation struct {
		base, tool, condaVersion string
		at                       time.Time
		detail                   CondaDiagnostic
		err                      error
	}
	var shared observation
	return func(c Config, name string, prev *CondaProbeResult, now time.Time, force bool) (string, *CondaProbeResult, error) {
		last := shared
		shared = observation{}
		p := &CondaProbeResult{Distribution: c.Conda.Distribution}
		conda, _ := componentTool(c, "conda")
		target := conda
		if name == "mamba" && conda != "" {
			target = mambaInBase(conda)
		}
		if target == "" {
			p.VersionStatus = "not_installed"
			return "", p, nil
		}
		switch strings.ToLower(filepath.Base(condaBasePrefix(conda))) {
		case "anaconda3":
			p.Distribution = "anaconda"
		case "miniconda3":
			p.Distribution = "miniconda"
		}
		home, _ := os.UserHomeDir()
		rc := filepath.Join(home, ".condarc")
		base := condaBaseFingerprint(conda, rc)
		version, err := componentVersionAtDiagnostic(target, name, &p.Diagnostics)
		if base != "" && err == nil {
			p.Fingerprint = fmt.Sprintf("%x", sha256.Sum256([]byte(base+"\x00"+name+"\x00"+version)))
		}
		if prev != nil && (err != nil || p.Fingerprint != "" && prev.Fingerprint == p.Fingerprint) {
			p.LastFullCheck, p.LastFullStatus, p.LastFullError = prev.LastFullCheck, prev.LastFullStatus, prev.LastFullError
		}
		if err != nil {
			p.VersionStatus = "failed"
			return "", p, err
		}
		p.VersionStatus = "ok"
		p.Mode = "full"
		elapsed := now.Sub(p.LastFullCheck)
		reuse := !force && base != "" && last.base == base && last.tool != name &&
			(name != "conda" || last.condaVersion == version)
		if !reuse && !force && c.Conda.ProbeMode == "light" && p.LastFullStatus == "ok" &&
			!p.LastFullCheck.IsZero() && elapsed >= 0 && elapsed < time.Duration(c.Conda.FullProbeIntervalDays)*24*time.Hour {
			p.Mode = "light"
			return version, p, nil
		}
		if reuse {
			p.LastFullCheck, err = last.at, last.err
			p.Diagnostics = append(p.Diagnostics, last.detail)
		} else {
			condaVersion := version
			if name == "mamba" {
				condaVersion, err = componentVersionAtDiagnostic(conda, "conda", &p.Diagnostics)
				p.Diagnostics[len(p.Diagnostics)-1].Stage = "peer_version"
				if err != nil {
					p.Fingerprint = ""
					return version, p, err
				}
			}
			p.LastFullCheck = now.UTC()
			err = checkCondaPluginsDiagnostic(conda, rc, condaVersion, &p.Diagnostics)
			d := &p.Diagnostics[len(p.Diagnostics)-1]
			if err == nil && d.Reason == "no_metadata" {
				err = fmt.Errorf("E_UPDATE_PROBE_FORMAT")
			}
			if err == nil && base != "" && base != condaBaseFingerprint(conda, rc) {
				d.Reason = "metadata_changed"
				err = fmt.Errorf("E_UPDATE_PROBE_FORMAT")
			}
			shared = observation{base, name, condaVersion, p.LastFullCheck, *d, err}
		}
		p.LastFullStatus, p.LastFullError = "ok", ""
		if err != nil {
			p.LastFullStatus, p.LastFullError = "failed", probeCode(err)
			if p.Diagnostics[len(p.Diagnostics)-1].Reason == "no_metadata" {
				p.LastFullStatus = "unavailable"
			}
		}
		return version, p, err
	}
}
