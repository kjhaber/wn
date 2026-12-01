package main

import (
	"os"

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
