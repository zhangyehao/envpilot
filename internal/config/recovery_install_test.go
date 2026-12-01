package config

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRestoreWithDamagedConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ENVPILOT_CONFIG_DIR", filepath.Join(home, "settings"))
	path := filepath.Join(home, "personal.yaml")
	original := "version: 1\nlanguage: en\n# preserved\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := Load(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := SnapshotCreate(r.Config, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("version: ["), 0600); err != nil {
		t.Fatal(err)
	}
	var preview bytes.Buffer
	if err = RestoreFromSnapshot(path, []string{snap, "--preview"}, nil, &preview); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(preview.String(), path) || strings.Contains(preview.String(), original) {
		t.Fatal(preview.String())
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "version: [" {
		t.Fatal("preview changed file", err)
	}
	if err = RestoreFromSnapshot(path, nil, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(path)
	if err != nil || string(b) != original {
		t.Fatal("restore did not use archived configuration", err)
	}
}

func TestRecoverSymlinkedConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ENVPILOT_CONFIG_DIR", filepath.Join(home, "settings"))
	file := filepath.Join(t.TempDir(), "preferences.yaml")
	link := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(file, []byte("version: 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks unavailable: %v", err)
		}
		t.Fatal(err)
	}
	r, err := Load(link, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SnapshotCreate(r.Config, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("broken: ["), 0600); err != nil {
		t.Fatal(err)
	}
	if err := RestoreFromSnapshot(link, nil, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	if actual, err := os.Readlink(link); err != nil || actual != file {
		t.Fatal(actual, err)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "version: 1\n" {
		t.Fatal(string(data), err)
	}
}

func TestResumeOnlyRemainingOriginalStages(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ENVPILOT_CONFIG_DIR", filepath.Join(home, "cfg"))
	t.Setenv("ENVPILOT_UPDATE_ORIGIN", "")
	t.Setenv("ENVPILOT_RESUMING_INSTALL", "")
	r := Resolved{Config: Defaults(), Path: filepath.Join(home, "selected.yaml")}
	r.Config.Install.Mode = "offline"
	var start bytes.Buffer
	err := InstallProgress(r, home, []string{"start", "update", "asset=" + home, "git", "python"}, &start)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(start.String())
	if err = InstallProgress(r, home, []string{"done", id, "git"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err = InstallProgress(r, home, []string{"done", id, "git"}, io.Discard); err == nil {
		t.Fatal("completed out-of-order stage")
	}
	var fixture string
	name := "envpilot.sh"
	if runtime.GOOS == "windows" {
		name = "envpilot.ps1"
		fixture = "[IO.File]::WriteAllText($env:ENVPILOT_TEST_ARGS, ($args -join [char]10)); if ($env:ENVPILOT_TEST_FAIL -eq '1') {exit 3}"
	} else {
		fixture = "printf '%s\\n' \"$@\" > \"$ENVPILOT_TEST_ARGS\"\n[ \"$ENVPILOT_TEST_FAIL\" != 1 ]\n"
	}
	if err = os.WriteFile(filepath.Join(home, name), []byte(fixture), 0700); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(home, "args")
	t.Setenv("ENVPILOT_TEST_ARGS", out)
	t.Setenv("ENVPILOT_TEST_FAIL", "1")
	if err = InstallProgress(r, home, []string{"resume"}, io.Discard); err == nil {
		t.Fatal("lost failure")
	}
	t.Setenv("ENVPILOT_TEST_FAIL", "0")
	if err = InstallProgress(r, home, []string{"resume", "--yes"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Split(string(b), "\n")
	if len(fields) < 6 || fields[0] != "update" || fields[1] != "python" || !containsComponent(fields, "offline") || !containsComponent(fields, r.Path) {
		t.Fatal(fields)
	}
	var empty bytes.Buffer
	if err = InstallProgress(r, home, []string{"resume"}, &empty); err != nil || strings.Contains(empty.String(), "python") {
		t.Fatal(err, empty.String())
	}
}
