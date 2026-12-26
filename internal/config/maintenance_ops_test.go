package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScheduledFailureIsVisibleThroughIdleAndRecovery(t *testing.T) {
	testHome(t)
	host, _ := os.Hostname()
	path := filepath.Join(Dir(), "config.yaml")
	root := t.TempDir()
	if err := WriteAtomic(path, []byte("updates:\n  envpilot: true\n  components: []\n  models: {enabled: false}\n  notify: true\n  alert_after_windows: 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := Load(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	tick := func() error { return UpdatesCommand(r.Config, root, path, "tick", "json", nil) }
	if tick() == nil {
		t.Fatal("missing VERSION must fail")
	}
	if err = tick(); err != nil {
		t.Fatal("idle wake", err)
	}
	readBeat := func() scheduledTrigger {
		b, e := os.ReadFile(updateStatePath(path) + ".trigger")
		if e != nil {
			t.Fatal(e)
		}
		var v scheduledTrigger
		if e = json.Unmarshal(b, &v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	beat := readBeat()
	if beat.Outcome != "idle" || beat.WorkOutcome != "E_UPDATE_FAILED" || len(beat.Notices) != 1 || beat.Notices[0].Status != "E_UPDATE_PROBE" {
		t.Fatal(beat)
	}
	if e := InvalidMaintenanceConfig(path, "tick", "json", "en"); !errors.Is(e, errUpdateConfigInvalid) {
		t.Fatal(e)
	}
	_ = InvalidMaintenanceConfig(path, "tick", "json", "en")
	beat = readBeat()
	if len(beat.Notices) != 2 || beat.ConfigInvalidSince.IsZero() || beat.WorkOutcome != "E_UPDATE_FAILED" {
		t.Fatal(beat)
	}
	if e := WriteAtomic(filepath.Join(root, "VERSION"), []byte("0.6.0"), 0600); e != nil {
		t.Fatal(e)
	}
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"tag_name":"v0.6.0"}`))}, nil
	})
	st, e := readUpdateState(path)
	if e != nil {
		t.Fatal(e)
	}
	st.Results[0].LastAttempt = time.Now().Add(-2 * time.Hour).UTC()
	if e = writeMaintenanceState(path, st); e != nil {
		t.Fatal(e)
	}
	if err = tick(); err != nil {
		t.Fatal(err)
	}
	beat = readBeat()
	if beat.Outcome != "ok" || beat.WorkOutcome != "ok" || !beat.ConfigInvalidSince.IsZero() || beat.ConfigRecovered.IsZero() || len(beat.Notices) != 4 {
		t.Fatal(host, beat)
	}
	st, _ = readUpdateState(path)
	if st.Results[0].ConsecutiveFailures != 0 || st.Results[0].LastRecovery.IsZero() {
		t.Fatal(st)
	}
	obs, e := readScheduledNetwork(path)
	if e != nil || obs["api.github.com"].Status != "ok" {
		t.Fatal(obs, e)
	}
}

func TestHistoryIgnoresBrokenEventAndFiltersScope(t *testing.T) {
	testHome(t)
	root := t.TempDir()
	a, b := Defaults(), Defaults()
	a.SourcePath = filepath.Join(root, "a.yaml")
	b.SourcePath = filepath.Join(root, "b.yaml")
	one, e := BeginUpdateHistory(a, root, "envpilot")
	if e != nil {
		t.Fatal(e)
	}
	two, e := BeginUpdateHistory(b, root, "envpilot")
	if e != nil {
		t.Fatal(e)
	}
	d := filepath.Join(Dir(), "updates", "history")
	if e = WriteAtomic(filepath.Join(d, "event-broken.json"), nil, 0600); e != nil {
		t.Fatal(e)
	}
	original := os.Stdout
	file, e := os.CreateTemp(t.TempDir(), "out")
	if e != nil {
		t.Fatal(e)
	}
	os.Stdout = file
	err := UpdateHistory(a, 30, "", "json", "current", "current")
	os.Stdout = original
	_ = file.Close()
	out, _ := os.ReadFile(file.Name())
	if err != nil || !bytes.Contains(out, []byte(one)) || bytes.Contains(out, []byte(two)) {
		t.Fatalf("%s %v", out, err)
	}
}

func TestGiteeMetadataFallbackReadsOnlyCanonicalRelease(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	for _, loc := range []string{"/zhangyehao0422/envpilot/releases/tag/v1.2.3", "https://another.invalid/zhangyehao0422/envpilot/releases/tag/v1.2.3", "/zhangyehao0422/envpilot/releases/tag/v1.2.3-rc1"} {
		count := 0
		http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
			count++
			res := &http.Response{Request: req, StatusCode: 403, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}
			if req.URL.Path == "/zhangyehao0422/envpilot/releases/latest" {
				res.StatusCode = 302
				res.Header.Set("Location", loc)
			}
			return res, nil
		})
		r, e := envpilotRelease("gitee")
		if count != 2 || (e == nil) != (loc == "/zhangyehao0422/envpilot/releases/tag/v1.2.3") {
			t.Fatal(count, r, e, loc)
		}
	}
}

func TestRetryAfterAndNetworkPolicy(t *testing.T) {
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	header := http.Header{"Retry-After": []string{"10800"}}
	e := responseError(&http.Response{StatusCode: 429, Header: header}, "api.github.com", now)
	r := UpdateResult{LastAttempt: now, Status: "failed", RetryAt: e.RetryAt}
	if !dueAt(r, Defaults().Updates, now).Equal(now.Add(3*time.Hour)) || e.Code != "E_UPDATE_HTTP_429" {
		t.Fatal(r, e)
	}
	t.Setenv("HTTPS_PROXY", "http://original.invalid:42")
	c := Defaults()
	c.Updates.Network = "proxy"
	c.Mihomo.ProxyPort = 54321
	restore := maintenanceRoute(c)
	if os.Getenv("HTTPS_PROXY") != "http://127.0.0.1:54321" {
		t.Fatal("proxy not selected")
	}
	restore()
	c.Updates.Network = "direct"
	restore = maintenanceRoute(c)
	if os.Getenv("HTTPS_PROXY") != "" {
		t.Fatal("proxy inherited in direct mode")
	}
	restore()
	if os.Getenv("HTTPS_PROXY") != "http://original.invalid:42" {
		t.Fatal("proxy not restored")
	}
}

func TestLegacyBundleConfigHandoffWaitsForOldHistory(t *testing.T) {
	testHome(t)
	home, _ := os.UserHomeDir()
	t.Setenv("ENVPILOT_CONFIG_DIR", filepath.Join(home, "custom config dir"))
	old := t.TempDir()
	target := filepath.Join(home, ".local", "share", "envpilot", "releases", "0.7.0-test")
	original := []byte("# keep\nupdates:\n  interval_days: 7\n  notify: false\n")
	path := filepath.Join(Dir(), "config.yaml")
	for k, value := range map[string][]byte{path: original, commandRegistryPath(): []byte(old), filepath.Join(old, "VERSION"): []byte("0.6.0"), filepath.Join(target, "VERSION"): []byte("0.7.0")} {
		if err := WriteAtomic(k, value, 0600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := Load(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ENVPILOT_UPDATE_LOCK_HELD", "1")
	t.Setenv("EP_CONFIG_APPLY", "1")
	if err = MigrateShellConfig(r, target, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err = WriteAtomic(commandRegistryPath(), []byte(target), 0600); err != nil {
		t.Fatal(err)
	}
	if err = CompleteConfigHandoff(r, target); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ENVPILOT_UPDATE_LOCK_HELD", "")
	if err = WithUpdateLock(func() error { return CompleteConfigHandoff(r, target) }); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !bytes.Equal(b, original) {
		t.Fatal("old history writer received the new schema")
	}
	if err = CompleteConfigHandoff(r, target); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(path)
	for _, want := range []string{"# keep", "interval_days: 7", "notify: false", "network: inherit", "alert_after_windows: 3"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Fatalf("missing %s", want)
		}
	}
	if _, err := os.Stat(updateStatePath(path) + ".migration"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
