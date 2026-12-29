package config

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

var ErrModelRefresh = errors.New("E_CODEX_MODEL_REFRESH")
var catalogVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][A-Za-z0-9.-]+)?$`)
var modelID = regexp.MustCompile(`^[[:alnum:]][[:alnum:]_.:/@+-]{0,255}$`)
var modelHTTPStatus = regexp.MustCompile(`^http_[1-5][0-9]{2}$`)

const openAIEndpoint = "https://api.openai.com/v1"

type modelEntry struct {
	ID     string `json:"id"`
	Hidden bool   `json:"hidden,omitempty"`
}
type catalogObservation struct {
	Status      string       `json:"status"`
	Version     string       `json:"version,omitempty"`
	Models      []modelEntry `json:"models,omitempty"`
	LastSuccess string       `json:"last_success,omitempty"`
	RetryAt     string       `json:"retry_at,omitempty"`
}
type modelState struct {
	Checked         string             `json:"checked_at,omitempty"`
	ProviderID      string             `json:"provider_id,omitempty"`
	ProviderKey     string             `json:"provider_fingerprint,omitempty"`
	CatalogOverride bool               `json:"local_catalog_override"`
	Provider        catalogObservation `json:"provider"`
	Bundled         catalogObservation `json:"bundled"`
	Remote          catalogObservation `json:"remote"`
}

func PrintLastCodexStable(path string) error {
	state, err := readUpdateState(path)
	if err != nil {
		return err
	}
	for _, r := range state.Results {
		if r.Component == "codex" && stableVersion.MatchString(r.Latest) {
			fmt.Println(r.Latest)
			break
		}
	}
	return nil
}
func sortedModels(entries []modelEntry) ([]modelEntry, bool) {
	byID := map[string]modelEntry{}
	for _, e := range entries {
		if !modelID.MatchString(e.ID) {
			return nil, false
		}
		byID[e.ID] = e
	}
	out := make([]modelEntry, 0, len(byID))
	for _, e := range byID {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, true
}

type modelProvider struct {
	Base               string         `toml:"base_url"`
	Key                string         `toml:"env_key"`
	RequiresOpenAIAuth bool           `toml:"requires_openai_auth"`
	Bearer             string         `toml:"experimental_bearer_token"`
	GatewayOAuth       map[string]any `toml:"gateway_oauth"`
	Auth               map[string]any `toml:"auth"`
}
type providerProfile struct {
	Name     string `toml:"model_provider"`
	Override string `toml:"model_catalog_json"`
}
type providerSelection struct {
	Name       string                     `toml:"model_provider"`
	Profile    string                     `toml:"profile"`
	Profiles   map[string]providerProfile `toml:"profiles"`
	Providers  map[string]modelProvider   `toml:"model_providers"`
	OpenAIBase string                     `toml:"openai_base_url"`
	Override   string                     `toml:"model_catalog_json"`
}

func readProvider(c Config) (providerSelection, modelProvider, string) {
	var sel providerSelection
	file, st, err := openRegularFile(filepath.Join(Expand(c.Codex.Home), "config.toml"))
	if err == nil {
		defer file.Close()
		b, err := boundedRead(file, 2<<20)
		if err != nil || toml.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &sel) != nil {
			return providerSelection{}, modelProvider{}, "invalid_provider_config"
		}
	} else if !os.IsNotExist(err) {
		return sel, modelProvider{}, "invalid_provider_config"
	}
	if sel.Profile != "" {
		profile, ok := sel.Profiles[sel.Profile]
		if !ok {
			return providerSelection{}, modelProvider{}, "invalid_provider_config"
		}
		if profile.Name != "" {
			sel.Name = profile.Name
		}
		if profile.Override != "" {
			sel.Override = profile.Override
		}
	}
	if sel.Name == "" {
		sel.Name = "openai"
	}
	if !modelID.MatchString(sel.Name) {
		return providerSelection{}, modelProvider{}, "invalid_provider_config"
	}
	p, ok := sel.Providers[sel.Name]
	// Do not retain other profiles' credentials while reading the catalogs.
	sel.Providers = nil
	if !ok && sel.Name == "openai" {
		p.Base = sel.OpenAIBase
		if p.Base == "" {
			p.Base = os.Getenv("OPENAI_BASE_URL")
		}
		if p.Base == "" {
			p.Base = openAIEndpoint
		}
		p.RequiresOpenAIAuth = true
	}
	if p.Base == "" {
		return sel, p, "unknown_provider_endpoint"
	}
	if p.Key == "" && p.Bearer != "" {
		// Check the open file we actually parsed, not a second path lookup.
		if CheckSecretPermissions(file.Name(), st) != nil {
			return sel, p, "credential_unreadable"
		}
	}
	// Consent to use Codex auth is not blanket consent to forward an API
	// key to any URL. Third-party endpoints must match EnvPilot's selection.
	if p.RequiresOpenAIAuth && p.Key == "" && p.Bearer == "" && p.GatewayOAuth == nil && p.Auth == nil &&
		(p.Base == openAIEndpoint || p.Base == c.Codex.BaseURL) {
		p.Key = "OPENAI_API_KEY"
	}
	return sel, p, ""
}

// Only provider credentials and dedicated API keys belong on /models.
// Never forward a login session or invoke a credential helper.
func modelAPIKey(c Config, provider modelProvider) (string, string) {
	name := provider.Key
	if name == "" {
		if provider.GatewayOAuth != nil || provider.Auth != nil {
			return "", "provider_auth_unsupported"
		}
		if provider.Bearer != "" {
			if provider.Base == "" || provider.Base != c.Codex.BaseURL {
				return "", "provider_auth_endpoint_mismatch"
			}
			return provider.Bearer, ""
		}
		if !provider.RequiresOpenAIAuth {
			return "", ""
		}
		return "", "provider_auth_endpoint_mismatch"
	}
	if !variable.MatchString(name) {
		return "", "invalid_provider_config"
	}
	// Explicit references must not fall through to a different account's
	// ambient key. A provider-specific env_key has no dependency on other keys.
	if name == "OPENAI_API_KEY" {
		if c.Codex.APIKey.File != "" {
			key, err := ResolveReference(c.Codex.APIKey)
			if err != nil {
				return "", "credential_unreadable"
			}
			if key == "" {
				return "", "credential_unavailable"
			}
			return key, ""
		}
		if c.Codex.APIKey.Env != "" {
			name = c.Codex.APIKey.Env
		}
	}
	if key := os.Getenv(name); key != "" {
		return key, ""
	}
	env, err := ReadEnvironment(c.Secrets.File)
	if err != nil {
		return "", "credential_unreadable"
	}
	if key := env[name]; key != "" {
		return key, ""
	}
	if name != "OPENAI_API_KEY" {
		return "", "credential_unavailable"
	}
	path := filepath.Join(Expand(c.Codex.Home), "auth.json")
	b, err := readProtectedFile(path)
	if os.IsNotExist(err) {
		return "", "credential_unavailable"
	}
	if err != nil {
		return "", "credential_unreadable"
	}
	var auth struct {
		Key    string          `json:"OPENAI_API_KEY"`
		Mode   string          `json:"auth_mode"`
		Tokens json.RawMessage `json:"tokens"`
	}
	if json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &auth) != nil {
		return "", "credential_unreadable"
	}
	if auth.Mode == "chatgpt" || (auth.Key == "" && len(auth.Tokens) > 0 && string(auth.Tokens) != "null") {
		if provider.Base == openAIEndpoint && provider.RequiresOpenAIAuth {
			return "", "chatgpt_session_only"
		}
		return "", "credential_unavailable"
	}
	if auth.Key == "" || (auth.Mode != "" && auth.Mode != "apikey") {
		return "", "credential_unavailable"
	}
	return auth.Key, ""
}
func boundedRead(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("response size limit exceeded")
	}
	return b, err
}
func providerModels(c Config, provider modelProvider) catalogObservation {
	u, err := url.Parse(provider.Base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()))) {
		return catalogObservation{Status: "unsafe_provider_endpoint"}
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/models"
	req, err := http.NewRequest("GET", u.String(), nil)
	if err != nil {
		return catalogObservation{Status: "invalid_provider_config"}
	}
	key, status := modelAPIKey(c, provider)
	if status != "" {
		return catalogObservation{Status: status}
	}
	if key != "" {
		if strings.ContainsAny(key, " \r\n\t") {
			return catalogObservation{Status: "credential_unreadable"}
		}
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := maintenanceClient(12 * time.Second)
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req = req.WithContext(ctx)
	var entries []modelEntry
	remaining := int64(8 << 20)
	seen := map[string]bool{}
	for page := 0; page < 100; page++ {
		resp, err := client.Do(req)
		if err != nil {
			return catalogObservation{Status: "provider_unreachable"}
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			failure := catalogObservation{Status: fmt.Sprintf("http_%d", resp.StatusCode)}
			if retry := responseError(resp, "", time.Now()).RetryAt; !retry.IsZero() {
				failure.RetryAt = retry.Format(time.RFC3339)
			}
			return failure
		}
		b, err := boundedRead(resp.Body, remaining)
		resp.Body.Close()
		var result struct {
			Data       *[]modelEntry
			HasMore    *bool  `json:"has_more"`
			LastID     string `json:"last_id"`
			NextCursor string `json:"next_cursor"`
		}
		if err != nil || json.Unmarshal(b, &result) != nil || result.Data == nil {
			return catalogObservation{Status: "incomplete_provider_catalog"}
		}
		// A gateway can echo request credentials in an otherwise valid ID.
		// Reject that response before the observation reaches logs or cache.
		if key != "" {
			for _, entry := range *result.Data {
				if entry.ID == key || (len(key) >= 8 && strings.Contains(entry.ID, key)) {
					return catalogObservation{Status: "invalid_model_id"}
				}
			}
		}
		remaining -= int64(len(b))
		entries = append(entries, *result.Data...)
		more := result.NextCursor != ""
		if result.HasMore != nil {
			more = *result.HasMore
		}
		if !more {
			models, ok := sortedModels(entries)
			if !ok {
				return catalogObservation{Status: "invalid_model_id"}
			}
			return catalogObservation{Status: "ok", Models: models}
		}
		// Keep every request on the configured endpoint. Only consume a cursor
		// advertised by the provider; never follow a URL with provider credentials.
		param, cursor := "cursor", result.NextCursor
		if cursor == "" {
			param, cursor = "after", result.LastID
		}
		query := url.Values{param: []string{cursor}}.Encode()
		if cursor == "" || len(cursor) > 2048 || seen[query] {
			break
		}
		seen[query] = true
		req.URL.RawQuery = query
	}
	return catalogObservation{Status: "incomplete_provider_catalog"}
}

type limitedOutput struct {
	buffer bytes.Buffer
	limit  int
}

func (o *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > o.limit-o.buffer.Len() {
		return 0, fmt.Errorf("output size limit exceeded")
	}
	return o.buffer.Write(p)
}

// npm installs Windows command shims alongside node_modules. Launch the native
// vendor executable for a probe to preserve literal arguments and bounded execution.
func windowsNpmCodex(shim string) string {
	triple, arch := "x86_64-pc-windows-msvc", "x64"
	if runtime.GOARCH == "arm64" {
		triple, arch = "aarch64-pc-windows-msvc", "arm64"
	}
	org := filepath.Join(filepath.Dir(shim), "node_modules", "@openai")
	for _, pkg := range []string{filepath.Join(org, "codex-win32-"+arch), filepath.Join(org, "codex", "node_modules", "@openai", "codex-win32-"+arch), filepath.Join(org, "codex")} {
		for _, bin := range []string{"bin", "codex"} {
			candidate := filepath.Join(pkg, "vendor", triple, bin, "codex.exe")
			if st, e := os.Stat(candidate); e == nil && st.Mode().IsRegular() {
				return candidate
			}
		}
	}
	return ""
}
func bundledModels(c Config, binary string) catalogObservation {
	if binary == "" {
		suffix := ""
		if runtime.GOOS == "windows" {
			suffix = ".exe"
		}
		for _, name := range []string{"bin/codex", "codex"} {
			candidate := filepath.Join(Expand(c.Codex.Home), "packages/standalone/current", name+suffix)
			if st, e := os.Stat(candidate); e == nil && st.Mode().IsRegular() {
				binary = candidate
				break
			}
		}
		if binary == "" {
			binary, _ = exec.LookPath("codex")
			if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(binary), ".cmd") {
				binary = windowsNpmCodex(binary)
			}
		}
	}
	if binary == "" {
		return catalogObservation{Status: "cli_unavailable"}
	}
	// Use an empty Codex home for this read. This excludes configured catalog
	// files, authentication, plugins and user caches from the bundled result.
	temp, err := os.MkdirTemp("", "envpilot-bundled-")
	if err != nil {
		return catalogObservation{Status: "cli_probe_failed"}
	}
	defer os.RemoveAll(temp)
	run := func(args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.WaitDelay = time.Second
		cmd.Dir = temp
		cmd.Env = append(os.Environ(), "CODEX_HOME="+temp)
		out := limitedOutput{limit: 8 << 20}
		cmd.Stdout = &out
		err := cmd.Run()
		return out.buffer.Bytes(), err
	}
	b, err := run("debug", "models", "--bundled")
	if err != nil {
		help, e := run("debug", "models", "--help")
		if e != nil || !bytes.Contains(help, []byte("--bundled")) {
			return catalogObservation{Status: "cli_bundled_unsupported"}
		}
		return catalogObservation{Status: "cli_probe_failed"}
	}
	var result struct {
		Models *[]struct{ Slug, Visibility string }
	}
	if json.Unmarshal(b, &result) != nil || result.Models == nil {
		return catalogObservation{Status: "invalid_bundled_catalog"}
	}
	var entries []modelEntry
	for _, m := range *result.Models {
		entries = append(entries, modelEntry{m.Slug, m.Visibility == "hide"})
	}
	entries, ok := sortedModels(entries)
	if !ok {
		return catalogObservation{Status: "invalid_model_id"}
	}
	version := ""
	if v, e := run("--version"); e == nil {
		for _, line := range strings.Split(string(v), "\n") {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "codex-cli "); ok && catalogVersion.MatchString(rest) {
				version = rest
				break
			}
		}
	}
	return catalogObservation{Status: "ok", Models: entries, Version: version}
}
func remoteModels(home string) catalogObservation {
	socket := filepath.Join(home, "app-server-control", "app-server-control.sock")
	if _, err := os.Stat(socket); os.IsNotExist(err) {
		return catalogObservation{Status: "service_offline"}
	}
	rpc, err := openCodexRPC(socket, home, 15*time.Second)
	if err != nil {
		return catalogObservation{Status: "handshake_failed"}
	}
	defer rpc.conn.Close()
	version, err := ProbeVersion(rpc.hello)
	if err != nil || rpc.initialized() != nil {
		return catalogObservation{Status: "handshake_failed"}
	}
	var entries []modelEntry
	cursor := ""
	for page := 0; page < 100; page++ {
		var result struct {
			Data       *[]modelEntry
			NextCursor string
		}
		err = rpc.call("model/list", map[string]any{"includeHidden": true, "limit": 100, "cursor": optionalCursor(cursor)}, &result)
		if err != nil || result.Data == nil {
			break
		}
		entries = append(entries, (*result.Data)...)
		if result.NextCursor == "" {
			entries, ok := sortedModels(entries)
			if !ok {
				break
			}
			return catalogObservation{Status: "ok", Version: version, Models: entries}
		}
		if result.NextCursor == cursor {
			break
		}
		cursor = result.NextCursor
	}
	return catalogObservation{Status: "service_catalog_failed", Version: version}
}

func mergeObservation(old, next catalogObservation, now string) catalogObservation {
	if next.Status == "ok" {
		next.LastSuccess = now
		return next
	}
	next.LastSuccess = old.LastSuccess
	next.Models = old.Models
	if next.Version == "" {
		next.Version = old.Version
	}
	return next
}
func withoutTimes(s modelState) modelState {
	s.Checked = ""
	// Normalize empty catalogs after a JSON round trip (omitempty drops an empty slice).
	for _, o := range []*catalogObservation{&s.Provider, &s.Bundled, &s.Remote} {
		o.LastSuccess, o.RetryAt = "", ""
		if len(o.Models) == 0 {
			o.Models = nil
		}
	}
	return s
}
func modelCachePath(c Config) string {
	host, _ := os.Hostname()
	home, _ := filepath.Abs(Expand(c.Codex.Home))
	key := sha256.Sum256([]byte(host + "\x00" + home + "\x00" + c.SourcePath))
	return filepath.Join(Dir(), "models", fmt.Sprintf("%x.json", key[:12]))
}
func loadModelState(path string) (modelState, error) {
	var state modelState
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return state, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &state)
	}
	return state, err
}

func (s modelState) failureCode() string {
	switch status := s.Provider.Status; status {
	case "ok", "offline_mode", "chatgpt_session_only":
	case "credential_unavailable", "credential_unreadable", "provider_auth_unsupported", "provider_auth_endpoint_mismatch":
		return "E_CODEX_MODELS_CREDENTIAL"
	default:
		if modelHTTPStatus.MatchString(status) {
			return "E_CODEX_MODELS_" + strings.ToUpper(status)
		}
		return "E_CODEX_MODELS_PROVIDER"
	}
	if s.Remote.Status != "ok" && s.Remote.Status != "service_offline" {
		return "E_CODEX_MODELS_REMOTE"
	}
	if s.Bundled.Status != "ok" && s.Bundled.Status != "cli_bundled_unsupported" {
		return "E_CODEX_MODELS_BUNDLED"
	}
	return ""
}

// The child returns only an exit status. Use the observation it just wrote,
// never an earlier failure when the launcher or cache itself is unavailable.
func modelRefreshFailure(c Config, since time.Time) (string, time.Time) {
	state, err := loadModelState(modelCachePath(c))
	checked, parseErr := time.Parse(time.RFC3339, state.Checked)
	if err != nil || parseErr != nil || checked.Before(since) {
		return "E_UPDATE_REFRESH", time.Time{}
	}
	if code := state.failureCode(); code != "" {
		retryAt, _ := time.Parse(time.RFC3339, state.Provider.RetryAt)
		return code, retryAt
	}
	return "E_UPDATE_REFRESH", time.Time{}
}

func catalogStatus(lang, code string) string {
	if modelHTTPStatus.MatchString(code) {
		switch code {
		case "http_401":
			return Text(lang, "HTTP 401 — check the selected provider's API key and its availability to the scheduler", "HTTP 401，检查所选供应商的 API 密钥及定时任务能否读取该密钥")
		case "http_403":
			return Text(lang, "HTTP 403 — check the provider's access policy for /models", "HTTP 403，检查供应商对 /models 的访问限制")
		case "http_429":
			return Text(lang, "HTTP 429 — provider rate limit", "HTTP 429，供应商限流")
		}
		return "HTTP " + strings.TrimPrefix(code, "http_")
	}
	labels := map[string][2]string{
		"ok":                              {"ok", "成功"},
		"never_checked":                   {"never checked", "尚未检查"},
		"offline_mode":                    {"offline policy", "当前为离线模式"},
		"service_offline":                 {"service offline", "服务未启动"},
		"unknown_provider_endpoint":       {"provider endpoint unknown", "供应商地址未知"},
		"invalid_provider_config":         {"invalid provider config", "供应商配置无法读取"},
		"unsafe_provider_endpoint":        {"invalid or unsafe provider endpoint", "供应商地址格式或安全条件不符"},
		"provider_unreachable":            {"provider unreachable", "无法连接供应商"},
		"credential_unavailable":          {"API key unavailable; check env_key and the protected API key reference", "缺少 API 密钥，请检查 env_key 和受保护的密钥引用"},
		"credential_unreadable":           {"check API key file permissions and format", "请检查密钥文件的权限及格式"},
		"provider_auth_unsupported":       {"provide an API key via env_key to query /models", "查询 /models 需要通过 env_key 提供 API 密钥"},
		"provider_auth_endpoint_mismatch": {"check the provider URL; set env_key explicitly or match codex.base_url exactly", "请核实供应商地址，显式指定 env_key 或让 codex.base_url 与供应商地址完全一致"},
		"chatgpt_session_only":            {"ChatGPT login only; API-key lookup skipped", "仅使用 ChatGPT 登录，已跳过 API 密钥目录查询"},
		"incomplete_provider_catalog":     {"provider returned an incomplete list", "供应商目录不完整"},
		"invalid_model_id":                {"unexpected model ID format", "模型 ID 格式异常"},
		"cli_unavailable":                 {"CLI unavailable", "未找到 CLI"},
		"cli_bundled_unsupported":         {"CLI does not expose its bundled catalog", "此 CLI 未提供内置目录查询"},
		"invalid_bundled_catalog":         {"invalid bundled catalog", "内置目录格式异常"},
		"cli_probe_failed":                {"CLI probe failed", "CLI 探测失败"},
		"handshake_failed":                {"service handshake failed", "服务握手失败"},
		"service_catalog_failed":          {"model/list failed or incomplete", "model/list 失败或返回不完整"},
	}
	if label, ok := labels[code]; ok {
		return Text(lang, label[0], label[1])
	}
	return code
}
func printModelState(c Config, s modelState, format string) error {
	if format == "json" {
		return json.NewEncoder(os.Stdout).Encode(s)
	}
	fmt.Printf("%s %s\n", Text(c.Language, "Last checked:", "上次检查："), s.Checked)
	if s.CatalogOverride {
		fmt.Println(Text(c.Language, "Codex config selects a local model catalog.", "Codex 配置指定了本地模型目录。"))
	}
	for _, source := range []struct {
		Label string
		Obs   catalogObservation
	}{
		{Text(c.Language, "Provider", "供应商") + " (" + s.ProviderID + ")", s.Provider},
		{Text(c.Language, "Bundled CLI catalog", "CLI 内置目录"), s.Bundled},
		{Text(c.Language, "Control socket model/list", "控制 socket 的 model/list"), s.Remote},
	} {
		o := source.Obs
		status := o.Status
		if status == "" {
			status = "never_checked"
		}
		fmt.Printf("%s: %s", source.Label, catalogStatus(c.Language, status))
		if o.Version != "" {
			fmt.Printf("  v%s", o.Version)
		}
		if o.LastSuccess != "" {
			fmt.Printf("  %s %s", Text(c.Language, "last success", "上次成功"), o.LastSuccess)
		}
		if o.RetryAt != "" {
			fmt.Printf("  %s %s", Text(c.Language, "retry after", "最早重试时间"), o.RetryAt)
		}
		fmt.Println()
		if len(o.Models) > 0 {
			ids := make([]string, 0, len(o.Models))
			for _, m := range o.Models {
				label := m.ID
				if m.Hidden {
					label += Text(c.Language, " (hidden)", "（隐藏）")
				}
				ids = append(ids, label)
			}
			label := ""
			if status != "ok" {
				label = Text(c.Language, "Last successful list: ", "上次成功的列表：")
			}
			fmt.Println("  " + label + strings.Join(ids, ", "))
		}
	}
	return nil
}

// Persist only model identifiers, visibility, versions and timestamps. Explicit
// refresh and cron share a node-local identity and serialize concurrent writes.
func CodexModelsCommand(c Config, binary string, args []string, format string) error {
	afterUpdate := len(args) == 1 && args[0] == "after-update"
	if len(args) != 1 || (!afterUpdate && args[0] != "refresh" && args[0] != "status") || (format != "json" && format != "text") {
		return fmt.Errorf("usage: envpilot codex models status|refresh [--json]")
	}
	// Only the scheduler owns automatic refreshes. The installer's implicit
	// follow-up honors the preference, unlike an explicit user refresh.
	automatic := os.Getenv("ENVPILOT_UPDATE_ORIGIN") == "automatic"
	if afterUpdate && (!c.Updates.Models.Enabled || automatic) {
		return nil
	}
	path := modelCachePath(c)
	if args[0] == "status" {
		state, err := loadModelState(path)
		if err != nil {
			return err
		}
		if state.Checked == "" && format != "json" {
			fmt.Println(Text(c.Language, "No observation yet. Run envpilot codex models refresh.", "尚无检查记录，请运行 envpilot codex models refresh。"))
			return nil
		}
		return printModelState(c, state, format)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = lockUpdateFile(lock); err != nil {
		return fmt.Errorf("E_CODEX_MODELS_BUSY")
	}
	defer unlockUpdateFile(lock)
	old, err := loadModelState(path)
	if err != nil {
		return err
	}
	started := time.Now().UTC()
	now := started.Format(time.RFC3339Nano)
	sel, p, status := readProvider(c)
	identity := sel.Name + "\x00" + p.Base + "\x00" + p.Key
	// Separate credentials selected by method, never by hashing a secret.
	switch {
	case p.Key != "":
	case p.GatewayOAuth != nil || p.Auth != nil:
		identity += "\x00external-auth"
	case p.Bearer != "":
		identity += "\x00provider-bearer"
	case p.RequiresOpenAIAuth:
		identity += "\x00requires-openai-auth"
	}
	key := sha256.Sum256([]byte(identity))
	state := modelState{Checked: now, ProviderID: sel.Name, ProviderKey: fmt.Sprintf("%x", key[:12]), CatalogOverride: sel.Override != ""}
	prior := old.Provider
	if state.ProviderKey != old.ProviderKey {
		prior = catalogObservation{}
	}
	provider := catalogObservation{Status: status}
	retryAt, _ := time.Parse(time.RFC3339, prior.RetryAt)
	if (afterUpdate || automatic) && retryAt.After(started) {
		// Still observe the upgraded CLI and app-server. Do not reset the
		// provider's failure, its last success, or the server's retry limit.
		provider = prior
	} else if c.Install.Mode == "offline" {
		provider.Status = "offline_mode"
	} else if status == "" {
		provider = providerModels(c, p)
	}
	state.Provider = mergeObservation(prior, provider, now)
	state.Bundled = mergeObservation(old.Bundled, bundledModels(c, binary), now)
	state.Remote = mergeObservation(old.Remote, remoteModels(Expand(c.Codex.Home)), now)
	b, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	if err = WriteAtomic(path, b, 0600); err != nil {
		return err
	}
	if !reflect.DeepEqual(withoutTimes(state), withoutTimes(old)) {
		if err = printModelState(c, state, format); err != nil {
			return err
		}
	}
	if state.failureCode() != "" {
		return ErrModelRefresh
	}
	return nil
}
