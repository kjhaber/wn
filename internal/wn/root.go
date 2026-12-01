package wn

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var ErrNoRoot = errors.New("wn root not found: no .wn directory in current or parent directories")

// FindRootForCLI resolves the wn project root for CLI use. Tries in order:
//  1. WN_ROOT env var (set e.g. by agent-orch for subagents)
//  2. Walk up from cwd looking for .wn (via FindRoot, which also checks git worktrees)
func FindRootForCLI() (string, error) {
	if r := os.Getenv("WN_ROOT"); r != "" {
		return FindRootFromDir(r)
	}
	return FindRoot()
}

// findRootViaGitWorktree detects if cwd is a git linked worktree and, if so,
// looks for .wn in the main repo. git rev-parse --git-common-dir returns the
// common .git directory (absolute path when in a worktree), whose parent is
// the main repo root.
func findRootViaGitWorktree() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", ErrNoRoot
	}
	cmd := exec.Command("git", "rev-parse", "--git-common-dir")
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil {
		return "", ErrNoRoot
	}
	gitCommonDir := strings.TrimSpace(string(out))
	if gitCommonDir == "" {
		return "", ErrNoRoot
	}
	if !filepath.IsAbs(gitCommonDir) {
		gitCommonDir = filepath.Join(cwd, gitCommonDir)
	}
	mainRepoRoot := filepath.Dir(gitCommonDir)
	root, err := FindRootFromDir(mainRepoRoot)
	if err != nil {
		return "", ErrNoRoot
	}
	return root, nil
}

// FindRoot walks up from the current directory until it finds a directory
// containing .wn, or hits the user's home. If not found, also checks the git
// common dir (for linked worktrees) so that tools work from any worktree.
// Returns the directory that contains .wn (the project root), or ErrNoRoot.
func FindRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	// Linked worktrees may contain a local .wn (e.g. agent scratch data). Prefer
	// the main checkout's .wn when it exists so the canonical store wins.
	if root, err := findRootMainWhenInLinkedWorktree(dir); err == nil {
		return root, nil
	} else if err != ErrNoRoot {
		return "", err
	}
	root, err := findRootFrom(dir)
	if err == nil {
		return root, nil
	}
	if err != ErrNoRoot {
		return "", err
	}
	return findRootViaGitWorktree()
}

// findRootMainWhenInLinkedWorktree returns the main git checkout's directory if
// cwd is inside a linked worktree (not the primary checkout) and that
// checkout contains .wn. Otherwise ErrNoRoot.
func findRootMainWhenInLinkedWorktree(cwd string) (string, error) {
	cmdTop := exec.Command("git", "rev-parse", "--show-toplevel")
	cmdTop.Dir = cwd
	outTop, err := cmdTop.Output()
	if err != nil {
		return "", ErrNoRoot
	}
	wtTop := strings.TrimSpace(string(outTop))
	if wtTop == "" {
		return "", ErrNoRoot
	}
	if !filepath.IsAbs(wtTop) {
		wtTop = filepath.Join(cwd, wtTop)
	}
	wtTop, err = filepath.Abs(wtTop)
	if err != nil {
		return "", ErrNoRoot
	}
	cmdCommon := exec.Command("git", "rev-parse", "--git-common-dir")
	cmdCommon.Dir = cwd
	outCommon, err := cmdCommon.Output()
	if err != nil {
		return "", ErrNoRoot
	}
	gitCommonDir := strings.TrimSpace(string(outCommon))
	if gitCommonDir == "" {
		return "", ErrNoRoot
	}
	if !filepath.IsAbs(gitCommonDir) {
		gitCommonDir = filepath.Join(cwd, gitCommonDir)
	}
	mainRepoRoot := filepath.Dir(gitCommonDir)
	mainRepoRoot, err = filepath.Abs(mainRepoRoot)
	if err != nil {
		return "", ErrNoRoot
	}
	if pathsEqualForRoot(wtTop, mainRepoRoot) {
		return "", ErrNoRoot
	}
	mainWN := filepath.Join(mainRepoRoot, ".wn")
	info, err := os.Stat(mainWN)
	if err != nil || !info.IsDir() {
		return "", ErrNoRoot
	}
	return mainRepoRoot, nil
}

// SameRoot reports whether two project root paths refer to the same directory,
// resolving symlinks (e.g. /tmp vs /private/tmp on macOS).
func SameRoot(a, b string) bool { return pathsEqualForRoot(a, b) }

func pathsEqualForRoot(a, b string) bool {
	ea, errA := filepath.EvalSymlinks(a)
	eb, errB := filepath.EvalSymlinks(b)
	if errA != nil {
		ea = filepath.Clean(a)
	} else {
		ea = filepath.Clean(ea)
	}
	if errB != nil {
		eb = filepath.Clean(b)
	} else {
		eb = filepath.Clean(eb)
	}
	return ea == eb
}

// FindRootFromDir walks up from the given directory until it finds a directory
// containing .wn, or hits the user's home. Use this when the project root path
// is known (e.g. passed from an MCP client). dir may be the project root or any
// path under it. Returns ErrNoRoot if dir is empty or no .wn is found.
func FindRootFromDir(dir string) (string, error) {
	if dir == "" {
		return "", ErrNoRoot
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return findRootFrom(abs)
}

// GitRepoRoot returns the absolute path to the main git repository root,
// correctly resolving linked git worktrees. In a linked worktree,
// git rev-parse --git-common-dir returns the main .git directory; stripping
// the trailing /.git gives the main repo root. In a normal checkout, it
// returns the root of the current repository.
func GitRepoRoot() (string, error) {
	return GitRepoRootFromDir("")
}

// GitRepoRootFromDir returns the absolute path to the main git repository root
// starting from dir. If dir is empty, uses the current working directory.
func GitRepoRootFromDir(dir string) (string, error) {
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	cmd := exec.Command("git", "rev-parse", "--git-common-dir")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("not a git repository")
	}
	gitCommonDir := strings.TrimSpace(string(out))
	if !filepath.IsAbs(gitCommonDir) {
		gitCommonDir = filepath.Join(dir, gitCommonDir)
	}
	return filepath.Dir(gitCommonDir), nil
}

func findRootFrom(dir string) (string, error) {
	home, _ := os.UserHomeDir()
	for {
		wnPath := filepath.Join(dir, ".wn")
		info, err := os.Stat(wnPath)
		if err == nil && info.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir || (home != "" && dir == home) {
			return "", ErrNoRoot
		}
		dir = parent
	}
}

// ResolveProjectRoot returns the wn project root for dir (which may be the
// root or any path beneath it). In a linked git worktree whose main checkout
// has .wn, the main checkout is returned; otherwise it walks up to find .wn.
func ResolveProjectRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	root, err := findRootMainWhenInLinkedWorktree(abs)
	if err == nil {
		return root, nil
	}
	if !errors.Is(err, ErrNoRoot) {
		return "", err
	}
	return findRootFrom(abs)
}
