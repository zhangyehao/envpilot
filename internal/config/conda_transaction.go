package config

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Exit codes cross the core -> installer -> scheduler boundary. Only a
// positive solver result can defer an update without counting a failure.
type CondaIssue int

const (
	condaConflict CondaIssue = 77 + iota
	condaTimeout
	condaInvalidPlan
	condaApplyFailed
	condaVerifyFailed
	condaNoCandidate
	condaBaseChange
	condaPlugin
)

var condaIssues = map[CondaIssue]struct{ status, code, en, zh string }{
	condaConflict:     {"blocked", "E_CONDA_CONSTRAINTS", "A newer package conflicts with the base dependencies or pins.", "较新版本与 base 的依赖或固定版本冲突。"},
	condaNoCandidate:  {"blocked", "E_CONDA_NO_CANDIDATE", "The solver found no newer stable candidate in the selected channels.", "求解器未在当前频道中选出更高的稳定版本。"},
	condaBaseChange:   {"blocked", "E_CONDA_BASE_CHANGE", "Review the proposed removal, downgrade or Python series change in base manually.", "请人工检查 base 中拟移除、降级的软件包或 Python 主次版本变更。"},
	condaTimeout:      {"failed", "E_CONDA_SOLVE_TIMEOUT", "Conda did not finish the dry run within five minutes. Check the channels and solver.", "Conda 预演超过五分钟，请检查频道连通性和求解器。"},
	condaInvalidPlan:  {"failed", "E_CONDA_PLAN", "Conda failed to produce a valid, consistent dry run. Inspect the selected channels and retry.", "Conda 预演失败、结果无效或计划发生变化。请检查频道后重试。"},
	condaApplyFailed:  {"failed", "E_CONDA_APPLY", "Conda failed to apply the approved base transaction.", "Conda 未能执行已确认的 base 变更。"},
	condaVerifyFailed: {"failed", "E_CONDA_VERIFY", "The installed version could not be verified against the approved upgrade.", "无法核实安装版本与预演中的升级目标一致。"},
	condaPlugin:       {"failed", "E_CONDA_PLUGIN", "Check conda info --json for a broken plugin or a solver version inconsistent with base.", "请运行 conda info --json，检查插件加载错误和 base 中求解器版本不一致的情况。"},
}

func (issue CondaIssue) Error() string { return condaIssues[issue].code }

func condaActionFailure(err error) (string, string) {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		issue := condaIssues[CondaIssue(exit.ExitCode())]
		return issue.status, issue.code
	}
	return "", ""
}

var condaBuild = regexp.MustCompile(`^[A-Za-z0-9_.+-]+$`)

func mambaInBase(conda string) string {
	prefix := condaBasePrefix(conda)
	for _, name := range []string{"bin/mamba", "condabin/mamba", "Scripts/mamba.exe", "Library/bin/mamba.exe", "bin/mamba.exe"} {
		path := filepath.Join(prefix, name)
		if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

// A release tag and a package reachable through the configured channels are
// distinct. Ask the actual base solver for a strict upgrade with pins intact.
func condaSolve(ctx context.Context, conda, rc string, specs []string, stage string) (condaPlan, CondaDiagnostic, error) {
	args := append([]string{"install", "-n", "base", "-y", "--json"}, specs...)
	if stage != "apply" {
		args = append(args, "--dry-run")
	}
	if stage != "preview" {
		args = append(args, "--use-index-cache")
	}
	cmd := exec.CommandContext(ctx, conda, args...)
	cmd.Env = cleanCondaEnvironment(os.Environ(), rc)
	data, stderr, d, err := runCondaCommand(ctx, cmd, stage)
	var plan condaPlan
	failure := condaInvalidPlan
	if stage == "apply" {
		failure = condaApplyFailed
	}
	// A killed process or a partial document is never a confirmed dependency
	// conflict, even when a recognized exception name was decoded first.
	switch {
	case d.Reason == "timeout":
		return plan, d, condaTimeout
	case d.Reason == "start" || d.Reason == "signal":
		return plan, d, failure
	case condaPluginError.Match(stderr):
		d.Reason = "plugin"
		return plan, d, condaPlugin
	case err != nil && len(bytes.TrimSpace(data)) == 0:
		return plan, d, failure
	case json.Unmarshal(data, &plan) != nil:
		d.Reason = "invalid_json"
	case plan.Exception != "":
		switch plan.Exception {
		case "LibMambaUnsatisfiableError", "UnsatisfiableError", "SpecsConfigurationConflictError":
			d.Reason = "constraints"
			if stage != "apply" {
				failure = condaConflict
			}
		case "PackagesNotFoundError", "ResolvePackageNotFound":
			d.Reason = "no_candidate"
			if stage != "apply" {
				failure = condaNoCandidate
			}
		case "CondaHTTPError":
			d.Reason = "http"
		default:
			d.Reason = "other"
		}
	case err != nil:
		return plan, d, failure
	case !plan.Success:
		d.Reason = "missing_success"
	default:
		return plan, d, nil
	}
	return plan, d, failure
}

func condaPeerPolicy(c Config, peer string, now time.Time) string {
	if os.Getenv("ENVPILOT_UPDATE_ORIGIN") != "automatic" {
		return "manual"
	}
	policy := c.Updates.forComponent(peer)
	switch {
	case !containsComponent(c.Updates.Components, peer):
		return "disabled"
	case !policy.AutoApply:
		return "check_only"
	case !inUpdateWindow(policy, now):
		return "outside_window"
	}
	state, err := readUpdateState(c.SourcePath)
	if err != nil {
		return "unavailable"
	}
	for _, r := range state.Results {
		if r.Component == peer && now.Before(dueAt(r, policy, now)) {
			return "not_due"
		}
	}
	return "due"
}

// Supply version floors for already installed companions only. This lets an
// older Mamba and solver move together without relaxing user pins or removing
// Python libraries still needed by packages outside Conda's dependency graph.
func condaBaseSpecs(conda string) ([]string, error) {
	dir := filepath.Join(condaBasePrefix(conda), "conda-meta")
	files, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, condaInvalidPlan
	}
	var specs []string
	for _, name := range []string{"conda-libmamba-solver", "libmambapy", "conda-anaconda-telemetry", "jsonpatch", "jsonpointer", "python"} {
		for _, file := range files {
			rest, found := strings.CutPrefix(file.Name(), name+"-")
			if !found || !strings.HasSuffix(rest, ".json") || rest[0] < '0' || rest[0] > '9' {
				continue
			}
			version, _, found := strings.Cut(rest, "-")
			if !found || !condaBuild.MatchString(version) {
				return nil, condaInvalidPlan
			}
			spec := name + ">=" + version
			if name == "python" {
				parts := strings.Split(version, ".")
				if len(parts) < 2 {
					return nil, condaInvalidPlan
				}
				minor, err := strconv.ParseUint(parts[1], 10, 16)
				if err != nil {
					return nil, condaInvalidPlan
				}
				spec += fmt.Sprintf(",<%s.%d", parts[0], minor+1)
			}
			specs = append(specs, spec)
		}
	}
	return specs, nil
}

func condaDowngrade(before, after string) bool {
	a, b := strings.Split(before, "."), strings.Split(after, ".")
	for i := 0; i < min(len(a), len(b)); i++ {
		if a[i] == b[i] {
			continue
		}
		old, e1 := strconv.ParseUint(a[i], 10, 64)
		next, e2 := strconv.ParseUint(b[i], 10, 64)
		// Exotic Conda versions need manual review when ordering is unclear.
		return e1 != nil || e2 != nil || next < old
	}
	return len(b) < len(a)
}

func (plan condaPlan) candidate(name, current string) (condaPackage, error) {
	add := map[string]condaPackage{}
	for _, p := range plan.Actions.Link {
		if _, duplicate := add[p.Name]; duplicate {
			return condaPackage{}, condaInvalidPlan
		}
		add[p.Name] = p
	}
	target, found := add[name]
	if found && newerVersion(current, target.Version) {
		return condaPackage{}, condaBaseChange
	}
	if !found || !newerVersion(target.Version, current) {
		return condaPackage{}, condaNoCandidate
	}
	if !condaBuild.MatchString(target.build()) {
		return condaPackage{}, condaInvalidPlan
	}
	for _, old := range plan.Actions.Unlink {
		p, kept := add[old.Name]
		if !kept || condaDowngrade(old.Version, p.Version) {
			return condaPackage{}, condaBaseChange
		}
		if old.Name == "python" {
			from, to := strings.Split(old.Version, "."), strings.Split(p.Version, ".")
			if len(from) < 2 || len(to) < 2 || from[0] != to[0] || from[1] != to[1] {
				return condaPackage{}, condaBaseChange
			}
		}
	}
	return target, nil
}

// Compare the proposed package changes after confirmation, independently of
// solver ordering and download cache contents. No channel URLs leave the core.
func (plan condaPlan) identity() string {
	var changes []string
	record := func(p condaPackage) string {
		return strings.Join([]string{p.Name, p.Version, p.build(), p.Channel, p.BaseURL}, "\x00")
	}
	for _, p := range plan.Actions.Unlink {
		changes = append(changes, "-"+record(p))
	}
	for _, p := range plan.Actions.Link {
		changes = append(changes, "+"+record(p))
	}
	sort.Strings(changes)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(changes, "\n"))))
}

// Only include stable labels in logs; raw solver output often contains
// authentication-bearing channel URLs or the contents of .condarc.
func recordCondaTransaction(c Config, id, component string, diagnostics []CondaDiagnostic, progress io.Writer) {
	if id != "" && len(diagnostics) > 0 {
		if err := appendCondaHistory(c, id, component, diagnostics); err != nil {
			fmt.Fprintln(progress, Text(c.Language, "Could not save Conda diagnostics.", "无法保存 Conda 诊断信息。"))
		}
	}
}

func transactionVersion(path, name, stage, want string, diagnostics *[]CondaDiagnostic) (string, error) {
	actual, err := componentVersionAtDiagnostic(path, name, diagnostics)
	d := &(*diagnostics)[len(*diagnostics)-1]
	d.Stage = stage
	if errors.Is(err, condaPlugin) {
		return "", err
	}
	if err != nil || !stableVersion.MatchString(actual) {
		return "", condaVerifyFailed
	}
	if want != "" && actual != want {
		d.Reason = "version_mismatch"
		return "", condaVerifyFailed
	}
	return actual, nil
}

// Never accept a cached health check as proof that it is safe to write
// base. Standalone launchers lacking metadata are for manual use only.
func transactionPlugins(conda, rc, version, stage string, diagnostics *[]CondaDiagnostic) error {
	err := checkCondaPluginsDiagnostic(conda, rc, version, diagnostics)
	d := &(*diagnostics)[len(*diagnostics)-1]
	d.Stage = stage
	if errors.Is(err, condaPlugin) {
		return err
	}
	if err != nil || (d.Reason == "no_metadata" && os.Getenv("ENVPILOT_UPDATE_ORIGIN") == "automatic") {
		return condaVerifyFailed
	}
	if d.Reason == "no_metadata" {
		d.Reason = "skipped_manual"
	}
	return nil
}

// CondaTransaction prints the private, non-secret confirmation token on
// stdout. Human progress goes to stderr so both installers can capture it.
func CondaTransaction(c Config, args []string, out, progress io.Writer) error {
	lang := c.Language
	if len(args) != 4 && len(args) != 5 {
		return condaInvalidPlan
	}
	name, conda, tool, rc := args[0], args[1], args[2], args[3]
	if name != "conda" && name != "mamba" || name == "conda" && tool != conda ||
		name == "mamba" && tool != mambaInBase(conda) {
		return condaInvalidPlan
	}
	var diagnostics []CondaDiagnostic
	defer func() {
		recordCondaTransaction(c, os.Getenv("ENVPILOT_HISTORY_ID"), name, diagnostics, progress)
	}()
	issue := func(err error) error {
		var code CondaIssue
		if !errors.As(err, &code) {
			return err
		}
		writeCondaDiagnostics(progress, lang, diagnostics)
		reason := condaIssues[code]
		return fmt.Errorf("%w: %s", err, Text(lang, reason.en, reason.zh))
	}
	current, err := transactionVersion(tool, name, "version", "", &diagnostics)
	if err != nil {
		return issue(err)
	}
	peer, peerPath := "mamba", mambaInBase(conda)
	if name == "mamba" {
		peer, peerPath = "conda", conda
	}
	apply := len(args) == 5
	stage := "preview"
	if apply {
		stage = "recheck"
	}
	beforePeer := ""
	peerPolicy := "absent"
	if peerPath != "" {
		beforePeer, err = transactionVersion(peerPath, peer, "peer_version", "", &diagnostics)
		if err != nil {
			return issue(err)
		}
	}
	spec := name + ">" + current
	if apply {
		parts := strings.Split(args[4], ":")
		if len(parts) != 4 || parts[0] != current || !newerVersion(parts[1], current) || !condaBuild.MatchString(parts[2]) {
			diagnostics = append(diagnostics, CondaDiagnostic{Stage: stage, Reason: "invalid_plan"})
			return issue(condaInvalidPlan)
		}
		spec = name + "=" + parts[1] + "=" + parts[2]
		condaVersion := current
		if peer == "conda" {
			condaVersion = beforePeer
		}
		if err := transactionPlugins(conda, rc, condaVersion, "plugins", &diagnostics); err != nil {
			return issue(err)
		}
	} else {
		fmt.Fprintln(progress, Text(lang, "Checking base dependencies for", "正在检查 base 依赖，目标为"), spec)
	}
	specs, err := condaBaseSpecs(conda)
	if err != nil {
		diagnostics = append(diagnostics, CondaDiagnostic{Stage: stage, Reason: "metadata"})
		return issue(err)
	}
	if peerPath != "" {
		peerPolicy = condaPeerPolicy(c, peer, time.Now())
	}
	allowPeer := peerPolicy == "manual" || peerPolicy == "due"
	if peerPath != "" {
		op := ">="
		if !allowPeer {
			op = "=="
		}
		specs = append(specs, peer+op+beforePeer)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	specs = append([]string{spec}, specs...)
	plan, d, err := condaSolve(ctx, conda, rc, specs, stage)
	d.PeerPolicy = peerPolicy
	diagnostics = append(diagnostics, d)
	if err != nil {
		return issue(err)
	}
	solve := &diagnostics[len(diagnostics)-1]
	if !apply {
		if err := plan.print(progress, lang); err != nil {
			solve.Reason = "invalid_plan"
			return issue(condaInvalidPlan)
		}
	}
	target, err := plan.candidate(name, current)
	if err != nil {
		switch err {
		case condaBaseChange:
			solve.Reason = "base_change"
		case condaNoCandidate:
			solve.Reason = "no_candidate"
		default:
			solve.Reason = "invalid_plan"
		}
		return issue(err)
	}
	expectedPeer := beforePeer
	for _, p := range plan.Actions.Link {
		if p.Name == peer {
			if !allowPeer || (p.Version != beforePeer && !newerVersion(p.Version, beforePeer)) {
				solve.Reason = "base_change"
				return issue(condaBaseChange)
			}
			expectedPeer = p.Version
		}
	}
	token := strings.Join([]string{current, target.Version, target.build(), plan.identity()}, ":")
	if !apply {
		fmt.Fprintln(out, token)
		return nil
	}
	if args[4] != token {
		solve.Reason = "plan_changed"
		return issue(condaInvalidPlan)
	}
	peerEvent := ""
	if expectedPeer != beforePeer {
		peerEvent, err = BeginUpdateHistory(c, "", peer)
		if err != nil {
			return err
		}
	}
	// Let Conda complete or roll back its own transaction once writes begin.
	result, applied, err := condaSolve(context.Background(), conda, rc, specs, "apply")
	if err == nil && len(result.Actions.Link)+len(result.Actions.Unlink) > 0 && result.identity() != plan.identity() {
		applied.Reason = "plan_changed"
		err = condaVerifyFailed
	}
	diagnostics = append(diagnostics, applied)
	if err == nil {
		err = verifyCondaTransaction(conda, rc, name, tool, target.Version, peer, peerPath, expectedPeer, &diagnostics)
	}
	if peerEvent != "" {
		exit := 0
		var code CondaIssue
		if errors.As(err, &code) {
			exit = int(code)
		}
		recordCondaTransaction(c, peerEvent, peer, diagnostics, progress)
		if finishErr := FinishUpdateHistory(c, "", peerEvent, strconv.Itoa(exit)); finishErr != nil && err == nil {
			return finishErr
		}
	}
	if err != nil {
		return issue(err)
	}
	fmt.Fprintln(out, target.Version)
	return nil
}

func verifyCondaTransaction(conda, rc, name, tool, expected, peer, peerPath, expectedPeer string, diagnostics *[]CondaDiagnostic) error {
	for _, check := range []struct{ name, path, want, stage string }{{name, tool, expected, "verify"}, {peer, peerPath, expectedPeer, "verify_peer_version"}} {
		if check.path == "" {
			continue
		}
		actual, err := transactionVersion(check.path, check.name, check.stage, check.want, diagnostics)
		if err != nil {
			return err
		}
		if check.name == "conda" {
			if err := transactionPlugins(conda, rc, actual, "verify_plugins", diagnostics); err != nil {
				return err
			}
		}
	}
	return nil
}
