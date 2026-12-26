package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Bash's stable command reads a fixed registry, including when the selected
// config directory is external. PowerShell's wrapper embeds its config dir.
func commandRegistryPath() string {
	if runtime.GOOS != "windows" {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".config", "envpilot", "command-root")
	}
	return filepath.Join(Dir(), "command-root")
}

func sameDirectory(a, b string) bool {
	left, err := os.Stat(a)
	right, other := os.Stat(b)
	return err == nil && other == nil && os.SameFile(left, right)
}

// An older platform-package caller must still parse this YAML to finish its
// own history event. Publish the new fields after it releases the update lock.
func MigrateShellConfig(r Resolved, root string, out io.Writer) error {
	if os.Getenv("EP_CONFIG_APPLY") == "1" && os.Getenv("ENVPILOT_UPDATE_LOCK_HELD") == "1" {
		home, err := os.UserHomeDir()
		before, _ := os.ReadFile(commandRegistryPath())
		previous := strings.TrimSpace(string(before))
		releases := filepath.Join(home, ".local", "share", "envpilot", "releases")
		if err == nil && sameDirectory(filepath.Dir(root), releases) && !sameDirectory(previous, root) {
			// Read both versions from the packages so a new release cannot
			// silently forget to bump a hard-coded migration threshold.
			if previous != "" {
				version, oldErr := os.ReadFile(filepath.Join(previous, "VERSION"))
				candidate, newErr := os.ReadFile(filepath.Join(root, "VERSION"))
				if oldErr == nil && newErr == nil && !newerVersion(strings.TrimSpace(string(candidate)), strings.TrimSpace(string(version))) {
					return MigrateConfig(r, true, out)
				}
			}
			if err := migrateConfig(r, false, io.Discard); err != nil {
				return err
			}
			if err := WriteAtomic(updateStatePath(r.Path)+".migration", []byte(root), 0600); err != nil {
				return err
			}
			fmt.Fprintln(out, Text(r.Config.Language, "New configuration fields will be added on the next invocation after the previous updater finishes.", "旧版更新程序结束后，下次使用新版配置时会自动补齐新增字段。"))
			return nil
		}
	}
	return MigrateConfig(r, true, out)
}

// Honor a pending handoff only from its registered release. A concurrent
// status call must never migrate the old updater's still-active configuration.
func CompleteConfigHandoff(r Resolved, root string) error {
	if os.Getenv("ENVPILOT_UPDATE_LOCK_HELD") == "1" {
		return nil
	}
	marker := updateStatePath(r.Path) + ".migration"
	target, err := os.ReadFile(marker)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !sameDirectory(root, string(target)) {
		return nil
	}
	err = WithUpdateLock(func() error {
		// Re-check under the shared lock, including after a rollback.
		marked, e := os.ReadFile(marker)
		if os.IsNotExist(e) {
			return nil
		}
		if e != nil {
			return e
		}
		registered, e := os.ReadFile(commandRegistryPath())
		if e != nil || !sameDirectory(root, strings.TrimSpace(string(registered))) || !sameDirectory(root, string(marked)) {
			return e
		}
		if e := migrateConfig(r, true, io.Discard); e != nil {
			return e
		}
		return os.Remove(marker)
	})
	if errors.Is(err, ErrUpdateBusy) {
		return nil
	}
	return err
}
