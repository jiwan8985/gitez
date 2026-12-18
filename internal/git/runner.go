package git

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Run executes a git command in the current directory and returns stdout (trimmed).
func Run(args ...string) (string, error) {
	out, err := RunRaw(args...)
	return strings.TrimSpace(out), err
}

// RunRaw is Run without trimming leading whitespace, for output where it is
// significant, such as `git status --short` (" M file" = unstaged change).
// Only trailing newlines are removed.
func RunRaw(args ...string) (string, error) {
	c := exec.Command("git", args...)
	var stdout, stderr bytes.Buffer
	c.Stdout = &stdout
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s", msg)
	}
	return strings.TrimRight(stdout.String(), "\r\n"), nil
}

// RunLive executes a git command with output piped directly to the terminal.
func RunLive(args ...string) error {
	c := exec.Command("git", args...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Stdin = os.Stdin
	return c.Run()
}

// RunInDir executes a git command in the specified directory (uses git -C).
func RunInDir(dir string, args ...string) (string, error) {
	all := append([]string{"-C", dir}, args...)
	return Run(all...)
}

// RunLiveInDir executes a git command in the specified directory with live output.
func RunLiveInDir(dir string, args ...string) error {
	all := append([]string{"-C", dir}, args...)
	return RunLive(all...)
}

// ── Current-directory helpers ─────────────────────────────────────────────────

// IsRepo checks if the current directory is inside a git repository.
func IsRepo() bool {
	_, err := Run("rev-parse", "--is-inside-work-tree")
	return err == nil
}

// CurrentBranch returns the active branch name.
func CurrentBranch() string {
	b, _ := Run("branch", "--show-current")
	return b
}

// LocalBranches returns all local branch names.
func LocalBranches() []string {
	out, err := Run("branch", "--format=%(refname:short)")
	if err != nil || out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// RemoteBranches returns remote-tracking branch names (excludes HEAD).
func RemoteBranches() []string {
	out, err := Run("branch", "-r", "--format=%(refname:short)")
	if err != nil || out == "" {
		return nil
	}
	var result []string
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.Contains(l, "HEAD") {
			result = append(result, l)
		}
	}
	return result
}

// StatusShort returns lines from `git status --short`.
func StatusShort() []string {
	out, err := RunRaw("-c", "core.quotePath=false", "status", "--short")
	if err != nil || out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// UnstagedFiles returns files with unstaged changes (XY where Y != ' ').
func UnstagedFiles() []string {
	lines := StatusShort()
	var files []string
	for _, l := range lines {
		if len(l) < 3 {
			continue
		}
		y := l[1]
		if y != ' ' {
			files = append(files, strings.TrimSpace(l[3:]))
		}
	}
	return files
}

// AheadBehind returns (ahead, behind) commit counts relative to upstream.
func AheadBehind() (string, string) {
	out, err := Run("rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	if err != nil {
		return "", ""
	}
	parts := strings.Fields(out)
	if len(parts) != 2 {
		return "", ""
	}
	return parts[0], parts[1]
}

// Remotes returns a list of configured remote names.
func Remotes() []string {
	out, err := Run("remote")
	if err != nil || out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// Tags returns a list of tag names.
func Tags() []string {
	out, err := Run("tag", "--sort=-version:refname")
	if err != nil || out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// StashList returns stash entries as "index: message".
func StashList() []string {
	out, err := Run("stash", "list")
	if err != nil || out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// ── Operation-state helpers ───────────────────────────────────────────────────

// gitDir returns the path to the .git directory (works with worktrees too).
func gitDir() string {
	out, err := Run("rev-parse", "--git-dir")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// IsRebaseInProgress reports whether a rebase is currently in progress.
func IsRebaseInProgress() bool {
	d := gitDir()
	if d == "" {
		return false
	}
	_, err1 := os.Stat(filepath.Join(d, "rebase-merge"))
	_, err2 := os.Stat(filepath.Join(d, "rebase-apply"))
	return err1 == nil || err2 == nil
}

// IsCherryPickInProgress reports whether a cherry-pick is in progress.
func IsCherryPickInProgress() bool {
	d := gitDir()
	if d == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(d, "CHERRY_PICK_HEAD"))
	return err == nil
}

// IsMergeInProgress reports whether a merge is in progress.
func IsMergeInProgress() bool {
	d := gitDir()
	if d == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(d, "MERGE_HEAD"))
	return err == nil
}

// IsRevertInProgress reports whether a revert is in progress.
func IsRevertInProgress() bool {
	d := gitDir()
	if d == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(d, "REVERT_HEAD"))
	return err == nil
}

// RecentCommits returns the last n commits as "hash  subject" one-liners.
func RecentCommits(n int) []string {
	out, err := Run("log", "--oneline", fmt.Sprintf("-n%d", n))
	if err != nil || out == "" {
		return nil
	}
	var result []string
	for _, l := range strings.Split(out, "\n") {
		if l != "" {
			result = append(result, l)
		}
	}
	return result
}

// CommitsBetween returns commits in the from..to range as one-liners.
func CommitsBetween(from, to string) []string {
	out, err := Run("log", "--oneline", fmt.Sprintf("%s..%s", from, to))
	if err != nil || out == "" {
		return nil
	}
	var result []string
	for _, l := range strings.Split(out, "\n") {
		if l != "" {
			result = append(result, l)
		}
	}
	return result
}

// ReflogEntries returns reflog entries as one-liners (newest first).
func ReflogEntries(n int) []string {
	out, err := Run("reflog", "--oneline", fmt.Sprintf("-n%d", n))
	if err != nil || out == "" {
		return nil
	}
	var result []string
	for _, l := range strings.Split(out, "\n") {
		if l != "" {
			result = append(result, l)
		}
	}
	return result
}

// TrackedFiles returns all files tracked by git in the current repository.
func TrackedFiles() []string {
	out, err := Run("ls-files")
	if err != nil || out == "" {
		return nil
	}
	var result []string
	for _, l := range strings.Split(out, "\n") {
		if l != "" {
			result = append(result, l)
		}
	}
	return result
}

// UntrackedFiles returns untracked files. Set withIgnored=true to include .gitignore'd files.
func UntrackedFiles(withIgnored bool) []string {
	args := []string{"ls-files", "--others", "--exclude-standard"}
	if withIgnored {
		args = append(args, "-i")
	}
	out, err := Run(args...)
	if err != nil || out == "" {
		return nil
	}
	var result []string
	for _, l := range strings.Split(out, "\n") {
		if l != "" {
			result = append(result, l)
		}
	}
	return result
}

// ── Branch detail helpers ─────────────────────────────────────────────────────

// BranchInfo holds a branch and its latest commit metadata.
type BranchInfo struct {
	Name    string
	Current bool
	Hash    string
	Date    string
	Author  string
	Subject string
}

// BranchDetails returns all local branches with last-commit metadata.
func BranchDetails() []BranchInfo {
	format := "%(refname:short)|%(HEAD)|%(objectname:short)|%(committerdate:short)|%(authorname)|%(subject)"
	out, err := Run("branch", "--format="+format, "--sort=-committerdate")
	if err != nil || out == "" {
		return nil
	}
	var result []BranchInfo
	for _, l := range strings.Split(out, "\n") {
		parts := strings.SplitN(l, "|", 6)
		if len(parts) < 6 {
			continue
		}
		result = append(result, BranchInfo{
			Name:    parts[0],
			Current: parts[1] == "*",
			Hash:    parts[2],
			Date:    parts[3],
			Author:  parts[4],
			Subject: parts[5],
		})
	}
	return result
}

// StashShow returns the unified diff of a stash entry (e.g. "stash@{0}").
func StashShow(ref string) string {
	out, _ := Run("stash", "show", "-p", "--stat", ref)
	return out
}

// ── Worktree helpers ──────────────────────────────────────────────────────────

// WorktreeEntry represents a single git worktree.
type WorktreeEntry struct {
	Path     string
	Head     string
	Branch   string
	Bare     bool
	Prunable bool
}

// WorktreeList returns all worktrees via `git worktree list --porcelain`.
func WorktreeList() []WorktreeEntry {
	out, err := Run("worktree", "list", "--porcelain")
	if err != nil || out == "" {
		return nil
	}
	var entries []WorktreeEntry
	var cur WorktreeEntry
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "worktree "):
			if cur.Path != "" {
				entries = append(entries, cur)
			}
			cur = WorktreeEntry{Path: strings.TrimPrefix(line, "worktree ")}
		case strings.HasPrefix(line, "HEAD "):
			cur.Head = strings.TrimPrefix(line, "HEAD ")
		case strings.HasPrefix(line, "branch "):
			b := strings.TrimPrefix(line, "branch ")
			cur.Branch = strings.TrimPrefix(b, "refs/heads/")
		case line == "bare":
			cur.Bare = true
		case line == "prunable":
			cur.Prunable = true
		}
	}
	if cur.Path != "" {
		entries = append(entries, cur)
	}
	return entries
}

// ── Submodule helpers ─────────────────────────────────────────────────────────

// SubmoduleEntry represents a git submodule.
type SubmoduleEntry struct {
	Status string // " " sync, "+" newer, "-" not init, "U" conflict
	Hash   string
	Path   string
	Desc   string
}

// SubmoduleList returns all submodules via `git submodule status`.
func SubmoduleList() []SubmoduleEntry {
	out, err := Run("submodule", "status")
	if err != nil || out == "" {
		return nil
	}
	var result []SubmoduleEntry
	for _, l := range strings.Split(out, "\n") {
		if len(l) < 2 {
			continue
		}
		status := string(l[0])
		rest := strings.TrimSpace(l[1:])
		parts := strings.Fields(rest)
		if len(parts) < 2 {
			continue
		}
		hash := parts[0]
		path := parts[1]
		desc := ""
		if len(parts) > 2 {
			desc = strings.Trim(strings.Join(parts[2:], " "), "()")
		}
		result = append(result, SubmoduleEntry{
			Status: status,
			Hash:   hash,
			Path:   path,
			Desc:   desc,
		})
	}
	return result
}

// ── Bisect helpers ────────────────────────────────────────────────────────────

// IsBisectInProgress reports whether git bisect is active.
func IsBisectInProgress() bool {
	d := gitDir()
	if d == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(d, "BISECT_LOG"))
	return err == nil
}

// ── OpenBrowser opens a URL in the system default browser. ───────────────────

func OpenBrowser(url string) error {
	var cmd *exec.Cmd
	switch {
	case isWindows():
		cmd = exec.Command("cmd", "/c", "start", "", url)
	case isMac():
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

func isWindows() bool {
	return strings.Contains(strings.ToLower(os.Getenv("OS")), "windows") ||
		os.PathSeparator == '\\'
}

func isMac() bool {
	out, _ := exec.Command("uname").Output()
	return strings.TrimSpace(string(out)) == "Darwin"
}

// ── Multi-directory helpers (used by workspace commands) ──────────────────────

// IsRepoInDir checks if the specified directory is inside a git repository.
func IsRepoInDir(dir string) bool {
	_, err := RunInDir(dir, "rev-parse", "--is-inside-work-tree")
	return err == nil
}

// CurrentBranchInDir returns the active branch name in the specified directory.
func CurrentBranchInDir(dir string) string {
	b, _ := RunInDir(dir, "branch", "--show-current")
	return b
}

// StatusShortInDir returns lines from `git status --short` in the specified directory.
func StatusShortInDir(dir string) []string {
	out, err := RunRaw("-C", dir, "-c", "core.quotePath=false", "status", "--short")
	if err != nil || out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// AheadBehindInDir returns (ahead, behind) commit counts for the specified directory.
func AheadBehindInDir(dir string) (string, string) {
	out, err := RunInDir(dir, "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	if err != nil {
		return "", ""
	}
	parts := strings.Fields(out)
	if len(parts) != 2 {
		return "", ""
	}
	return parts[0], parts[1]
}
