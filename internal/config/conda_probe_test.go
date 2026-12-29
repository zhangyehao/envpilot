package config

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCondaProbePolicyMigration(t *testing.T) {
	testHome(t)
	path := filepath.Join(Dir(), "config.yaml")
	source := "version: 1\nconda:\n  prefix: ~/pinned # site setting\n  distribution: anaconda\n"
	if err := WriteAtomic(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := Load(path, nil)
	if err != nil || r.Config.Conda.ProbeMode != "full" || r.Config.Conda.FullProbeIntervalDays != 7 {
		t.Fatal(r.Config.Conda, err)
	}
	if err := MigrateConfig(r, true, io.Discard); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(got, []byte("probe_mode: full")) || !bytes.Contains(got, []byte("full_probe_interval_days: 7")) || !bytes.Contains(got, []byte("# site setting")) {
		t.Fatal(err, string(got))
	}
	for _, bad := range []string{"probe_mode: off", "full_probe_interval_days: -1", "full_probe_interval_days: 366", "full_probe_interval_days: 0"} {
		if _, err := parsedConfig([]byte(source+"  "+bad+"\n"), path); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	if err := WriteAtomic(path, []byte(source+"  probe_mode: light\n  full_probe_interval_days: 30\n"), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := PortableConfig(path)
	if err != nil || bytes.Contains(data, []byte("pinned")) || !bytes.Contains(data, []byte("probe_mode: light")) || !bytes.Contains(data, []byte("full_probe_interval_days: 30")) {
		t.Fatal(err, string(data))
	}
}

func TestCondaProbeWindowsBaseLayouts(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows launchers")
	}
	h := testHome(t)
	for _, bin := range []string{"Library/bin", "Scripts"} {
		c := Defaults()
		c.Conda.Prefix = filepath.Join(h, bin, "base")
		conda := filepath.Join(c.Conda.Prefix, bin, "conda.exe")
		mamba := filepath.Join(c.Conda.Prefix, "Scripts", "mamba.exe")
		for _, launch := range []string{conda, mamba} {
			if err := WriteAtomic(launch, []byte("fixture"), 0700); err != nil {
				t.Fatal(err)
			}
		}
		for component, expected := range map[string]string{"conda": conda, "mamba": mamba} {
			if got, ok := componentTool(c, component); !ok || got != expected {
				t.Fatalf("%s resolved to %q, want %q", component, got, expected)
			}
		}
	}
}

func condaProbeFixture(t *testing.T) Config {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Unix command fixture")
	}
	h := testHome(t)
	c := Defaults()
	c.Conda.Prefix = filepath.Join(h, "miniconda3")
	c.SourcePath = filepath.Join(Dir(), "config.yaml")
	c.Updates.Components = []string{"conda", "mamba", "git"}
	c.Updates.Envpilot, c.Updates.Models.Enabled = false, false
	t.Setenv("PROBE_SCENARIO", "")
	t.Setenv("TEST_CONDA_VERSION", "26.1.0")
	for name, script := range map[string]string{
		"miniconda3/bin/conda": `#!/bin/sh
echo "conda $1" >> "$HOME/probes"
if [ "$1" = --version ]; then
  echo "conda $TEST_CONDA_VERSION"
  exit 0
fi
[ "$1" = info ] || exit 91
echo "private-value" >&2
case "$PROBE_SCENARIO" in
  signal) kill -TERM $$ ;;
  timeout) (sleep 1; touch "$HOME/child-survived") & wait ;;
  exit) exit 19 ;;
  invalid_json) echo 'private-value'; exit 0 ;;
  plugin) echo 'Error while loading conda entry point: private-value' >&2 ;;
  prefix_mismatch) echo '{"conda_version":"26.1.0","root_prefix":"/private-value"}'; exit 0 ;;
  version_mismatch) echo '{"conda_version":"23.1.0"}'; exit 0 ;;
esac
printf '{"conda_version":"%s","solver":{"user_agent":"conda-libmamba-solver/26.1.0"}}\n' "$TEST_CONDA_VERSION"
`,
		"miniconda3/bin/mamba":         "#!/bin/sh\necho \"mamba $1\" >> \"$HOME/probes\"\necho 'mamba 2.8.0'\n",
		"anaconda3/bin/conda":          "#!/bin/sh\ntouch \"$HOME/wrong-base\"\nexit 9\n",
		"anaconda3/bin/mamba":          "#!/bin/sh\ntouch \"$HOME/wrong-base\"\nexit 9\n",
		"software/git/current/bin/git": "#!/bin/sh\necho 'git version 2.56.1'\n",
		"miniconda3/conda-meta/conda-libmamba-solver-26.1.0-py_0.json": "{}",
	} {
		if err := WriteAtomic(filepath.Join(h, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", filepath.Join(h, "anaconda3", "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	return c
}

func TestCondaLightProbeRespectsBaseAndRecency(t *testing.T) {
	c := condaProbeFixture(t)
	c.Conda.ProbeMode = "light"
	start := time.Date(2026, 12, 29, 3, 0, 0, 0, time.UTC)
	attempt := func(prev *CondaProbeResult, days int, force bool, mode string) *CondaProbeResult {
		t.Helper()
		v, probe, err := newCondaProbe()(c, "conda", prev, start.Add(time.Duration(days)*24*time.Hour), force)
		if err != nil || v != os.Getenv("TEST_CONDA_VERSION") || probe.Mode != mode || probe.LastFullStatus != "ok" || probe.Distribution != "miniconda" {
			t.Fatalf("version %s probe %+v err %v", v, probe, err)
		}
		return probe
	}
	first := attempt(nil, 0, false, "full")
	light := attempt(first, 6, false, "light")
	if !light.LastFullCheck.Equal(first.LastFullCheck) || len(light.Diagnostics) != 1 {
		t.Fatal(light)
	}
	full := attempt(light, 7, false, "full")
	full = attempt(full, 8, true, "full")
	if err := WriteAtomic(filepath.Join(c.Conda.Prefix, "conda-meta", "libmambapy-2.9.0-py_0.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	full = attempt(full, 9, false, "full")
	t.Setenv("TEST_CONDA_VERSION", "26.2.0")
	full = attempt(full, 10, false, "full")
	if err := WriteAtomic(filepath.Join(os.Getenv("HOME"), ".condarc"), []byte("channels: [private-value]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	full = attempt(full, 11, false, "full")
	c.Conda.ProbeMode = "full"
	attempt(full, 12, false, "full")
	c.Conda.Prefix = filepath.Join(t.TempDir(), "absent")
	for _, name := range []string{"conda", "mamba"} {
		v, probe, err := newCondaProbe()(c, name, full, start, false)
		if err != nil || v != "" || probe.VersionStatus != "not_installed" || probe.Fingerprint != "" {
			t.Fatal(v, probe, err)
		}
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "wrong-base")); !os.IsNotExist(err) {
		t.Fatal("checked unselected base")
	}
}

func TestCondaFullProbeFailureIsStickyUntilVerified(t *testing.T) {
	c := condaProbeFixture(t)
	c.Conda.ProbeMode = "light"
	now := time.Now().UTC().Truncate(time.Second)
	run := func(path, scenario string, fail bool) []UpdateResult {
		t.Helper()
		t.Setenv("PROBE_SCENARIO", scenario)
		u := defaultUpdateRunner()
		u.now = func() time.Time { return now }
		u.latest = func(_ Config, component string) (string, error) {
			return map[string]string{"conda": "26.1.0", "mamba": "2.8.0", "git": "2.56.1"}[component], nil
		}
		u.apply = func(Config, string, string, string) error { t.Fatal("unexpected install"); return nil }
		s, err := u.run(c, "", path, true)
		if (err != nil) != fail || len(s.Results) != 3 || s.Results[2].Status != "current" {
			t.Fatalf("state: %+v, err: %v", s, err)
		}
		encoded, err := SafeJSON(s)
		if err != nil || bytes.Contains(encoded, []byte("private-value")) || bytes.Contains(encoded, []byte(c.Conda.Prefix)) {
			t.Fatal("probe data leaked")
		}
		return s.Results[:2]
	}
	for _, r := range run(c.SourcePath, "plugin", true) {
		if r.Status != "failed" || r.ErrorCode != "E_CONDA_PLUGIN" || r.Installed == "" || r.CondaProbe.VersionStatus != "ok" || r.CondaProbe.LastFullStatus != "failed" || !r.LastSuccess.IsZero() || !r.LastApplied.IsZero() || r.FailedWindows != 0 {
			t.Fatal(r)
		}
	}
	now = now.Add(time.Hour)
	for _, r := range run(c.SourcePath, "plugin", true) {
		if r.CondaProbe.Mode != "full" || r.ConsecutiveFailures != 2 {
			t.Fatal(r)
		}
	}
	now = now.Add(time.Hour)
	for _, r := range run(c.SourcePath, "", false) {
		if !r.LastSuccess.Equal(now) || !r.LastRecovery.Equal(now) || !r.LastApplied.IsZero() || r.CondaProbe.LastFullStatus != "ok" {
			t.Fatal(r)
		}
	}
	now = now.Add(time.Hour)
	for _, r := range run(c.SourcePath, "exit", false) {
		if r.CondaProbe.Mode != "light" || r.CondaProbe.LastFullCheck.Equal(now) {
			t.Fatal(r)
		}
	}
	run(filepath.Join(Dir(), "other.yaml"), "exit", true)
	log, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), "probes"))
	if err != nil || bytes.Count(log, []byte("conda info")) != 4 || bytes.Contains(log, []byte("install")) {
		t.Fatal(string(log), err)
	}
}

func TestCondaProbeCannotReuseLightSuccessAfterInstallFailure(t *testing.T) {
	c := condaProbeFixture(t)
	c.Conda.ProbeMode = "light"
	c.Updates.Timezone = "UTC"
	c.Updates.AutoApply = true
	now := time.Date(2026, 12, 29, 3, 30, 0, 0, time.UTC)
	u := defaultUpdateRunner()
	u.now = func() time.Time { return now }
	u.latest = func(Config, string) (string, error) { return "26.2.0", nil }
	u.apply = func(Config, string, string, string) error { t.Fatal("unsafe automatic installation"); return nil }
	prev, err := u.check(c, "", c.SourcePath, UpdateResult{Component: "conda"}, c.Updates, false)
	if err != nil || prev.Status != "available" || prev.CondaProbe.LastFullStatus != "ok" {
		t.Fatal(prev, err)
	}
	prev.FailedInstall = true
	t.Setenv("PROBE_SCENARIO", "plugin")
	fail, err := u.check(c, "", c.SourcePath, prev, c.Updates, true)
	if err != nil || fail.Status != "failed" || fail.ErrorCode != "E_CONDA_PLUGIN" || fail.CondaProbe.Mode != "full" {
		t.Fatal(fail, err)
	}
	meta := filepath.Join(c.Conda.Prefix, "conda-meta")
	if err := os.Rename(meta, meta+".absent"); err != nil {
		t.Fatal(err)
	}
	missing, err := u.check(c, "", c.SourcePath, prev, c.Updates, true)
	if err != nil || missing.Status != "failed" || missing.CondaProbe.LastFullStatus != "unavailable" {
		t.Fatal(missing, err)
	}
}

func TestCondaPluginProbeDiagnostics(t *testing.T) {
	c := condaProbeFixture(t)
	conda, _ := componentTool(c, "conda")
	for _, tc := range []struct {
		reason, code string
		exit         int
	}{
		{"exit", "E_UPDATE_PROBE_COMMAND", 19},
		{"invalid_json", "E_UPDATE_PROBE_FORMAT", 0},
		{"plugin", "E_CONDA_PLUGIN", 0},
		{"prefix_mismatch", "E_UPDATE_PROBE_FORMAT", 0},
		{"version_mismatch", "E_UPDATE_PROBE_FORMAT", 0},
		{"signal", "E_UPDATE_PROBE_COMMAND", -1},
		{"timeout", "E_UPDATE_PROBE_TIMEOUT", -1},
	} {
		t.Setenv("PROBE_SCENARIO", tc.reason)
		timeout := 5 * time.Second
		if tc.reason == "timeout" {
			timeout = 200 * time.Millisecond
		}
		var ds []CondaDiagnostic
		err := probeCondaPlugins(conda, "", "26.1.0", timeout, &ds)
		if err == nil || err.Error() != tc.code || len(ds) != 1 {
			t.Fatal(tc, ds, err)
		}
		d := ds[0]
		if d.Stage != "plugins" || d.Reason != tc.reason || d.TimeoutMS <= 0 || tc.exit < 0 && (d.Signal == 0 || d.ExitCode != nil) || tc.exit >= 0 && (d.ExitCode == nil || *d.ExitCode != tc.exit) {
			t.Fatalf("%+v: %+v", tc, d)
		}
	}
	time.Sleep(1100 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "child-survived")); !os.IsNotExist(err) {
		t.Fatal("timed out info launcher left a child alive")
	}
	t.Setenv("PROBE_SCENARIO", "")
	if err := WriteAtomic(filepath.Join(c.Conda.Prefix, "conda-meta", "conda-libmamba-solver-24.1.0-py_0.json"), []byte("private-value"), 0600); err != nil {
		t.Fatal(err)
	}
	_, p, err := newCondaProbe()(c, "conda", nil, time.Now(), false)
	if err == nil || !strings.Contains(err.Error(), "E_CONDA_PLUGIN") || p.Diagnostics[1].Reason != "metadata_mismatch" {
		t.Fatal(err, p)
	}
}
