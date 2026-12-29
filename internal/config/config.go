// Package config is the single configuration boundary for both installers.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Reference struct {
	File string `yaml:"file" json:"file,omitempty"`
	Env  string `yaml:"env" json:"env,omitempty"`
}
type Install struct {
	Components    []string `yaml:"components" json:"components"`
	Mode          string   `yaml:"mode" json:"mode"`
	Prefix        string   `yaml:"prefix" json:"prefix"`
	ReleaseSource string   `yaml:"release_source" json:"release_source"`
}
type GitBuild struct {
	DependencyPrefix string `yaml:"dependency_prefix" json:"dependency_prefix"`
	ToolchainBin     string `yaml:"toolchain_bin" json:"toolchain_bin"`
	BuildJobs        int    `yaml:"build_jobs" json:"build_jobs"`
}
type Shell struct {
	PreferManaged   []string `yaml:"prefer_managed" json:"prefer_managed"`
	Enabled         bool     `yaml:"enabled" json:"enabled"`
	Conda           bool     `yaml:"conda" json:"conda"`
	Modules         []string `yaml:"modules" json:"modules"`
	AutoStartProxy  bool     `yaml:"auto_start_proxy" json:"auto_start_proxy"`
	AutoEnableProxy bool     `yaml:"auto_enable_proxy" json:"auto_enable_proxy"`
	LoadSecrets     bool     `yaml:"load_secrets" json:"load_secrets"`
	HistorySync     bool     `yaml:"history_sync" json:"history_sync"`
	LegacyAliases   bool     `yaml:"legacy_aliases" json:"legacy_aliases"`
	LegacyLocal     bool     `yaml:"legacy_local" json:"legacy_local"`
	Paths           []string `yaml:"paths" json:"paths"`
}
type Mihomo struct {
	ProxyPort           int       `yaml:"proxy_port" json:"proxy_port"`
	APIPort             int       `yaml:"api_port" json:"api_port"`
	SOCKS               bool      `yaml:"socks" json:"socks"`
	Subscription        Reference `yaml:"subscription" json:"subscription"`
	SubscriptionNetwork string    `yaml:"subscription_network" json:"subscription_network"`
	GroupOrder          []string  `yaml:"group_order" json:"group_order"`
}
type Conda struct {
	Distribution          string `yaml:"distribution" json:"distribution"`
	CondarcPolicy         string `yaml:"condarc_policy" json:"condarc_policy"`
	Prefix                string `yaml:"prefix" json:"prefix,omitempty"`
	ProbeMode             string `yaml:"probe_mode" json:"probe_mode"`
	FullProbeIntervalDays int    `yaml:"full_probe_interval_days" json:"full_probe_interval_days"`
}
type Codex struct {
	Remote                     bool      `yaml:"remote" json:"remote"`
	Home                       string    `yaml:"home" json:"home"`
	Runtime                    string    `yaml:"runtime" json:"runtime,omitempty"`
	ReadyTimeout               int       `yaml:"ready_timeout" json:"ready_timeout"`
	ModelContextWindow         int       `yaml:"model_context_window" json:"model_context_window"`
	ModelAutoCompactTokenLimit int       `yaml:"model_auto_compact_token_limit" json:"model_auto_compact_token_limit"`
	BaseURL                    string    `yaml:"base_url" json:"base_url,omitempty"`
	APIKey                     Reference `yaml:"api_key" json:"api_key"`
}
type Updates struct {
	Notify            bool                       `yaml:"notify" json:"notify"`
	AlertAfterWindows int                        `yaml:"alert_after_windows" json:"alert_after_windows"`
	Network           string                     `yaml:"network" json:"network"`
	MaintenanceHost   string                     `yaml:"maintenance_host" json:"maintenance_host"`
	Policies          map[string]ComponentPolicy `yaml:"policies" json:"policies"`
	Subscription      RefreshPolicy              `yaml:"subscription" json:"subscription"`
	Models            RefreshPolicy              `yaml:"models" json:"models"`
	Enabled           bool                       `yaml:"enabled" json:"enabled"`
	IntervalDays      int                        `yaml:"interval_days" json:"interval_days"`
	AutoApply         bool                       `yaml:"auto_apply" json:"auto_apply"`
	Components        []string                   `yaml:"components" json:"components"`
	Envpilot          bool                       `yaml:"envpilot" json:"envpilot"`
	WindowStart       string                     `yaml:"window_start" json:"window_start"`
	WindowEnd         string                     `yaml:"window_end" json:"window_end"`
	Timezone          string                     `yaml:"timezone" json:"timezone"`
}

// A nil override inherits the corresponding global setting, including false.
type ComponentPolicy struct {
	IntervalDays *int    `yaml:"interval_days" json:"interval_days"`
	AutoApply    *bool   `yaml:"auto_apply" json:"auto_apply"`
	WindowStart  *string `yaml:"window_start" json:"window_start"`
	WindowEnd    *string `yaml:"window_end" json:"window_end"`
}
type RefreshPolicy struct {
	Enabled      bool `yaml:"enabled" json:"enabled"`
	IntervalDays int  `yaml:"interval_days" json:"interval_days"`
}
type Config struct {
	SourcePath string            `yaml:"-" json:"-"`
	Version    int               `yaml:"version" json:"version"`
	Language   string            `yaml:"language" json:"language"`
	Install    Install           `yaml:"install" json:"install"`
	Git        GitBuild          `yaml:"git" json:"git"`
	Shell      Shell             `yaml:"shell" json:"shell"`
	Mihomo     Mihomo            `yaml:"mihomo" json:"mihomo"`
	Conda      Conda             `yaml:"conda" json:"conda"`
	Codex      Codex             `yaml:"codex" json:"codex"`
	Updates    Updates           `yaml:"updates" json:"updates"`
	Secrets    Reference         `yaml:"secrets" json:"secrets"`
	Env        map[string]string `yaml:"env" json:"env"`
}
type Resolved struct {
	Config  Config            `json:"config"`
	Sources map[string]string `json:"sources"`
	Path    string            `json:"path"`
}

var Names = []string{"mihomo", "git", "python", "conda", "mamba", "codex", "github", "tmux"}
var variable = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var sensitive = regexp.MustCompile(`(?i)key|token|secret|password|passwd|auth|subscription`)

var environmentFields = map[string]string{
	"ENVPILOT_GIT_DEPENDENCY_PREFIX": "git.dependency_prefix",
	"ENVPILOT_GIT_TOOLCHAIN_BIN":     "git.toolchain_bin",
	"ENVPILOT_GIT_BUILD_JOBS":        "git.build_jobs",
	"ENVPILOT_CONDA_CONDARC_POLICY":  "conda.condarc_policy",
	"ENVPILOT_LANG":                  "language", "ENVPILOT_MODE": "install.mode", "ENVPILOT_PREFIX": "install.prefix",
	"ENVPILOT_RELEASE_SOURCE": "install.release_source", "ENVPILOT_CONDA_DISTRIBUTION": "conda.distribution",
	"CODEX_HOME": "codex.home", "ENVPILOT_CODEX_RUNTIME_DIR": "codex.runtime",
	"ENVPILOT_CODEX_REMOTE_READY_TIMEOUT": "codex.ready_timeout", "ENVPILOT_CODEX_BASE_URL": "codex.base_url",
	"ENVPILOT_CODEX_SECRETS_FILE": "secrets.file", "MIHOMO_PROXY_PORT": "mihomo.proxy_port", "MIHOMO_API_PORT": "mihomo.api_port",
	"ENVPILOT_SUBSCRIPTION_NETWORK": "mihomo.subscription_network",
}

func externalEnvironment(name string) (string, bool) {
	value, exists := os.LookupEnv(name)
	if !exists || value == "" {
		return "", false
	}
	if managed, ok := os.LookupEnv("ENVPILOT_MANAGED_" + name); ok && managed == value {
		return "", false
	}
	if os.Getenv("ENVPILOT_PROFILE_ACTIVE") == "1" {
		legacy := map[string]string{"MIHOMO_PROXY_PORT": "ENVPILOT_LAST_MIHOMO_PROXY_PORT", "MIHOMO_API_PORT": "ENVPILOT_LAST_MIHOMO_API_PORT"}
		if marker := legacy[name]; marker != "" && os.Getenv(marker) == value {
			return "", false
		}
	}
	return value, true
}

func (r Resolved) Environment() map[string]string {
	values := r.Config.Environment()
	for key, field := range environmentFields {
		if value, ok := values[key]; ok && !strings.HasPrefix(r.Sources[field], "environment:") && r.Sources[field] != "argument" {
			values["ENVPILOT_MANAGED_"+key] = value
		}
	}
	return values
}

func Dir() string {
	if v := os.Getenv("ENVPILOT_CONFIG_DIR"); v != "" {
		return v
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".config", "envpilot")
}
func Expand(p string) string {
	if p == "" {
		return ""
	}
	h, _ := os.UserHomeDir()
	if p == "~" {
		return h
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(h, p[2:])
	}
	return filepath.Clean(p)
}
func Defaults() Config {
	policies := map[string]ComponentPolicy{"envpilot": {}}
	for _, name := range Names {
		policies[name] = ComponentPolicy{}
	}
	return Config{Version: 1, Language: "auto", Install: Install{Components: []string{}, Mode: "online", Prefix: "~/software", ReleaseSource: "github"}, Shell: Shell{Enabled: true, Modules: []string{}, Paths: []string{}}, Mihomo: Mihomo{ProxyPort: 42290, APIPort: 60290, SubscriptionNetwork: "auto", Subscription: Reference{File: "~/.config/mihomo/subscription.url"}, GroupOrder: []string{}}, Conda: Conda{Distribution: "miniconda", CondarcPolicy: "preserve", ProbeMode: "full", FullProbeIntervalDays: 7}, Codex: Codex{Home: "~/.codex", ReadyTimeout: 60, ModelContextWindow: 512000, ModelAutoCompactTokenLimit: 450000, APIKey: Reference{Env: "OPENAI_API_KEY"}}, Updates: Updates{Notify: true, AlertAfterWindows: 3, Network: "inherit", Enabled: true, IntervalDays: 3, Components: append([]string{}, Names...), Envpilot: true, WindowStart: "03:00", WindowEnd: "05:00", Timezone: "Local", Policies: policies, Models: RefreshPolicy{Enabled: true, IntervalDays: 3}, Subscription: RefreshPolicy{IntervalDays: 3}}, Secrets: Reference{File: "~/.config/secrets/api.env"}, Env: map[string]string{}}
}
func Load(path string, overrides map[string]string) (Resolved, error) {
	if path == "" {
		path = filepath.Join(Dir(), "config.yaml")
	}
	path = Expand(path)
	r := Resolved{Config: Defaults(), Sources: map[string]string{}, Path: path}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return r, err
	}
	if err == nil {
		if err := decodeStored(data, path, &r); err != nil {
			return r, err
		}
	}
	c := &r.Config
	c.SourcePath = path
	set := func(env, key string, target *string) {
		if v, ok := externalEnvironment(env); ok {
			*target = v
			r.Sources[key] = "environment:" + env
		}
		if v, ok := overrides[env]; ok {
			*target = v
			r.Sources[key] = "argument"
		}
	}
	set("ENVPILOT_LANG", "language", &c.Language)
	set("ENVPILOT_MODE", "install.mode", &c.Install.Mode)
	set("ENVPILOT_PREFIX", "install.prefix", &c.Install.Prefix)
	set("ENVPILOT_GIT_DEPENDENCY_PREFIX", "git.dependency_prefix", &c.Git.DependencyPrefix)
	set("ENVPILOT_GIT_TOOLCHAIN_BIN", "git.toolchain_bin", &c.Git.ToolchainBin)
	set("ENVPILOT_RELEASE_SOURCE", "install.release_source", &c.Install.ReleaseSource)
	set("ENVPILOT_UPDATE_NETWORK", "updates.network", &c.Updates.Network)
	set("ENVPILOT_SUBSCRIPTION_NETWORK", "mihomo.subscription_network", &c.Mihomo.SubscriptionNetwork)
	set("ENVPILOT_CONDA_DISTRIBUTION", "conda.distribution", &c.Conda.Distribution)
	set("ENVPILOT_CONDA_CONDARC_POLICY", "conda.condarc_policy", &c.Conda.CondarcPolicy)
	set("CODEX_HOME", "codex.home", &c.Codex.Home)
	set("ENVPILOT_CODEX_RUNTIME_DIR", "codex.runtime", &c.Codex.Runtime)
	set("ENVPILOT_CODEX_BASE_URL", "codex.base_url", &c.Codex.BaseURL)
	set("ENVPILOT_CODEX_SECRETS_FILE", "secrets.file", &c.Secrets.File)
	for _, entry := range []struct {
		env, key string
		dst      *int
	}{{"MIHOMO_PROXY_PORT", "mihomo.proxy_port", &c.Mihomo.ProxyPort}, {"MIHOMO_API_PORT", "mihomo.api_port", &c.Mihomo.APIPort}, {"ENVPILOT_CODEX_REMOTE_READY_TIMEOUT", "codex.ready_timeout", &c.Codex.ReadyTimeout}, {"ENVPILOT_GIT_BUILD_JOBS", "git.build_jobs", &c.Git.BuildJobs}} {
		v, ok := externalEnvironment(entry.env)
		if v == "" {
			ok = false
		}
		src := "environment:" + entry.env
		if o, present := overrides[entry.env]; present {
			v = o
			ok = true
			src = "argument"
		}
		if ok {
			n, e := strconv.Atoi(v)
			if e != nil {
				return r, fmt.Errorf("%s must be an integer", entry.key)
			}
			*entry.dst = n
			r.Sources[entry.key] = src
		}
	}
	return r, Validate(*c)
}
func decodeStored(data []byte, path string, r *Resolved) error {
	var node yaml.Node
	if err := yaml.Unmarshal(data, &node); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	sourceFields(&node, "", r.Sources)
	// References replace the default choice as a unit. Otherwise specifying
	// a file would accidentally retain the default env (and vice versa).
	for key, ref := range map[string]*Reference{"codex.api_key": &r.Config.Codex.APIKey, "mihomo.subscription": &r.Config.Mihomo.Subscription, "secrets": &r.Config.Secrets} {
		if _, present := r.Sources[key]; present {
			*ref = Reference{}
		}
	}
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err := d.Decode(&r.Config); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return fmt.Errorf("one YAML document is required")
	}
	return nil
}

func sourceFields(n *yaml.Node, prefix string, dst map[string]string) {
	if n.Kind == yaml.DocumentNode {
		for _, v := range n.Content {
			sourceFields(v, prefix, dst)
		}
	}
	if n.Kind == yaml.MappingNode {
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i].Value
			if prefix != "" {
				k = prefix + "." + k
			}
			dst[k] = "config"
			sourceFields(n.Content[i+1], k, dst)
		}
	}
}
func Validate(c Config) error {
	if c.Version != 1 {
		return fmt.Errorf("unsupported config version %d (expected 1)", c.Version)
	}
	if c.Language != "auto" && c.Language != "en" && c.Language != "zh-CN" {
		return fmt.Errorf("language: use auto, en or zh-CN")
	}
	if c.Install.Mode != "online" && c.Install.Mode != "offline" {
		return fmt.Errorf("install.mode: use online or offline")
	}
	if c.Install.ReleaseSource != "github" && c.Install.ReleaseSource != "gitee" {
		return fmt.Errorf("install.release_source: use github or gitee")
	}
	if c.Install.Prefix == "" {
		return fmt.Errorf("install.prefix is required")
	}
	for _, setting := range []struct{ key, path string }{
		{"git.dependency_prefix", c.Git.DependencyPrefix}, {"git.toolchain_bin", c.Git.ToolchainBin},
	} {
		if setting.path != "" && (strings.ContainsAny(setting.path, "\x00\r\n") ||
			(!filepath.IsAbs(Expand(setting.path)) && !strings.HasPrefix(setting.path, "/"))) {
			return fmt.Errorf("%s: use an absolute path or ~/path", setting.key)
		}
	}
	if c.Git.BuildJobs < 0 {
		return fmt.Errorf("git.build_jobs must be zero or a positive integer")
	}
	preferred := map[string]bool{}
	for _, name := range c.Shell.PreferManaged {
		if !containsComponent([]string{"git", "python"}, name) || preferred[name] {
			return fmt.Errorf("shell.prefer_managed: choose git and/or python without duplicates")
		}
		preferred[name] = true
	}
	seen := map[string]bool{}
	for _, v := range c.Install.Components {
		found := false
		for _, n := range Names {
			if n == v {
				found = true
			}
		}
		if !found || seen[v] {
			return fmt.Errorf("invalid or duplicate install.components entry: %s", v)
		}
		seen[v] = true
	}
	if c.Mihomo.ProxyPort < 1 || c.Mihomo.ProxyPort > 65535 || c.Mihomo.APIPort < 1 || c.Mihomo.APIPort > 65535 || c.Mihomo.ProxyPort == c.Mihomo.APIPort {
		return fmt.Errorf("mihomo ports must be distinct integers between 1 and 65535")
	}
	switch c.Mihomo.SubscriptionNetwork {
	case "auto", "direct", "proxy":
	default:
		return fmt.Errorf("mihomo.subscription_network: use auto, direct or proxy")
	}
	groupNames := map[string]bool{}
	for _, name := range c.Mihomo.GroupOrder {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("mihomo.group_order: entries must be nonblank group names")
		}
		if groupNames[name] {
			return fmt.Errorf("mihomo.group_order: duplicate group names are not allowed")
		}
		groupNames[name] = true
	}
	if c.Conda.Distribution != "miniconda" && c.Conda.Distribution != "anaconda" {
		return fmt.Errorf("conda.distribution: use miniconda or anaconda")
	}
	if c.Conda.CondarcPolicy != "preserve" && c.Conda.CondarcPolicy != "template" {
		return fmt.Errorf("conda.condarc_policy: use preserve or template")
	}
	if c.Conda.ProbeMode != "full" && c.Conda.ProbeMode != "light" {
		return fmt.Errorf("conda.probe_mode: use full or light")
	}
	if c.Conda.FullProbeIntervalDays < 1 || c.Conda.FullProbeIntervalDays > 365 {
		return fmt.Errorf("conda.full_probe_interval_days: expected 1-365")
	}
	if err := validateMaintenance(c.Updates); err != nil {
		return err
	}
	if c.Codex.ReadyTimeout < 1 || c.Codex.ReadyTimeout > 600 {
		return fmt.Errorf("codex.ready_timeout must be between 1 and 600")
	}
	if c.Codex.ModelContextWindow < 1 || c.Codex.ModelAutoCompactTokenLimit < 1 || c.Codex.ModelAutoCompactTokenLimit >= c.Codex.ModelContextWindow {
		return fmt.Errorf("codex.model_auto_compact_token_limit must be positive and below codex.model_context_window")
	}
	if c.Updates.IntervalDays < 1 || c.Updates.IntervalDays > 365 {
		return fmt.Errorf("updates.interval_days must be between 1 and 365")
	}
	if err := validateUpdateWindow(c.Updates); err != nil {
		return err
	}
	updateNames := map[string]bool{}
	for _, name := range c.Updates.Components {
		valid := false
		for _, known := range Names {
			if name == known {
				valid = true
			}
		}
		if !valid || updateNames[name] {
			return fmt.Errorf("invalid or duplicate updates.components entry: %s", name)
		}
		updateNames[name] = true
	}
	if c.Secrets.Env != "" {
		return fmt.Errorf("secrets supports file only; use codex.api_key.env or mihomo.subscription.env for individual values")
	}
	for _, r := range []Reference{c.Secrets, c.Codex.APIKey, c.Mihomo.Subscription} {
		if r.File != "" && r.Env != "" {
			return fmt.Errorf("a reference must choose file or env")
		}
		if r.Env != "" && !variable.MatchString(r.Env) {
			return fmt.Errorf("invalid environment variable reference")
		}
	}
	for k, v := range c.Env {
		if !variable.MatchString(k) {
			return fmt.Errorf("invalid env name %q", k)
		}
		if sensitive.MatchString(k) {
			return fmt.Errorf("env.%s: use a protected secret reference", k)
		}
		if strings.ContainsRune(v, 0) {
			return fmt.Errorf("env.%s contains NUL", k)
		}
	}
	return nil
}
func IsChinese(lang string) bool {
	if lang == "zh-CN" {
		return true
	}
	if lang != "auto" && lang != "" {
		return false
	}
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return strings.HasPrefix(strings.ToLower(v), "zh")
		}
	}
	return platformChinese()
}
func Text(lang, en, zh string) string {
	if IsChinese(lang) {
		return zh
	}
	return en
}
func flag(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
func (c Config) Environment() map[string]string {
	m := map[string]string{"ENVPILOT_CONFIG_FILE": c.SourcePath, "EP_MODE": c.Install.Mode, "EP_PREFIX": Expand(c.Install.Prefix), "EP_CONDA_DISTRIBUTION": c.Conda.Distribution, "ENVPILOT_LANG": c.Language, "ENVPILOT_COMPONENTS": strings.Join(c.Install.Components, " "), "ENVPILOT_RELEASE_SOURCE": c.Install.ReleaseSource, "ENVPILOT_SHELL_ENABLED": flag(c.Shell.Enabled), "BASHRC_INIT_CONDA": flag(c.Shell.Conda), "BASHRC_AUTO_LOAD_MODULES": flag(len(c.Shell.Modules) > 0), "BASHRC_AUTO_START_MIHOMO": flag(c.Shell.AutoStartProxy), "BASHRC_AUTO_ENABLE_PROXY": flag(c.Shell.AutoEnableProxy), "BASHRC_AUTO_LOAD_SECRETS": flag(c.Shell.LoadSecrets), "BASHRC_ENABLE_HISTORY_SYNC": flag(c.Shell.HistorySync), "ENVPILOT_LEGACY_ALIASES": flag(c.Shell.LegacyAliases), "ENVPILOT_LEGACY_LOCAL": flag(c.Shell.LegacyLocal), "MIHOMO_PROXY_PORT": strconv.Itoa(c.Mihomo.ProxyPort), "MIHOMO_API_PORT": strconv.Itoa(c.Mihomo.APIPort), "BASHRC_PROXY_ENABLE_SOCKS": flag(c.Mihomo.SOCKS), "BASHRC_CONDA_PRIMARY_PREFIX": Expand(c.Conda.Prefix), "BASHRC_SECRETS_FILE": Expand(c.Secrets.File), "CODEX_HOME": Expand(c.Codex.Home), "ENVPILOT_CODEX_RUNTIME_DIR": Expand(c.Codex.Runtime), "ENVPILOT_CODEX_REMOTE_READY_TIMEOUT": strconv.Itoa(c.Codex.ReadyTimeout), "ENVPILOT_CODEX_SECRETS_FILE": Expand(c.Secrets.File), "ENVPILOT_CODEX_ENABLED": flag(c.Codex.Remote), "ENVPILOT_SUBSCRIPTION_FILE": Expand(c.Mihomo.Subscription.File), "ENVPILOT_SUBSCRIPTION_ENV": c.Mihomo.Subscription.Env, "ENVPILOT_SUBSCRIPTION_NETWORK": c.Mihomo.SubscriptionNetwork, "ENVPILOT_API_KEY_ENV": c.Codex.APIKey.Env, "ENVPILOT_API_KEY_FILE": Expand(c.Codex.APIKey.File)}
	m["ENVPILOT_PREFER_MANAGED_TOOLS"] = strings.Join(c.Shell.PreferManaged, " ")
	m["ENVPILOT_GIT_DEPENDENCY_PREFIX"] = Expand(c.Git.DependencyPrefix)
	m["ENVPILOT_MODEL_CONTEXT_WINDOW"] = strconv.Itoa(c.Codex.ModelContextWindow)
	m["ENVPILOT_MODEL_AUTO_COMPACT_TOKEN_LIMIT"] = strconv.Itoa(c.Codex.ModelAutoCompactTokenLimit)
	m["ENVPILOT_GIT_TOOLCHAIN_BIN"] = Expand(c.Git.ToolchainBin)
	m["ENVPILOT_GIT_BUILD_JOBS"] = ""
	if c.Git.BuildJobs > 0 {
		m["ENVPILOT_GIT_BUILD_JOBS"] = strconv.Itoa(c.Git.BuildJobs)
	}
	m["ENVPILOT_CONDA_CONDARC_POLICY"] = c.Conda.CondarcPolicy
	if c.Codex.BaseURL != "" {
		m["EP_CODEX_BASE_URL"] = c.Codex.BaseURL
	}
	return m
}
func SortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
func SafeJSON(v any) ([]byte, error) { return json.MarshalIndent(v, "", "  ") }
func WriteAtomic(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".envpilot-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(mode); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func Encode(c Config) ([]byte, error) {
	var node yaml.Node
	if err := node.Encode(c); err != nil {
		return nil, err
	}
	// The shared Reference type also serves individual keys and subscriptions.
	// The global secrets block accepts only a file.
	if secrets := yamlField(&node, "secrets"); secrets != nil {
		for i := 0; i < len(secrets.Content); i += 2 {
			if secrets.Content[i].Value == "env" {
				secrets.Content = append(secrets.Content[:i], secrets.Content[i+2:]...)
				break
			}
		}
	}
	comments := map[string][2]string{
		"conda.condarc_policy":                 {"preserve keeps an existing .condarc; template previews changes, backs up and replaces it.", "preserve 保留已有 .condarc；template 预览差异后备份并采用模板。"},
		"updates.notify":                       {"Show each active alert once in an interactive shell, doctor, status or plan. Recovery clears it silently.", "在交互终端启动、doctor、updates status 或 plan 时提醒一次，恢复后自动解除。"},
		"updates.alert_after_windows":          {"Alert after this many failed maintenance windows per component (1-365). Retries in a single window count once.", "各组件连续失败多少个维护窗口后告警（1–365）。同一窗口内的多次重试只计一次。"},
		"updates.network":                      {"Maintenance connections: inherit the launcher environment, connect directly (direct), or use the configured local Mihomo (proxy).", "维护联网方式：inherit 沿用启动器环境；direct 直连；proxy 使用配置的本机 Mihomo。"},
		"updates.maintenance_host":             {"Host allowed to install shared tools or refresh subscriptions automatically; empty allows this node.", "允许自动更新共享安装和订阅的主机名；空值允许本节点。"},
		"updates.policies":                     {"Per-component overrides: null inherits updates.interval_days, auto_apply, window_start or window_end. Use true/false for auto_apply.", "各组件可独立覆盖天数、自动安装开关、窗口起止时间；null 继承全局设置，auto_apply 可填 true/false。"},
		"updates.subscription":                 {"Refresh the saved protected Mihomo subscription at the configured interval during Mihomo's window. Opt in explicitly.", "在 Mihomo 维护窗口内按指定天数刷新已保存的受保护订阅。enabled 为 true 时启用。"},
		"updates.models":                       {"Check Codex catalogs at this interval in days, including after failures. A later provider retry time takes precedence.", "按指定间隔天数检查已安装 Codex 的模型目录，失败后也按此间隔重试。供应商要求更晚时顺延。"},
		"version":                              {"Configuration format version; not the application version.", "配置格式版本，不是软件版本。"},
		"language":                             {"auto, en or zh-CN", "auto 自动选择、en 英文、zh-CN 简体中文。"},
		"install.components":                   {"Choose components: mihomo, git, python, conda, mamba, codex, github, tmux.", "选择安装组件：mihomo、git、python、conda、mamba、codex、github、tmux。"},
		"install.mode":                         {"Offline requires a platform package and matching component assets.", "offline 需要完整平台包和对应组件离线资源。"},
		"install.prefix":                       {"User-space installation directory.", "用户态软件安装目录。"},
		"git.dependency_prefix":                {"Optional Git build dependencies prefix, e.g. ~/anaconda3. Empty uses host discovery.", "Git 构建依赖的可选前缀，如 ~/anaconda3。留空时自动探测。"},
		"git.toolchain_bin":                    {"Optional directory of compiler/build commands, used for manual and scheduled Git builds.", "编译器、make 等命令所在的可选目录，手动和定时构建 Git 时使用。"},
		"git.build_jobs":                       {"Parallel Git build jobs. Zero selects the installer default.", "Git 编译并行数。0 使用安装器默认值。"},
		"install.release_source":               {"Where to download envpilot releases: github or gitee.", "envpilot 发布包来源：github 或 gitee。"},
		"shell":                                {"Opt in to environment changes; the original profile is preserved.", "按需启用环境变化；原 profile 内容保持不变。"},
		"shell.enabled":                        {"Install a short loader in the existing profile; true/false.", "是否在原 profile 中安装短加载块；true/false。"},
		"shell.conda":                          {"Initialize Conda in interactive shells, without activating base.", "在交互 Shell 中初始化 Conda，不自动激活 base。"},
		"shell.modules":                        {"Names passed to module load in interactive shells; [] disables it.", "交互 Shell 中传给 module load 的模块名；[] 表示不加载。"},
		"shell.auto_start_proxy":               {"Start configured Mihomo in interactive shells; false by default.", "交互 Shell 中自动启动已配置的 Mihomo，默认 false。"},
		"shell.auto_enable_proxy":              {"Export proxy variables only when the proxy port is listening.", "仅在代理端口就绪时导出代理环境变量。"},
		"shell.load_secrets":                   {"Load secrets.file in the shell; false limits secret exposure.", "是否向当前 Shell 加载 secrets.file；默认 false。"},
		"shell.history_sync":                   {"Synchronize interactive Bash history; false by default.", "是否同步交互 Bash 历史记录；默认 false。"},
		"shell.legacy_aliases":                 {"Add legacy shortcuts only when their names are unclaimed.", "只在名称未被占用时添加旧快捷命令。"},
		"shell.paths":                          {"Append paths without replacing existing command priority.", "追加路径，保留原命令优先级。"},
		"shell.prefer_managed":                 {"Choose [git, python] to prefer installed managed tools; activated Python environments stay first.", "填 [git, python] 让受管工具在普通 Shell 中优先；已激活的 Python 环境仍优先。"},
		"shell.legacy_local":                   {"Load the previous user-owned shell.local interactively.", "交互时加载已有的用户自定义 shell.local。"},
		"mihomo.subscription":                  {"Choose file or env. Keep the actual subscription URL out of this YAML.", "file 或 env 二选一，实际订阅地址不写入本 YAML。"},
		"mihomo.subscription_network":          {"auto tries direct access before proxy fallback; direct/proxy selects one route.", "auto 先直连，失败再尝试代理；direct/proxy 固定使用对应通路。"},
		"mihomo.group_order":                   {"Exact group names to show first in nodes/select; other groups stay alphabetical. Missing names are ignored; [] keeps the default order.", "nodes/select 中优先显示的策略组完整名称；其余组仍按名称排序。不存在的名称会被忽略；[] 保持默认顺序。"},
		"mihomo.proxy_port":                    {"HTTP/mixed proxy port, 1-65535; must differ from api_port.", "HTTP/混合代理端口，1–65535；必须与 api_port 不同。"},
		"mihomo.api_port":                      {"Local controller API port, 1-65535.", "本地控制 API 端口，1–65535。"},
		"mihomo.socks":                         {"Also export all_proxy as SOCKS5 when enabling the proxy.", "启用代理时是否同时导出 SOCKS5 all_proxy。"},
		"conda.distribution":                   {"miniconda or anaconda; existing environments are preserved.", "miniconda 或 anaconda；保留已有环境。"},
		"conda.prefix":                         {"Optional existing Conda directory; empty means automatic discovery.", "已有 Conda 目录；留空则自动寻找。"},
		"conda.probe_mode":                     {"full checks plugins each time; light reuses a successful check for an unchanged base. Updates still verify plugins.", "full 每次检查插件；light 在 base 未变时复用最近的成功检查，安装前后仍完整校验。"},
		"conda.full_probe_interval_days":       {"In light mode, repeat the full check on the first probe after this many days (1–365).", "light 模式下，间隔指定天数后的首次巡检会完整检查（1–365 天）。"},
		"codex.remote":                         {"Enable node-local runtime on Linux/macOS/WSL.", "在 Linux/macOS/WSL 启用节点本地运行目录。"},
		"codex.home":                           {"Persistent configuration, auth and sessions; not the disposable runtime.", "持久保存配置、认证和会话的目录，不是可清理的运行缓存。"},
		"codex.runtime":                        {"Optional node-local cache root; empty selects a per-user/node location.", "节点本地运行缓存根目录；留空按用户/节点自动选择。"},
		"codex.ready_timeout":                  {"Protocol readiness timeout in seconds, 1-600.", "协议就绪等待秒数，1–600。"},
		"codex.model_context_window":           {"Context window in tokens when creating a new Codex config.toml.", "创建 Codex config.toml 时使用的上下文窗口，单位为 token。"},
		"codex.model_auto_compact_token_limit": {"Auto-compaction threshold when creating a new Codex config.toml.", "创建 Codex config.toml 时使用的自动压缩阈值，单位为 token。"},
		"codex.base_url":                       {"Provider base URL for new Codex configs. For custom providers with requires_openai_auth and no env_key, model checks require this exact URL before using the default API key.", "新建 Codex 配置时的供应商地址。自定义供应商启用 requires_openai_auth 且未设 env_key 时，模型检查仅在此地址与供应商 base_url 完全一致时使用默认 API 密钥。"},
		"codex.api_key":                        {"Reference an API-key environment variable or protected file.", "引用存放 API key 的环境变量或受保护文件。"},
		"secrets":                              {"Assignment-only environment file; Unix mode 600/400, current user owner.", "仅含变量赋值的文件；Unix 权限 600/400，属于当前用户。"},
		"updates.enabled":                      {"Allow scheduled checks; register the timer with envpilot updates enable.", "允许定时检查；用 envpilot updates enable 登记定时任务。"},
		"updates.interval_days":                {"Days between successful checks, 1–365. Most failures retry after one hour, subject to rate limits, installation windows and the separate model interval.", "成功检查的间隔天数，1–365。多数失败 1 小时后重试；限流、安装窗口及独立的模型检查间隔可能推迟重试。"},
		"updates.auto_apply":                   {"Automatically install new stable releases; Codex restarts may interrupt tasks.", "是否自动安装新稳定版；Codex 重启可能中断任务。"},
		"updates.components":                   {"Components to check/update; only installed managed tools are updated automatically.", "需要检查/更新的组件；只自动更新已安装且受管的工具。"},
		"updates.envpilot":                     {"Check/update envpilot and copied management scripts.", "是否检查/更新 envpilot 及已复制的管理脚本。"},
		"updates.window_start":                 {"Automatic installations may start from this HH:MM (inclusive).", "允许开始自动安装的时间 HH:MM（包含此时刻）。"},
		"updates.window_end":                   {"Do not start automatic installations at/after this HH:MM; running installs may finish.", "自动安装的截止时间 HH:MM（不包含）；已开始的安装可继续完成。"},
		"updates.timezone":                     {"Local uses the machine time zone; use Asia/Shanghai for Beijing time or an IANA zone.", "Local 使用本机时区；北京时间请填 Asia/Shanghai，也可填其他 IANA 时区。"},
		"env":                                  {"Ordinary environment variables only; credentials use references above.", "只放常规环境变量；密钥使用上面的受保护引用。"},
	}
	var annotate func(*yaml.Node, string)
	annotate = func(n *yaml.Node, prefix string) {
		if n.Kind == yaml.MappingNode {
			for i := 0; i < len(n.Content); i += 2 {
				key := n.Content[i].Value
				if prefix != "" {
					key = prefix + "." + key
				}
				if pair, ok := comments[key]; ok {
					n.Content[i].HeadComment = Text(c.Language, pair[0], pair[1])
				}
				annotate(n.Content[i+1], key)
			}
		}
	}
	annotate(&node, "")
	var output bytes.Buffer
	encoder := yaml.NewEncoder(&output)
	encoder.SetIndent(2)
	err := encoder.Encode(&node)
	return output.Bytes(), err
}

func (c Config) OrderedComponents() []string {
	selected := map[string]bool{}
	for _, name := range c.Install.Components {
		selected[name] = true
	}
	result := []string{}
	for _, name := range Names {
		if selected[name] {
			result = append(result, name)
		}
	}
	return result
}
