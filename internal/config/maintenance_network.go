package config

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type upstreamError struct {
	Code    string
	Host    string
	RetryAt time.Time
}

func (e *upstreamError) Error() string { return e.Code }

func responseError(r *http.Response, host string, now time.Time) *upstreamError {
	e := &upstreamError{Code: fmt.Sprintf("E_UPDATE_HTTP_%d", r.StatusCode), Host: host}
	if r.StatusCode != 429 && r.StatusCode != 503 && r.StatusCode != 403 {
		return e
	}
	after := strings.TrimSpace(r.Header.Get("Retry-After"))
	if seconds, err := strconv.ParseUint(after, 10, 32); err == nil {
		e.RetryAt = now.Add(time.Duration(seconds) * time.Second).UTC()
	} else if date, err := http.ParseTime(after); err == nil {
		e.RetryAt = date.UTC()
	}
	if (r.StatusCode == 429 || r.Header.Get("X-RateLimit-Remaining") == "0") && e.RetryAt.IsZero() {
		if reset, err := strconv.ParseInt(r.Header.Get("X-RateLimit-Reset"), 10, 32); err == nil && reset > now.Unix() {
			e.RetryAt = time.Unix(reset, 0).UTC()
		}
	}
	return e
}

// The CLI applies this once per maintenance command. Children doing a source
// build or invoking a package manager must use the same route as the probes.
func maintenanceRoute(c Config) func() {
	mode := c.Updates.Network
	if mode != "direct" && mode != "proxy" {
		return func() {}
	}
	proxy := ""
	if mode == "proxy" {
		proxy = "http://127.0.0.1:" + strconv.Itoa(c.Mihomo.ProxyPort)
	}
	restore := []func(){}
	set := func(key, value string) {
		old, had := os.LookupEnv(key)
		restore = append(restore, func() {
			if had {
				_ = os.Setenv(key, old)
			} else {
				_ = os.Unsetenv(key)
			}
		})
		if value == "" {
			_ = os.Unsetenv(key)
		} else {
			_ = os.Setenv(key, value)
		}
	}
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY"} {
		v := proxy
		if key == "NO_PROXY" {
			v = "localhost,127.0.0.1,::1"
		}
		set(key, v)
		if runtime.GOOS != "windows" {
			set(strings.ToLower(key), v)
		}
	}
	set("ENVPILOT_MAINTENANCE_ROUTE", mode)
	return func() {
		for i := len(restore) - 1; i >= 0; i-- {
			restore[i]()
		}
	}
}

func maintenanceClient(timeout time.Duration) *http.Client {
	client := &http.Client{Timeout: timeout}
	mode := os.Getenv("ENVPILOT_MAINTENANCE_ROUTE")
	if mode != "direct" && mode != "proxy" {
		return client
	}
	// ProxyFromEnvironment caches the first lookup for the process. Use the
	// selected route explicitly, including when running preflight after other I/O.
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		t := base.Clone()
		t.Proxy = nil
		if mode == "proxy" {
			proxy, _ := url.Parse(os.Getenv("HTTPS_PROXY"))
			t.Proxy = func(r *http.Request) (*url.URL, error) {
				ip := net.ParseIP(r.URL.Hostname())
				if r.URL.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()) {
					return nil, nil
				}
				return proxy, nil
			}
		}
		t.DisableKeepAlives = true
		client.Transport = t
	}
	return client
}

func networkErrorCode(err error) string {
	var dns *net.DNSError
	var tlsErr *tls.CertificateVerificationError
	var netErr net.Error
	switch {
	case errors.As(err, &dns):
		return "E_UPDATE_DNS"
	case errors.As(err, &tlsErr):
		return "E_UPDATE_TLS"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "E_UPDATE_TIMEOUT"
	default:
		return "E_UPDATE_NETWORK"
	}
}

type sourceObservation struct {
	Source  string    `json:"source"`
	Checked time.Time `json:"checked_at"`
	Status  string    `json:"status"`
	Route   string    `json:"route"`
	RetryAt time.Time `json:"retry_at,omitempty"`
}

func readScheduledNetwork(path string) (map[string]sourceObservation, error) {
	state := map[string]sourceObservation{}
	b, err := os.ReadFile(updateStatePath(path) + ".network")
	if os.IsNotExist(err) {
		return state, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &state)
	}
	return state, err
}

// Keep observations made by the actual scheduler, independent of subsequent
// checks from a login session. No extra request is made for idle wake-ups.
func recordScheduledNetwork(c Config, path string, since time.Time, state UpdateState) error {
	var changes []sourceObservation
	for _, r := range state.Results {
		if r.LastAttempt.Before(since) {
			continue
		}
		source := r.FailedSource
		status := r.ErrorCode
		if source == "" {
			if r.LastUpstreamSuccess.Before(since) {
				continue
			}
			switch r.Component {
			case "codex":
				source = "registry.npmjs.org"
			case "envpilot":
				if c.Install.ReleaseSource == "gitee" {
					source = "gitee.com"
				} else {
					source = "api.github.com"
				}
			default:
				source = "api.github.com"
			}
			status = "ok"
		}
		changes = append(changes, sourceObservation{source, r.LastAttempt, status, c.Updates.Network, r.RetryAt})
	}
	if len(changes) == 0 {
		return nil
	}
	known, err := readScheduledNetwork(path)
	if err != nil {
		return err
	}
	for _, v := range changes {
		if !known[v.Source].Checked.After(v.Checked) {
			known[v.Source] = v
		}
	}
	b, err := json.Marshal(known)
	if err != nil {
		return err
	}
	file := updateStatePath(path) + ".network"
	return WriteAtomic(file, b, 0600)
}

func PrintMaintenanceNetwork(w io.Writer, c Config, jsonOutput bool) error {
	restore := maintenanceRoute(c)
	defer restore()
	endpoints := []struct{ name, url string }{
		{"github", "https://api.github.com/repos/zhangyehao/envpilot/releases/latest"},
		{"npm", "https://registry.npmjs.org/@openai/codex/latest"},
	}
	if c.Install.ReleaseSource == "gitee" {
		endpoints = append(endpoints, struct{ name, url string }{"gitee", "https://gitee.com/api/v5/repos/zhangyehao0422/envpilot/releases/latest"},
			struct{ name, url string }{"gitee_release", giteeRepository + "/releases/latest"})
	}
	rows := make([]HostCheck, len(endpoints))
	var group sync.WaitGroup
	for i, e := range endpoints {
		group.Add(1)
		go func() {
			defer group.Done()
			client := maintenanceClient(6 * time.Second)
			client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			// Match the method used by real checks; never download the response body.
			req, _ := http.NewRequest(http.MethodGet, e.url, nil)
			req.Header.Set("User-Agent", "envpilot-update-check")
			resp, err := client.Do(req)
			row := HostCheck{Name: e.name, Status: "ok", Detail: c.Updates.Network}
			if err != nil {
				row.Status = "failed"
				row.Detail += " " + networkErrorCode(err)
			} else {
				resp.Body.Close()
				row.Detail += fmt.Sprintf(" HTTP %d", resp.StatusCode)
				if resp.StatusCode != http.StatusOK && !(e.name == "gitee_release" && resp.StatusCode >= 300 && resp.StatusCode < 400) {
					row.Status = "failed"
					if at := responseError(resp, "", time.Now()).RetryAt; !at.IsZero() {
						row.Detail += " retry_at=" + at.Format(time.RFC3339)
					}
				}
			}
			rows[i] = row
		}()
	}
	group.Wait()
	if jsonOutput {
		if err := json.NewEncoder(w).Encode(rows); err != nil {
			return err
		}
	} else {
		for _, row := range rows {
			fmt.Fprintf(w, "%s [%s] %s\n", row.Name, row.Status, row.Detail)
		}
	}
	for _, row := range rows {
		if row.Status == "failed" {
			return fmt.Errorf("E_UPDATE_NETWORK_PREFLIGHT")
		}
	}
	return nil
}
