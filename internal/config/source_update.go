package config

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Run inside the checkout. Older Git installations on HPC login nodes lack
// both -C and version-aware ref sorting. Keep login PATH and shell aliases out
// of the selection of the managed executable.
type sourceGit struct {
	executable string
	root       string
}

func (g sourceGit) run(args ...string) (string, error) {
	limit := time.Minute
	if args[0] == "fetch" || args[0] == "ls-remote" {
		limit = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, g.executable, args...)
	cmd.Dir = g.root
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.Output()
	if err != nil {
		// Fetch stderr may include the credential-bearing origin URL.
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return "", fmt.Errorf("E_UPDATE_GIT: %s %s: %w", g.executable, args[0], err)
	}
	return strings.TrimSpace(string(out)), nil
}

func checkoutGit(c Config, root string) (sourceGit, error) {
	name := "git"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	managed := filepath.Join(Expand(c.Install.Prefix), "git", "current", "bin", name)
	system, _ := exec.LookPath(name)
	for _, path := range []string{managed, system} {
		if path == "" {
			continue
		}
		git := sourceGit{path, root}
		top, err := git.run("rev-parse", "--show-toplevel")
		if err == nil && sameDirectory(top, root) {
			return git, nil
		}
	}
	return sourceGit{}, fmt.Errorf("E_UPDATE_GIT: %s (%s, PATH)", Text(c.Language,
		"Git could not read this checkout. Check the managed executable and repository ownership",
		"Git 无法读取此源码仓库，请检查受管 Git 和仓库归属"), managed)
}

// Select a stable tag advertised by origin. Local-only tags and annotated
// tags' peeled entries (^{}) are not independent release candidates.
func (g sourceGit) release(lang string) (string, error) {
	refs, err := g.run("ls-remote", "--tags", "origin")
	if err != nil {
		return "", err
	}
	var tag, object string
	for _, line := range strings.Split(refs, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || !strings.HasPrefix(fields[1], "refs/tags/v") {
			continue
		}
		name := strings.TrimPrefix(fields[1], "refs/tags/")
		if stableVersion.MatchString(name) && (tag == "" || newerVersion(name, tag)) {
			tag, object = name, fields[0]
		}
	}
	if tag == "" {
		return "", fmt.Errorf("E_UPDATE_RELEASE: %s", Text(lang, "No stable envpilot tag found.", "未找到 envpilot 稳定版标签。"))
	}
	ref := "refs/tags/" + tag
	if _, err := g.run("fetch", "--no-tags", "origin", ref); err != nil {
		return "", err
	}
	// Old Git may silently overwrite a conflicting tag during fetch --tags.
	// Fetch privately, then create the verified local tag only if absent.
	fetched, err := g.run("rev-parse", "--verify", "FETCH_HEAD")
	if err != nil || fetched != object {
		return "", fmt.Errorf("E_UPDATE_RELEASE: %s %s", tag, Text(lang, "changed during fetch", "在获取过程中发生变化"))
	}
	version, err := g.run("show", fetched+":VERSION")
	if err != nil || "v"+version != tag {
		return "", fmt.Errorf("E_UPDATE_RELEASE: %s %s", tag, Text(lang, "does not match VERSION", "与 VERSION 不一致"))
	}
	local, err := g.run("rev-parse", "--verify", ref)
	if err != nil {
		_, err = g.run("update-ref", ref, fetched, "")
	} else if local != fetched {
		return "", fmt.Errorf("E_UPDATE_RELEASE: %s %s", tag, Text(lang, "conflicts with the local tag", "与本地标签冲突"))
	}
	return tag, err
}

// SourceUpdate leaves migration to the entrypoint in the updated checkout.
func SourceUpdate(c Config, root, target string) error {
	git, err := checkoutGit(c, root)
	if err != nil {
		return err
	}
	fmt.Println(Text(c.Language, "Git for self-update:", "自更新使用的 Git："), git.executable)
	status, err := git.run("status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return err
	}
	if status != "" {
		return fmt.Errorf("E_UPDATE_DIRTY: %s", Text(c.Language, "Commit or save local changes before self-update.", "请先提交或保存本地修改。"))
	}
	tag, err := git.release(c.Language)
	if err != nil {
		return err
	}
	before, err := git.run("rev-parse", "--verify", "HEAD")
	if err != nil {
		return err
	}
	ref := "refs/tags/" + tag
	if _, err := git.run("merge-base", "--is-ancestor", before, ref); err != nil {
		return fmt.Errorf("E_UPDATE_DIVERGED: %s", Text(c.Language, "Checkout is ahead of or diverged from the stable release. Check git status.", "源码仓库超前于稳定版或已分叉，请检查 git status。"))
	}
	snapshot, err := SnapshotCreate(c, []string{target})
	if err != nil {
		return err
	}
	fmt.Println(Text(c.Language, "Snapshot:", "快照："), snapshot)
	fmt.Println(Text(c.Language, "Previous source commit:", "更新前的源码提交："), before)
	_, err = git.run("merge", "--ff-only", ref)
	return err
}
