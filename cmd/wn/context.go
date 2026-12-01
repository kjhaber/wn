package main

import (
	"errors"
	"os"
	"strings"

	"github.com/kjhaber/wn/internal/wn"
)

// scopeOpts holds the -p/--project and -g/--global scope flags for the current
// invocation. newRootCmd resets it; PersistentPreRunE populates it.
var scopeOpts wn.TargetOptions

// cmdCtx holds the resolved root, store, and settings for a command handler.
// Use newCmdCtx or newCmdCtxForID to construct it.
type cmdCtx struct {
	Root     string
	Settings wn.Settings
	Store    wn.Store
}

// newCmdCtx resolves the project root, opens the file store, and reads
// the effective settings. When rootFlag is non-empty it is used as the root
// directory; otherwise the root is resolved from the scope flags, WN_ROOT,
// and the current directory via wn.ResolveTarget (no id).
func newCmdCtx(rootFlag string) (*cmdCtx, error) {
	if rootFlag != "" {
		root, err := wn.FindRootFromDir(rootFlag)
		if err != nil {
			return nil, err
		}
		return buildCmdCtx(root)
	}
	cc, _, err := newCmdCtxForID("")
	return cc, err
}

// newCmdCtxForID resolves the target for an optional id argument (which may be
// qualified as "<project>:<id>") and returns the context for the resolved root
// plus the bare id ("" if idArg is empty).
func newCmdCtxForID(idArg string) (*cmdCtx, string, error) {
	t, err := wn.ResolveTarget(scopeOpts, idArg)
	if err != nil {
		return nil, "", err
	}
	cc, err := buildCmdCtx(t.Root)
	if err != nil {
		return nil, "", err
	}
	return cc, t.ID, nil
}

var errDifferentProjects = wn.ErrDifferentProjects

// newCmdCtxForIDs resolves several (possibly qualified) id arguments, which
// must all belong to the same project; otherwise it returns an
// "items are in different projects" error before anything is touched. Empty
// strings pass through as "" (meaning "current task") and take the root of the
// non-empty ids; when every id is empty the root comes from newCmdCtx("").
func newCmdCtxForIDs(idArgs []string) (*cmdCtx, []string, error) {
	bare := make([]string, len(idArgs))
	root := ""
	hasEmpty := len(idArgs) == 0
	for i, arg := range idArgs {
		if arg == "" {
			hasEmpty = true
			continue
		}
		t, err := wn.ResolveTarget(scopeOpts, arg)
		if err != nil {
			return nil, nil, err
		}
		if root != "" && !wn.SameRoot(t.Root, root) {
			return nil, nil, errDifferentProjects
		}
		if root == "" {
			root = t.Root
		}
		bare[i] = t.ID
	}
	if root == "" {
		cc, err := newCmdCtx("")
		if err != nil {
			return nil, nil, err
		}
		return cc, bare, nil
	}
	if hasEmpty {
		// Empty ids mean "current task of the in-scope project"; that project
		// must be the same one the other ids resolve to.
		et, err := wn.ResolveTarget(scopeOpts, "")
		if err != nil {
			return nil, nil, err
		}
		if !wn.SameRoot(et.Root, root) {
			return nil, nil, errDifferentProjects
		}
	}
	cc, err := buildCmdCtx(root)
	if err != nil {
		return nil, nil, err
	}
	return cc, bare, nil
}

// resolveRunnerAndID splits launch/do positional args into a runner name and
// work item id and resolves the context for them. With one unqualified arg it
// is a runner if the in-scope settings define it, otherwise an id; outside any
// project a runner-only arg yields wn.ErrNoProjectInScope.
func resolveRunnerAndID(args []string) (cc *cmdCtx, runnerName, workID string, err error) {
	switch len(args) {
	case 2:
		cc, workID, err = newCmdCtxForID(args[1])
		return cc, args[0], workID, err
	case 1:
		if strings.Contains(args[0], ":") {
			cc, workID, err = newCmdCtxForID(args[0])
			return cc, "", workID, err
		}
		cc, err = newCmdCtx("")
		if err == nil {
			if _, ok := cc.Settings.Runners[args[0]]; ok {
				return cc, args[0], "", nil
			}
			return cc, "", args[0], nil
		}
		if !errors.Is(err, wn.ErrNoProjectInScope) {
			return nil, "", "", err
		}
		if us, uerr := wn.ReadSettingsInRoot(""); uerr == nil {
			if _, ok := us.Runners[args[0]]; ok {
				return nil, "", "", err
			}
		}
		cc, workID, err = newCmdCtxForID(args[0])
		return cc, "", workID, err
	default:
		cc, err = newCmdCtx("")
		return cc, "", "", err
	}
}

func buildCmdCtx(root string) (*cmdCtx, error) {
	store, err := wn.NewFileStore(root)
	if err != nil {
		return nil, err
	}
	settings, _ := wn.ReadSettingsInRoot(root)
	return &cmdCtx{Root: root, Settings: settings, Store: store}, nil
}

func newScopeOpts(project string, global bool) wn.TargetOptions {
	return wn.TargetOptions{Project: project, Global: global, Warn: os.Stderr}
}

// scopeCtx is a cmdCtx that may span all registered projects. A non-nil Multi
// means global scope: Store is Multi, Root is "", and Settings are the
// user-level settings.
type scopeCtx struct {
	*cmdCtx
	Multi *wn.MultiStore
}

// newScopeCtx resolves the scope for commands that can aggregate across
// projects. When no single project is in scope it builds a global context over
// the registry (skipped projects warn on stderr).
func newScopeCtx() (*scopeCtx, error) {
	t, err := wn.ResolveTarget(scopeOpts, "")
	if err == nil {
		cc, err := buildCmdCtx(t.Root)
		if err != nil {
			return nil, err
		}
		return &scopeCtx{cmdCtx: cc}, nil
	}
	if !errors.Is(err, wn.ErrNoProjectInScope) {
		return nil, err
	}
	reg, err := wn.LoadRegistry()
	if err != nil {
		return nil, err
	}
	multi, err := wn.NewMultiStore(reg, os.Stderr)
	if err != nil {
		return nil, err
	}
	settings, _ := wn.ReadSettingsInRoot("")
	return &scopeCtx{cmdCtx: &cmdCtx{Root: "", Settings: settings, Store: multi}, Multi: multi}, nil
}
