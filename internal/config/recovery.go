package config

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Restore must work even when the configuration being restored cannot be parsed.
// Only a snapshot in this user's managed snapshot directory may supply the
// recovery configuration that sets the allowed installation prefix.
func RestoreFromSnapshot(configPath string, args []string, overrides map[string]string, out io.Writer) error {
	var dir string
	var preview io.Writer
	for _, arg := range args {
		switch {
		case arg == "--preview":
			preview = out
		case dir == "" && !strings.HasPrefix(arg, "--"):
			dir = arg
		default:
			return fmt.Errorf("restore [SNAPSHOT] [--preview]")
		}
	}
	restore := func() error {
		return restoreSelectedSnapshot(dir, configPath, overrides, preview)
	}
	if preview != nil || os.Getenv("ENVPILOT_UPDATE_LOCK_HELD") == "1" {
		return restore()
	}
	return WithUpdateLock(restore)
}

func restoreSelectedSnapshot(dir, configPath string, overrides map[string]string, preview io.Writer) error {
	if dir == "" {
		b, err := os.ReadFile(filepath.Join(Dir(), "latest-snapshot"))
		if err != nil {
			return err
		}
		dir = strings.TrimSpace(string(b))
	}
	r, err := Load(configPath, overrides)
	if err == nil {
		return restoreSnapshot(dir, r.Config, preview)
	}
	path, err := filepath.Abs(r.Path)
	if err != nil {
		return err
	}
	local, err := filepath.EvalSymlinks(filepath.Join(Dir(), "snapshots"))
	if err != nil {
		return err
	}
	snapshot, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	local, err = filepath.Abs(local)
	if err != nil {
		return err
	}
	snapshot, err = filepath.Abs(snapshot)
	if err != nil || filepath.Dir(snapshot) != local {
		return fmt.Errorf("E_RECOVERY_SCOPE: use a snapshot from %s", local)
	}
	data, err := os.ReadFile(filepath.Join(snapshot, "snapshot.json"))
	if err != nil {
		return err
	}
	var manifest Snapshot
	if json.Unmarshal(data, &manifest) != nil || manifest.Version != 1 {
		return fmt.Errorf("E_RECOVERY_SNAPSHOT")
	}
	configLocation, err := resolvedLocation(path)
	if err != nil {
		return err
	}
	if real, e := filepath.EvalSymlinks(path); e == nil {
		configLocation = real
	}
	for _, e := range manifest.Entries {
		entryPath, err := filepath.Abs(e.Path)
		if err != nil || (entryPath != path && entryPath != configLocation) || e.Link != "" {
			continue
		}
		recovered := Defaults()
		if e.Present {
			if !regexp.MustCompile(`^files/[0-9]+$`).MatchString(e.File) {
				return fmt.Errorf("E_RECOVERY_SNAPSHOT")
			}
			file := filepath.Join(snapshot, e.File)
			actual, err := filepath.EvalSymlinks(file)
			if err != nil || actual != file {
				return fmt.Errorf("E_RECOVERY_SNAPSHOT: unavailable configuration copy")
			}
			bytes, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			recovered, err = parsedConfig(bytes, path)
			if err != nil {
				return fmt.Errorf("E_RECOVERY_CONFIG: choose an earlier snapshot")
			}
		}
		recovered.SourcePath = path
		return restoreSnapshot(snapshot, recovered, preview)
	}
	return fmt.Errorf("E_RECOVERY_CONFIG: snapshot does not contain the selected configuration")
}
