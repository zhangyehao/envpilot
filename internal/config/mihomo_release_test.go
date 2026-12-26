package config

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestMihomoAssetIsExactAndRequiresGitHubDigest(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	sum := strings.Repeat("ab", 32)
	for _, tc := range []struct {
		name, digest string
		valid        bool
	}{
		{"mihomo-linux-amd64-compatible-v1.19.36.gz", "sha256:" + sum, true},
		{"mihomo-linux-amd64-compatible-v1.19.36.gz", "", false},
		{"mihomo-linux-amd64-compatible-v1.19.36.gz", "sha256:not-a-hash", false},
		{"mihomo-linux-amd64-v3-v1.19.36.gz", "sha256:" + sum, false},
		{"mihomo-linux-amd64-compatible-v1.19.35.gz", "sha256:" + sum, false},
	} {
		http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host != "api.github.com" || req.Header.Get("Authorization") != "" {
				t.Fatal("unexpected request")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tag_name":"v1.19.36","assets":[{"name":"` + tc.name + `","digest":"` + tc.digest + `"}]}`))}, nil
		})
		got, err := MihomoRelease("linux", "amd64")
		if (err == nil) != tc.valid || tc.valid && got != "https://github.com/MetaCubeX/mihomo/releases/download/v1.19.36/"+tc.name+" "+sum {
			t.Fatal(tc, got, err)
		}
	}
}
