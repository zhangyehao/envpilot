package config

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type UpdateHistoryEntry struct {
	Diagnostics        []CondaDiagnostic `json:"diagnostics,omitempty"`
	SubscriptionBefore string            `json:"subscription_before,omitempty"`
	Host               string            `json:"host,omitempty"`
	ConfigPath         string            `json:"config,omitempty"`
	Scope              string            `json:"scope,omitempty"`
	ID                 string            `json:"id"`
	Started            time.Time         `json:"started_at"`
	Finished           time.Time         `json:"finished_at,omitempty"`
	Component          string            `json:"component"`
	Origin             string            `json:"origin"`
	Before             string            `json:"before,omitempty"`
	After              string            `json:"after,omitempty"`
	Status             string            `json:"status"`
	ErrorCode          string            `json:"error_code,omitempty"`
}

// Preview, recheck and application run in different processes. Append only
// to the in-progress event opened for this component, node and configuration.
var eventID = regexp.MustCompile(`^event-[A-Za-z0-9]+\.json$`)

func appendCondaHistory(c Config, id, component string, diagnostics []CondaDiagnostic) error {
	if id == "" || len(diagnostics) == 0 {
		return nil
	}
	if !eventID.MatchString(id) || (component != "conda" && component != "mamba") {
		return fmt.Errorf("E_HISTORY_ID")
	}
	file := filepath.Join(Dir(), "updates", "history", id)
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var entry UpdateHistoryEntry
	if json.Unmarshal(b, &entry) != nil || entry.ID != id || entry.Component != component ||
		entry.Scope != historyScope(c) || entry.Status != "in_progress" || !entry.Finished.IsZero() {
		return fmt.Errorf("E_HISTORY_CONFIG")
	}
	entry.Diagnostics = append(entry.Diagnostics, diagnostics...)
	b, err = SafeJSON(entry)
	if err != nil {
		return err
	}
	return WriteAtomic(file, b, 0600)
}

func historyScope(c Config) string {
	path := c.SourcePath
	if path == "" {
		path = filepath.Join(Dir(), "config.yaml")
	}
	return filepath.Base(updateStatePath(path))
}

// Manual installation events do not pass through the scheduler. Add them to
// the displayed status without changing when the next scheduled checks are due.
func includeInstallationHistory(c Config, state *UpdateState, transactions map[string]condaTransactionSummary) error {
	files, err := filepath.Glob(filepath.Join(Dir(), "updates", "history", "event-*.json"))
	if err != nil {
		return err
	}
	recent := map[string]time.Time{}
	scope := historyScope(c)
	for _, file := range files {
		var e UpdateHistoryEntry
		b, err := os.ReadFile(file)
		if err != nil || json.Unmarshal(b, &e) != nil || e.Scope != scope || e.Finished.IsZero() || e.ID != filepath.Base(file) {
			continue
		}
		if transactions != nil && (e.Component == "conda" || e.Component == "mamba") &&
			len(e.Diagnostics) != 0 && e.Finished.After(transactions[e.Component].Finished) {
			transactions[e.Component] = condaTransactionSummary{e.Finished, e.Origin, e.Status, e.ErrorCode, e.Diagnostics}
		}
		switch e.Status {
		case "updated", "installed", "refreshed":
			if e.Finished.After(recent[e.Component]) {
				recent[e.Component] = e.Finished
			}
		}
	}
	for i, r := range state.Results {
		if recent[r.Component].After(r.LastApplied) {
			state.Results[i].LastApplied = recent[r.Component]
		}
		delete(recent, r.Component)
	}
	for _, name := range slices.Sorted(maps.Keys(recent)) {
		state.Results = append(state.Results, UpdateResult{Component: name, Status: "never", LastApplied: recent[name]})
	}
	return nil
}

func historyVersion(c Config, root, name string) string {
	if name == "subscription" {
		return ""
	}
	// History records version strings. Plugin health is checked by the
	// transaction itself; reading history must not launch another full probe.
	if name == "conda" || name == "mamba" {
		bin, _ := componentTool(c, name)
		if bin == "" {
			return ""
		}
		v, _ := componentVersionAt(bin, name)
		return v
	}
	v, _ := installedUpdate(c, root, name)
	return v
}

// The subscription has no software version. Fingerprint its effective bytes
// for this operation only, never storing the URL, configuration or node names.
func subscriptionRevision(c Config, event string) string {
	home, _ := os.UserHomeDir()
	paths := []string{filepath.Join(home, ".config", "mihomo", "config.yaml")}
	if runtime.GOOS != "windows" {
		// A shared home can already contain the new subscription while the
		// current node is still serving its previous private runtime copy.
		if bin, err := mihomoManagedExecutable(c); err == nil {
			paths = append(paths, filepath.Join(filepath.Dir(bin), "config.yaml"))
		}
	}
	h := sha256.New()
	io.WriteString(h, event)
	for i, path := range paths {
		st, err := os.Stat(path)
		if i > 0 && os.IsNotExist(err) {
			continue
		}
		if err != nil || !st.Mode().IsRegular() {
			return ""
		}
		file, err := os.Open(path)
		if err != nil {
			return ""
		}
		fmt.Fprintf(h, "\x00%d\x00", st.Size())
		_, err = io.Copy(h, file)
		file.Close()
		if err != nil {
			return ""
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func BeginUpdateHistory(c Config, root, component string) (string, error) {
	if component != "subscription" && component != "envpilot" && !containsComponent(Names, component) {
		return "", fmt.Errorf("E_HISTORY_COMPONENT")
	}
	dir := filepath.Join(Dir(), "updates", "history")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	id := "event-" + hex.EncodeToString(nonce[:]) + ".json"
	host, _ := os.Hostname()
	cfg := c.SourcePath
	if cfg == "" {
		cfg = filepath.Join(Dir(), "config.yaml")
	}
	cfg, err := filepath.Abs(cfg)
	if err != nil {
		return "", err
	}
	before := historyVersion(c, root, component)
	origin := "manual"
	if os.Getenv("ENVPILOT_UPDATE_ORIGIN") == "automatic" {
		origin = "automatic"
	}
	entry := UpdateHistoryEntry{Host: host, ConfigPath: cfg, Scope: historyScope(c), ID: id, Started: time.Now().UTC(), Component: component, Origin: origin, Before: before, Status: "in_progress"}
	if component == "subscription" {
		entry.SubscriptionBefore = subscriptionRevision(c, id)
	}
	b, err := SafeJSON(entry)
	if err != nil {
		return "", err
	}
	return id, WriteAtomic(filepath.Join(dir, id), b, 0600)
}

// Future package versions may add YAML fields that this version cannot decode.
// A self-update event only needs the registered source root to read VERSION.
func FinishEnvpilotHistory(path, root, id, exitCode string) error {
	c := Defaults()
	c.SourcePath = path
	return finishUpdateHistory(c, root, id, exitCode, true)
}

func FinishUpdateHistory(c Config, root, id, exitCode string) error {
	return finishUpdateHistory(c, root, id, exitCode, false)
}

func finishUpdateHistory(c Config, root, id, exitCode string, selfOnly bool) error {
	if !eventID.MatchString(id) {
		return fmt.Errorf("E_HISTORY_ID")
	}
	p := filepath.Join(Dir(), "updates", "history", id)
	b, err := os.ReadFile(p)
	var entry UpdateHistoryEntry
	if err == nil {
		err = json.Unmarshal(b, &entry)
	}
	if err != nil {
		return err
	}
	if selfOnly && (entry.Component != "envpilot" || entry.Scope != historyScope(c)) {
		return fmt.Errorf("E_HISTORY_CONFIG")
	}
	if !entry.Finished.IsZero() {
		return nil
	}
	if entry.Component == "envpilot" {
		if b, e := os.ReadFile(commandRegistryPath()); e == nil {
			root = strings.TrimSpace(string(b))
		}
	}
	entry.After = historyVersion(c, root, entry.Component)
	entry.Finished = time.Now().UTC()
	n, _ := strconv.Atoi(exitCode)
	issue, knownIssue := condaIssues[CondaIssue(n)]
	switch {
	case knownIssue && (entry.Component == "conda" || entry.Component == "mamba"):
		entry.Status, entry.ErrorCode = issue.status, issue.code
	case exitCode == "75" && entry.Component == "codex":
		entry.Status = "deferred"
	case exitCode != "0":
		entry.Status = "failed"
	case entry.Component == "subscription":
		entry.Status = "refreshed"
		if entry.SubscriptionBefore != "" && entry.SubscriptionBefore == subscriptionRevision(c, id) {
			entry.Status = "unchanged"
		}
	case entry.Before == "" && entry.After != "":
		entry.Status = "installed"
	case entry.After == "":
		entry.Status = "completed_version_unknown"
	case entry.Before == entry.After:
		entry.Status = "unchanged"
	default:
		entry.Status = "updated"
	}
	entry.SubscriptionBefore = ""
	b, err = SafeJSON(entry)
	if err == nil {
		err = WriteAtomic(p, b, 0600)
	}
	return err
}
func UpdateHistory(c Config, days int, component, format, hostFilter, scopeFilter string) error {
	if scopeFilter != "" && scopeFilter != "all" && scopeFilter != "current" {
		return fmt.Errorf("history --scope expects all or current")
	}
	host, _ := os.Hostname()
	if hostFilter == "current" {
		hostFilter = host
	}
	if scopeFilter == "current" {
		scopeFilter = historyScope(c)
	}
	if days < 1 || days > 36500 {
		return fmt.Errorf("history days must be between 1 and 36500")
	}
	if component != "" && component != "subscription" && component != "envpilot" && !containsComponent(Names, component) {
		return fmt.Errorf("E_HISTORY_COMPONENT")
	}
	entries := []UpdateHistoryEntry{}
	files, err := filepath.Glob(filepath.Join(Dir(), "updates", "history", "event-*.json"))
	if err != nil {
		return err
	}
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	for _, file := range files {
		b, e := os.ReadFile(file)
		var entry UpdateHistoryEntry
		if e != nil || json.Unmarshal(b, &entry) != nil || entry.ID != filepath.Base(file) || entry.Started.IsZero() {
			fmt.Fprintf(os.Stderr, "E_HISTORY_STATE: %s\n", filepath.Base(file))
			continue
		}
		if entry.Host == "" && entry.Scope == historyScope(c) {
			entry.Host = host
		}
		if (hostFilter != "" && !strings.EqualFold(hostFilter, entry.Host)) || (scopeFilter != "" && scopeFilter != "all" && scopeFilter != entry.Scope) {
			continue
		}
		if entry.Started.Before(cutoff) || component != "" && entry.Component != component {
			continue
		}
		entry.SubscriptionBefore = ""
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Started.After(entries[j].Started) })
	if format == "json" {
		b, _ := SafeJSON(entries)
		fmt.Println(string(b))
		return nil
	}
	fmt.Println(Text(c.Language, "Update history, last ", "更新历史，最近 ") + strconv.Itoa(days) + Text(c.Language, " days (recorded since this feature was enabled)", " 天（从启用本功能起记录）"))
	for _, entry := range entries {
		status, origin := entry.Status, entry.Origin
		if IsChinese(c.Language) {
			status = map[string]string{"updated": "已更新", "installed": "已安装", "refreshed": "已刷新", "unchanged": "版本未变", "failed": "失败", "blocked": "兼容性限制", "deferred": "切换延后", "in_progress": "进行中/未完成", "completed_version_unknown": "完成，版本未知"}[status]
			origin = map[string]string{"manual": "手动", "automatic": "自动"}[origin]
		}
		if entry.ErrorCode != "" {
			status += " " + entry.ErrorCode
		}
		before, after := entry.Before, entry.After
		if before == "" {
			before = "?"
		}
		if after == "" {
			after = "?"
		}
		fmt.Printf("%s  %-9s  %s → %s  [%s/%s]  %s\n", entry.Started.Local().Format("2006-01-02 15:04:05"), entry.Component, before, after, origin, status, entry.Host)
		printCondaDiagnostics(c.Language, entry.Diagnostics)
	}
	if len(entries) == 0 {
		fmt.Println(Text(c.Language, "No recorded updates in this period.", "此时间范围内没有更新记录。"))
	}
	return nil
}
