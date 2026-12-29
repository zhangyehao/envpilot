package config

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCondaProtectsExistingBase(t *testing.T) {
	pkg := func(name, version string) condaPackage {
		return condaPackage{Name: name, Version: version, BuildString: "py_0"}
	}
	for _, tc := range []struct {
		name         string
		link, unlink []condaPackage
		want         error
	}{
		{"empty", nil, nil, condaNoCandidate},
		{"same", []condaPackage{pkg("conda", "25.5.1")}, nil, condaNoCandidate},
		{"earlier", []condaPackage{pkg("conda", "24.11.1")}, nil, condaBaseChange},
		{"remove", []condaPackage{pkg("conda", "26.3.0")}, []condaPackage{pkg("jsonpatch", "1.32")}, condaBaseChange},
		{"downgrade", []condaPackage{pkg("conda", "26.3.0"), pkg("mamba", "2.2.0")}, []condaPackage{pkg("mamba", "2.10.0")}, condaBaseChange},
		{"python_minor", []condaPackage{pkg("conda", "26.3.0"), pkg("python", "3.14.2")}, []condaPackage{pkg("python", "3.13.7")}, condaBaseChange},
		{"python_patch", []condaPackage{pkg("conda", "26.3.0"), pkg("python", "3.13.11")}, []condaPackage{pkg("python", "3.13.7")}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := condaPlan{Success: true}
			plan.Actions.Link, plan.Actions.Unlink = tc.link, tc.unlink
			if _, err := plan.candidate("conda", "25.5.1"); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCondaCompanionSelection(t *testing.T) {
	h := testHome(t)
	c := Defaults()
	c.Conda.Prefix = filepath.Join(h, "anaconda3")
	for _, path := range []string{
		"anaconda3/bin/conda", "miniconda3/bin/mamba",
		"anaconda3/conda-meta/conda-libmamba-solver-24.11.1-py_0.json",
		"anaconda3/conda-meta/libmambapy-1.5.9-py311_0.json",
		"anaconda3/conda-meta/libmambapy-other-1.0-py_0.json",
		"anaconda3/conda-meta/python-3.11.2-py_0.json",
		"anaconda3/conda-meta/python-dateutil-2.9.0-py_0.json",
	} {
		if err := WriteAtomic(filepath.Join(h, path), []byte("fixture"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if path, managed := componentTool(c, "mamba"); managed || path != "" {
		t.Fatalf("adopted another prefix: %s", path)
	}
	conda, _ := componentTool(c, "conda")
	got, err := condaBaseSpecs(conda)
	if err != nil || strings.Join(got, " ") != "conda-libmamba-solver>=24.11.1 libmambapy>=1.5.9 python>=3.11.2,<3.12" {
		t.Fatal(got, err)
	}
	t.Setenv("ENVPILOT_UPDATE_ORIGIN", "automatic")
	c.Updates.AutoApply, c.Updates.Timezone = true, "UTC"
	now := time.Date(2026, 12, 20, 3, 45, 0, 0, time.UTC)
	if condaPeerPolicy(c, "mamba", now) != "due" || condaPeerPolicy(c, "mamba", now.Add(2*time.Hour)) != "outside_window" {
		t.Fatal("automatic joint upgrades must respect both maintenance windows")
	}
	c.SourcePath = filepath.Join(h, "config.yaml")
	peer := UpdateResult{Component: "mamba", LastAttempt: now.Add(-time.Hour), Status: "current"}
	if err := writeMaintenanceState(c.SourcePath, UpdateState{Results: []UpdateResult{peer}}); err != nil {
		t.Fatal(err)
	}
	if condaPeerPolicy(c, "mamba", now) != "not_due" {
		t.Fatal("a recent successful check must keep the companion pinned")
	}
	no := false
	c.Updates.Policies["mamba"] = ComponentPolicy{AutoApply: &no}
	if condaPeerPolicy(c, "mamba", now) != "check_only" {
		t.Fatal("check-only companion selected for automatic upgrade")
	}
}

func TestCondaDetectsBrokenPluginAndSlowSolve(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix launcher")
	}
	base := testHome(t)
	conda := filepath.Join(base, "bin", "conda")
	if err := WriteAtomic(filepath.Join(base, "conda-meta", "conda-libmamba-solver-25.4.0-py_0.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	launcher := `#!/bin/sh
if [ "$1" = info ]; then
    printf '{"conda_version":"26.3.0","solver":{"user_agent":"solver/libmamba conda-libmamba-solver/%s libmambapy/2.0.5"}}\n' "$PLUGIN"
else
    exec sleep 2
fi
`
	if err := WriteAtomic(conda, []byte(launcher), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PLUGIN", "24.11.1")
	if err := checkCondaPlugins(conda, "", "26.3.0"); !errors.Is(err, condaPlugin) {
		t.Fatal("ignored mismatching installed solver metadata", err)
	}
	t.Setenv("PLUGIN", "25.4.0")
	if err := checkCondaPlugins(conda, "", "26.3.0"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, d, err := condaSolve(ctx, conda, "", nil, "preview"); !errors.Is(err, condaTimeout) || d.Reason != "timeout" || d.TimeoutMS <= 0 || d.ExitCode != nil {
		t.Fatal("timed-out solve returned", err, d)
	}
}

func TestCondaSolveProcessObservations(t *testing.T) {
	base := testHome(t)
	conda := filepath.Join(base, "bin", "conda")
	if _, d, err := condaSolve(context.Background(), conda, "", nil, "preview"); !errors.Is(err, condaInvalidPlan) || d.Reason != "start" || d.ExitCode != nil {
		t.Fatal("failed launch was reported as a child exit", err, d)
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return
	}
	for _, tc := range []struct {
		command, reason string
		signal          int
	}{
		{"kill -TERM $$", "signal", 15},
		{"echo '{\"success\":true}'; exit 17", "exit", 0},
		{"echo '{\"success\":false,\"error\":\"private-value\"}'", "missing_success", 0},
		{"echo '{\"exception_name\":\"UnsatisfiableError\",\"actions\":7}'", "invalid_json", 0},
	} {
		if err := WriteAtomic(conda, []byte("#!/bin/sh\n"+tc.command+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		_, d, err := condaSolve(context.Background(), conda, "", nil, "preview")
		if !errors.Is(err, condaInvalidPlan) || d.Reason != tc.reason || d.Signal != tc.signal || (d.ExitCode == nil) != (tc.signal != 0) {
			t.Fatal(err, d)
		}
		data, err := json.Marshal(d)
		if err != nil || strings.Contains(string(data), "private-value") {
			t.Fatal("untrusted output in diagnostics", err)
		}
	}
}

func TestCondaPluginGuardRequiresMetadataForAutomaticWrites(t *testing.T) {
	conda := filepath.Join(testHome(t), "bin", "conda")
	var ds []CondaDiagnostic
	t.Setenv("ENVPILOT_UPDATE_ORIGIN", "automatic")
	err := transactionPlugins(conda, "", "25.7.0", "plugins", &ds)
	if !errors.Is(err, condaVerifyFailed) || len(ds) != 1 || ds[0].Reason != "no_metadata" {
		t.Fatal("unverified automatic write permitted", ds, err)
	}
	t.Setenv("ENVPILOT_UPDATE_ORIGIN", "manual")
	err = transactionPlugins(conda, "", "25.7.0", "plugins", &ds)
	if err != nil || len(ds) != 2 || ds[1].Reason != "skipped_manual" {
		t.Fatal("manual launcher check incorrectly treated as verified", ds, err)
	}
}
