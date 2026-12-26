package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSourceUpdateGitSelectionAndFastForward(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs Git")
	}
	home := testHome(t)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	origin := filepath.Join(home, "release repository")
	local := filepath.Join(home, "my checkout")
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s (%v)", args, out, err)
		}
		return strings.TrimSpace(string(out))
	}
	git(home, "init", "-q", origin)
	git(origin, "config", "user.name", "EnvPilot test")
	git(origin, "config", "user.email", "test@example.invalid")
	release := func(version string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(origin, "VERSION"), []byte(version+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		git(origin, "add", "VERSION")
		git(origin, "commit", "-qm", version)
		git(origin, "tag", "-a", "v"+version, "-m", version)
	}
	release("0.4.7")
	git(home, "clone", "-q", origin, local)
	git(local, "tag", "v90.0.0")
	release("0.9.0")
	release("0.10.0")
	want := git(origin, "rev-parse", "HEAD")
	release("0.11.0-rc1")
	cfg := Defaults()
	cfg.Install.Prefix = filepath.Join(home, "my software")
	managed := filepath.Join(cfg.Install.Prefix, "git", "current", "bin", "git")
	if runtime.GOOS != "windows" {
		realGit, _ := exec.LookPath("git")
		t.Setenv("REAL_GIT", realGit)
		legacy := filepath.Join(home, "cron", "git")
		for _, path := range []string{legacy, managed} {
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			script := `#!/bin/sh
case "$*" in *-C*|*--sort*) exit 129 ;; esac
exec "$REAL_GIT" "$@"
`
			if err := os.WriteFile(path, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", filepath.Dir(legacy)+":/usr/bin:/bin")
		got, err := checkoutGit(cfg, local)
		if err != nil || got.executable != managed {
			t.Fatalf("expected the configured managed Git: %+v %v", got, err)
		}
	}
	if err := SourceUpdate(cfg, local, ""); err != nil {
		t.Fatal(err)
	}
	if git(local, "rev-parse", "HEAD") != want {
		t.Fatal("did not follow the latest stable tag on origin")
	}
	if runtime.GOOS != "windows" {
		if err := os.WriteFile(managed, []byte("#!/bin/sh\nexit 127\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	release("0.11.0")
	git(origin, "tag", "-f", "v0.11.0")
	if err := SourceUpdate(cfg, local, ""); err != nil {
		t.Fatalf("legacy PATH fallback failed: %v", err)
	}
	after := git(local, "rev-parse", "HEAD")
	if after != git(origin, "rev-parse", "HEAD") {
		t.Fatal("lightweight tag did not fast-forward")
	}
	dirty := filepath.Join(local, "personal-files")
	if err := os.WriteFile(dirty, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	release("0.12.0")
	if err := SourceUpdate(cfg, local, ""); err == nil || !strings.Contains(err.Error(), "E_UPDATE_DIRTY") {
		t.Fatalf("did not reject a dirty checkout: %v", err)
	}
	if err := os.Remove(dirty); err != nil {
		t.Fatal(err)
	}
	git(local, "tag", "v0.12.0")
	if err := SourceUpdate(cfg, local, ""); err == nil || !strings.Contains(err.Error(), "E_UPDATE_RELEASE") {
		t.Fatalf("did not reject a tag collision: %v", err)
	}
	if git(local, "rev-parse", "HEAD") != after || git(local, "rev-parse", "refs/tags/v0.12.0") != after {
		t.Fatal("checkout or local tag modified on failure")
	}
	git(origin, "tag", "v0.13.0")
	if err := SourceUpdate(cfg, local, ""); err == nil || !strings.Contains(err.Error(), "VERSION") {
		t.Fatalf("did not reject invalid release metadata: %v", err)
	}
	release("0.14.0")
	git(local, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-m", "local")
	diverged := git(local, "rev-parse", "HEAD")
	if err := SourceUpdate(cfg, local, ""); err == nil || !strings.Contains(err.Error(), "E_UPDATE_DIVERGED") {
		t.Fatalf("did not reject a divergent checkout: %v", err)
	}
	if git(local, "rev-parse", "HEAD") != diverged {
		t.Fatal("divergent checkout changed")
	}
}
