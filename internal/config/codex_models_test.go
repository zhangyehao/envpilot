package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func modelFixture(t *testing.T) Config {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("ENVPILOT_CONFIG_DIR", dir)
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("EP_GATEWAY_KEY", "")
	c := Defaults()
	c.Codex.Home = dir
	c.Secrets.File = filepath.Join(dir, "api.env")
	c.SourcePath = filepath.Join(dir, "config.yaml")
	return c
}

func writeModelFixture(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestModelOpenAIAuthWithDefaultProfileAndProtectedKeys(t *testing.T) {
	c := modelFixture(t)
	observed := make(chan string, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		observed <- r.Header.Get("Authorization")
		fmt.Fprint(w, `{"data":[{"id":"from-provider"}]}`)
	}))
	defer srv.Close()
	c.Codex.BaseURL = srv.URL + "/v1"
	writeModelFixture(t, filepath.Join(c.Codex.Home, "config.toml"), fmt.Sprintf(`profile = "work"
model_provider = "other"
[profiles.work]
model_provider = "selected"
[model_providers.other]
base_url = "https://other.invalid/v1"
[model_providers.selected]
base_url = %q
requires_openai_auth = true
`, srv.URL+"/v1"))
	sel, p, status := readProvider(c)
	if status != "" || sel.Name != "selected" || p.Base != srv.URL+"/v1" || !p.RequiresOpenAIAuth {
		t.Fatal(status, sel.Name)
	}
	check := func(expected string) {
		t.Helper()
		if got := providerModels(c, p); got.Status != "ok" || <-observed != "Bearer "+expected {
			t.Fatalf("unexpected credential or lookup status: %s", got.Status)
		}
	}
	writeModelFixture(t, filepath.Join(c.Codex.Home, "auth.json"), "\xef\xbb\xbf"+`{"auth_mode":"apikey","OPENAI_API_KEY":"auth-fixture"}`)
	check("auth-fixture")
	writeModelFixture(t, c.Secrets.File, "export OPENAI_API_KEY='file-fixture'\nEP_GATEWAY_KEY=provider-fixture\n")
	check("file-fixture")
	t.Setenv("OPENAI_API_KEY", "process-fixture")
	check("process-fixture")
	c.Codex.APIKey = Reference{Env: "EP_GATEWAY_KEY"}
	check("provider-fixture")
	c.Codex.APIKey = Reference{File: filepath.Join(c.Codex.Home, "selected-key")}
	writeModelFixture(t, c.Codex.APIKey.File, "key-reference-fixture\n")
	check("key-reference-fixture")
	p.Key = "EP_GATEWAY_KEY"
	check("provider-fixture")
}

func TestModelAuthRequiresExplicitEndpointAndProviderOptIn(t *testing.T) {
	c := modelFixture(t)
	writeModelFixture(t, filepath.Join(c.Codex.Home, "auth.json"), `{"OPENAI_API_KEY":"fixture-api"}`)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("Authorization") != "Bearer fixture-api" {
			t.Error("missing API key")
		}
		fmt.Fprint(w, `{"data":[{"id":"test"}]}`)
	}))
	defer server.Close()
	endpoint := server.URL + "/v1"
	for _, tc := range []struct {
		base           string
		optIn          bool
		explicit, want string
	}{
		{"", true, "", ""}, {endpoint + "/other", true, "", ""}, {endpoint, false, "", ""},
		{endpoint, true, "OTHER_KEY", "OTHER_KEY"}, {endpoint, true, "", "OPENAI_API_KEY"},
	} {
		c.Codex.BaseURL = tc.base
		data := fmt.Sprintf("model_provider='custom'\n[model_providers.custom]\nbase_url=%q\nrequires_openai_auth=%t\nenv_key=%q\n", endpoint, tc.optIn, tc.explicit)
		writeModelFixture(t, filepath.Join(c.Codex.Home, "config.toml"), data)
		_, p, status := readProvider(c)
		if status != "" || p.Key != tc.want {
			t.Fatalf("provider selection %q, %q", p.Key, status)
		}
		if tc.optIn && tc.want == "" && providerModels(c, p).Status != "provider_auth_endpoint_mismatch" {
			t.Fatal("unverified endpoint not rejected")
		}
		if tc.want == "OPENAI_API_KEY" && providerModels(c, p).Status != "ok" {
			t.Fatal("could not use the dedicated API key")
		}
	}
	if requests != 1 {
		t.Fatalf("unexpected requests: %d", requests)
	}
}

func TestModelAuthRejectsImplicitAndSessionCredentials(t *testing.T) {
	c := modelFixture(t)
	path := filepath.Join(c.Codex.Home, "auth.json")
	writeModelFixture(t, path, `{"auth_mode":"chatgpt","tokens":{"access_token":"session-fixture","refresh_token":"refresh-fixture"}}`)
	_, builtin, _ := readProvider(c)
	if got := providerModels(c, builtin); got.Status != "chatgpt_session_only" {
		t.Fatal(got.Status)
	}
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("Authorization") != "" {
			t.Error("anonymous provider received credentials")
		}
		fmt.Fprint(w, `{"data":[]}`)
	}))
	defer srv.Close()
	p := modelProvider{Base: srv.URL, Key: "OPENAI_API_KEY", RequiresOpenAIAuth: true}
	if got := providerModels(c, p); got.Status != "credential_unavailable" {
		t.Fatal(got.Status)
	}
	writeModelFixture(t, path, `{"OPENAI_API_KEY":"unrelated-key"}`)
	t.Setenv("OPENAI_API_KEY", "unrelated-shell-key")
	p.Key = "EP_GATEWAY_KEY"
	if got := providerModels(c, p); got.Status != "credential_unavailable" {
		t.Fatal(got.Status)
	}
	p.Key = ""
	p.RequiresOpenAIAuth = false
	if got := providerModels(c, p); got.Status != "ok" || hits != 1 {
		t.Fatal(got.Status, hits)
	}
	c.Codex.APIKey = Reference{File: filepath.Join(c.Codex.Home, "missing-key")}
	p.RequiresOpenAIAuth = true
	p.Key = "OPENAI_API_KEY"
	if got := providerModels(c, p); got.Status != "credential_unavailable" || hits != 1 {
		t.Fatal(got.Status, hits)
	}
	if runtime.GOOS != "windows" {
		t.Setenv("OPENAI_API_KEY", "")
		c.Codex.APIKey = Reference{}
		if err := os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
		if got := providerModels(c, p); got.Status != "credential_unreadable" || hits != 1 {
			t.Fatal(got.Status, hits)
		}
	}
}

func TestModelProviderBearerUsesSelectedProfileAndKeepsSecretsOutOfCache(t *testing.T) {
	c := modelFixture(t)
	t.Setenv("OPENAI_API_KEY", "ambient-fixture")
	writeModelFixture(t, filepath.Join(c.Codex.Home, "auth.json"), `{"auth_mode":"chatgpt","tokens":{"access_token":"session-fixture"}}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer selected-fixture" {
			t.Error("unexpected provider request")
		}
		fmt.Fprint(w, `{"data":[{"id":"provider-model"}]}`)
	}))
	defer srv.Close()
	c.Codex.BaseURL = srv.URL + "/v1"
	path := filepath.Join(c.Codex.Home, "config.toml")
	config := fmt.Sprintf(`profile = "work"
model_provider = "other"
[profiles.work]
model_provider = "selected"
[model_providers.other]
experimental_bearer_token = "other-fixture"
[model_providers.selected]
base_url = %q
requires_openai_auth = true
`, c.Codex.BaseURL)
	writeModelFixture(t, path, config+"experimental_bearer_token = 'selected-fixture'\n")
	refresh := func() error {
		return CodexModelsCommand(c, filepath.Join(c.Codex.Home, "missing-cli"), []string{"refresh"}, "json")
	}
	if err := refresh(); err != nil {
		t.Fatal(err)
	}
	cache := modelCachePath(c)
	state, err := loadModelState(cache)
	if err != nil || state.Provider.Status != "ok" || state.Provider.LastSuccess == "" || len(state.Provider.Models) != 1 {
		t.Fatal("provider catalog was not refreshed")
	}
	if data, err := os.ReadFile(cache); err != nil || strings.Contains(string(data), "-fixture") {
		t.Fatal("could not verify secret-free cache")
	}
	// An anonymous check of the same provider must not inherit private results.
	writeModelFixture(t, path, strings.Replace(config, "requires_openai_auth = true", "", 1))
	c.Install.Mode = "offline"
	if err := refresh(); err != nil {
		t.Fatal(err)
	}
	anon, err := loadModelState(cache)
	if err != nil || anon.ProviderKey == state.ProviderKey || anon.Provider.LastSuccess != "" || len(anon.Provider.Models) != 0 {
		t.Fatal("anonymous cache inherited private models")
	}
}

func TestModelProviderBearerGuardsAndExplicitKeyPriority(t *testing.T) {
	c := modelFixture(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("rejected credential made a network request")
	}))
	defer srv.Close()
	path := filepath.Join(c.Codex.Home, "config.toml")
	writeModelFixture(t, path, fmt.Sprintf("model_provider='custom'\n[model_providers.custom]\nbase_url=%q\nexperimental_bearer_token='provider-fixture'\n", srv.URL))
	_, p, status := readProvider(c)
	if status != "" {
		t.Fatal(status)
	}
	for _, base := range []string{"", srv.URL + "/"} {
		c.Codex.BaseURL = base
		if got := providerModels(c, p); got.Status != "provider_auth_endpoint_mismatch" {
			t.Fatal(got.Status)
		}
	}
	c.Codex.BaseURL = srv.URL
	for _, mixed := range []modelProvider{{Base: srv.URL, Bearer: p.Bearer, Auth: map[string]any{}}, {Base: srv.URL, Bearer: p.Bearer, GatewayOAuth: map[string]any{}}} {
		if got := providerModels(c, mixed); got.Status != "provider_auth_unsupported" {
			t.Fatal(got.Status)
		}
	}
	p.Key = "EP_GATEWAY_KEY"
	if got := providerModels(c, p); got.Status != "credential_unavailable" {
		t.Fatal("missing explicit key fell back to the bearer")
	}
	t.Setenv(p.Key, "explicit-fixture")
	if key, status := modelAPIKey(c, p); status != "" || key != "explicit-fixture" {
		t.Fatal("explicit key lost priority")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
		if _, _, status := readProvider(c); status != "credential_unreadable" {
			t.Fatal("insecure provider config was accepted")
		}
	}
}

func TestModelAfterUpdateHonorsDisabledScheduledAndLimitedChecks(t *testing.T) {
	c := modelFixture(t)
	const token = "selected-private-fixture"
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("provider credential missing")
		}
		switch requests {
		case 1:
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(429)
		case 2:
			fmt.Fprint(w, `{"data":[{"id":"model-two"}]}`)
		default:
			fmt.Fprintf(w, `{"data":[{"id":"echo-%s"}]}`, token)
		}
	}))
	defer srv.Close()
	c.Codex.BaseURL = srv.URL
	writeModelFixture(t, filepath.Join(c.Codex.Home, "config.toml"), fmt.Sprintf(
		"model_provider='local'\n[model_providers.local]\nbase_url=%q\nexperimental_bearer_token=%q\n", srv.URL, token))
	run := func(action string) error {
		return CodexModelsCommand(c, filepath.Join(c.Codex.Home, "missing-cli"), []string{action}, "json")
	}
	t.Setenv("ENVPILOT_UPDATE_ORIGIN", "automatic")
	if err := run("after-update"); err != nil || requests != 0 {
		t.Fatal("an installer duplicated its scheduler's refresh", err)
	}
	t.Setenv("ENVPILOT_UPDATE_ORIGIN", "manual")
	c.Updates.Models.Enabled = false
	if err := run("after-update"); err != nil || requests != 0 {
		t.Fatal("implicit refresh ignored disabled checks", err)
	}
	if err := run("refresh"); !errors.Is(err, ErrModelRefresh) || requests != 1 {
		t.Fatal("explicit refresh should reach the local test server", err)
	}
	c.Updates.Models.Enabled = true
	if err := run("after-update"); !errors.Is(err, ErrModelRefresh) || requests != 1 {
		t.Fatal("rate-limited provider was retried during an update", err)
	}
	state, err := loadModelState(modelCachePath(c))
	if err != nil || state.Provider.Status != "http_429" || state.Provider.RetryAt == "" {
		t.Fatal("implicit refresh lost rate-limit evidence")
	}
	t.Setenv("ENVPILOT_UPDATE_ORIGIN", "automatic")
	if err := run("refresh"); !errors.Is(err, ErrModelRefresh) || requests != 1 {
		t.Fatal("scheduler ignored a manual check's rate limit", err)
	}
	t.Setenv("ENVPILOT_UPDATE_ORIGIN", "manual")
	if err := run("refresh"); err != nil || requests != 2 {
		t.Fatal("manual recovery failed", err)
	}
	if err := run("after-update"); !errors.Is(err, ErrModelRefresh) || requests != 3 {
		t.Fatal("provider echoing a credential must fail", err)
	}
	state, err = loadModelState(modelCachePath(c))
	if err != nil || state.Provider.Status != "invalid_model_id" || len(state.Provider.Models) != 1 || state.Provider.Models[0].ID != "model-two" {
		t.Fatal("last valid model list was lost")
	}
	if b, err := os.ReadFile(modelCachePath(c)); err != nil || strings.Contains(string(b), token) {
		t.Fatal("unsafe provider observation persisted")
	}
}

func TestScheduledModelFailureIsSpecificAndRecoverable(t *testing.T) {
	c := modelFixture(t)
	writeModelFixture(t, c.Secrets.File, "OPENAI_API_KEY=private-key\n")
	responses := []int{200, 401, 429, 200}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer private-key" {
			t.Error("expected the key from the protected file")
		}
		status := responses[0]
		responses = responses[1:]
		if status != 200 {
			w.Header().Set("Retry-After", "7200")
			http.Error(w, "private-message", status)
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"model-one"}]}`)
	}))
	defer srv.Close()
	c.Codex.BaseURL = srv.URL
	writeModelFixture(t, filepath.Join(c.Codex.Home, "config.toml"), fmt.Sprintf("model_provider='gateway'\n[model_providers.gateway]\nbase_url=%q\nrequires_openai_auth=true\n", srv.URL))
	refresh := func() error {
		return CodexModelsCommand(c, filepath.Join(c.Codex.Home, "unavailable-cli"), []string{"refresh"}, "json")
	}
	if err := refresh(); err != nil {
		t.Fatal(err)
	}
	old, err := loadModelState(modelCachePath(c))
	if err != nil || old.Provider.LastSuccess == "" {
		t.Fatal(err, old.Provider)
	}
	for _, expected := range []string{"E_CODEX_MODELS_HTTP_401", "E_CODEX_MODELS_HTTP_429"} {
		start := time.Now()
		if err := refresh(); !errors.Is(err, ErrModelRefresh) {
			t.Fatal(err)
		}
		code, retry := modelRefreshFailure(c, start)
		if code != expected || (strings.HasSuffix(code, "429") && retry.Before(start.Add(119*time.Minute))) {
			t.Fatal(code, retry)
		}
		state, err := loadModelState(modelCachePath(c))
		if err != nil || state.Provider.LastSuccess != old.Provider.LastSuccess || len(state.Provider.Models) != 1 || state.Provider.Models[0].ID != "model-one" {
			t.Fatal(err, state.Provider)
		}
		b, err := os.ReadFile(modelCachePath(c))
		if err != nil || strings.Contains(string(b), "private-") || strings.Contains(string(b), srv.URL) {
			t.Error("sensitive state persisted")
		}
		if code, _ := modelRefreshFailure(c, start.Add(time.Hour)); code != "E_UPDATE_REFRESH" {
			t.Fatal("stale failure leaked into a different attempt", code)
		}
	}
	if err := refresh(); err != nil {
		t.Fatal(err)
	}
	state, err := loadModelState(modelCachePath(c))
	if err != nil || state.failureCode() != "" || state.Provider.RetryAt != "" || state.Provider.Status != "ok" {
		t.Fatal(err, state.Provider)
	}
}

func TestProviderCompletesAdvertisedPagination(t *testing.T) {
	for _, tc := range []struct{ field, parameter string }{{"last_id", "after"}, {"next_cursor", "cursor"}} {
		t.Run(tc.field, func(t *testing.T) {
			const token = "next+with/slash&opaque"
			count := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count++
				if r.URL.Path != "/v1/models" {
					t.Error(r.URL.Path)
				}
				if count == 1 {
					fmt.Fprintf(w, `{"data":[{"id":"old"}],"has_more":true,"%s":%q}`, tc.field, token)
					return
				}
				if count != 2 || r.URL.Query().Get(tc.parameter) != token {
					t.Errorf("unexpected page %d", count)
				}
				fmt.Fprint(w, `{"data":[{"id":"new"},{"id":"old"}],"has_more":false}`)
			}))
			defer srv.Close()
			got := providerModels(Defaults(), modelProvider{Base: srv.URL + "/v1"})
			if count != 2 || got.Status != "ok" || len(got.Models) != 2 || got.Models[0].ID != "new" {
				t.Fatal(count, got)
			}
		})
	}
}

func TestProviderRejectsPartialOrRepeatingCursor(t *testing.T) {
	for _, tc := range []struct {
		body  string
		calls int
	}{
		{`{"data":[{"id":"one"}],"has_more":true}`, 1},
		{`{"data":[{"id":"one"}],"has_more":true,"last_id":"one"}`, 2},
	} {
		count := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			count++
			fmt.Fprint(w, tc.body)
		}))
		got := providerModels(Defaults(), modelProvider{Base: srv.URL})
		srv.Close()
		if got.Status != "incomplete_provider_catalog" || len(got.Models) != 0 || count != tc.calls {
			t.Fatal(got, count)
		}
	}
}

// A provider failure retains the last successful IDs and timestamp. A failed
// retry changes only checked_at and therefore must not generate a notification.
func TestCodexModelHistoryPreservesLastSuccess(t *testing.T) {
	old := mergeObservation(catalogObservation{}, catalogObservation{Status: "ok", Models: []modelEntry{{ID: "one", Hidden: true}}}, "yesterday")
	failed := mergeObservation(old, catalogObservation{Status: "http_503"}, "today")
	if failed.LastSuccess != "yesterday" || len(failed.Models) != 1 || !failed.Models[0].Hidden {
		t.Fatal(failed)
	}
	if equal := withoutTimes(modelState{Checked: "today", Provider: failed}); equal.Checked != "" || equal.Provider.LastSuccess != "" {
		t.Fatal(equal)
	}
}
func TestProviderModelsUsesSelectedKeyAndDoesNotFollowRedirect(t *testing.T) {
	c := Defaults()
	c.Codex.Home = t.TempDir()
	c.Secrets.File = ""
	c.Codex.APIKey = Reference{}
	t.Setenv("SELECTED_TEST_API_KEY", "secret-fixture")
	hits := 0
	redirected := false
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected = true }))
	defer redirect.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer secret-fixture" {
			t.Error("invalid path or missing selected credential")
		}
		if hits == 2 {
			http.Redirect(w, r, redirect.URL, http.StatusFound)
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"z-1"},{"id":"a-1"}]}`)
	}))
	defer server.Close()
	data := fmt.Sprintf("model_provider = 'example'\n[model_providers.example]\nbase_url = %q\nenv_key = 'SELECTED_TEST_API_KEY'\n", server.URL+"/v1")
	if err := os.WriteFile(filepath.Join(c.Codex.Home, "config.toml"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	_, provider, status := readProvider(c)
	if status != "" {
		t.Fatal(status)
	}
	got := providerModels(c, provider)
	if got.Status != "ok" || len(got.Models) != 2 || got.Models[0].ID != "a-1" {
		t.Fatal(got)
	}
	got = providerModels(c, provider)
	if redirected || got.Status != "http_302" {
		t.Fatal("redirect followed or hidden")
	}
	b, _ := json.Marshal(got)
	if strings.Contains(string(b), "secret-fixture") {
		t.Fatal("leaked credential")
	}
}
