package config

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
