package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/kjhaber/wn/internal/wn"
	"github.com/spf13/cobra"
)

type addFlags struct {
	message string
	tags    []string
}

func newAddCmd() *cobra.Command {
	flags := &addFlags{}
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a work item",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAdd(cmd, args, flags)
		},
	}
	cmd.Flags().StringVarP(&flags.message, "message", "m", "", "Description of the work item")
	cmd.Flags().StringSliceVarP(&flags.tags, "tag", "t", nil, "Tag (repeatable)")
	return cmd
}

func runAdd(cmd *cobra.Command, args []string, flags *addFlags) error {
	msg := flags.message
	if msg == "" {
		var err error
		msg, err = wn.EditWithEditor("")
		if err != nil {
			return err
		}
		if msg == "" {
			return fmt.Errorf("empty description")
		}
	}
	cc, project, err := addTargetCtx()
	if err != nil {
		return err
	}
	id, err := wn.GenerateID(cc.Store)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	item := &wn.Item{
		ID:          id,
		Description: msg,
		Created:     now,
		Updated:     now,
		Tags:        flags.tags,
		DependsOn:   nil,
		Log:         []wn.LogEntry{{At: now, Kind: "created"}},
	}
	if err := cc.Store.Put(item); err != nil {
		return err
	}
	if err := wn.WithMetaLock(cc.Root, func(m wn.Meta) (wn.Meta, error) {
		m.CurrentID = id
		return m, nil
	}); err != nil {
		return err
	}
	if project != "" {
		fmt.Printf("added entry %s:%s\n", project, id)
	} else {
		fmt.Printf("added entry %s\n", id)
	}
	return nil
}

// addTargetCtx resolves where "wn add" writes. When no project is in scope it falls
// back to the default project (bootstrapping the inbox if needed). The returned
// project name is non-empty when the destination differs from the cwd project, so
// the output id should be qualified.
func addTargetCtx() (*cmdCtx, string, error) {
	t, err := wn.ResolveTarget(scopeOpts, "")
	name, root := t.Project, t.Root
	if err != nil {
		if !errors.Is(err, wn.ErrNoProjectInScope) && !errors.Is(err, wn.ErrNoRoot) {
			return nil, "", err
		}
		dp, derr := wn.ResolveDefaultProject()
		if derr != nil {
			return nil, "", derr
		}
		if dp.Created {
			_, _ = fmt.Fprintf(os.Stderr, "created inbox project at %s and set it as default_project (change with 'wn settings set default_project <name>')\n", dp.Root)
		}
		name, root = dp.Name, dp.Root
	}
	cc, err := buildCmdCtx(root)
	if err != nil {
		return nil, "", err
	}
	if cwdRoot, cerr := wn.FindRootForCLI(); cerr == nil && wn.SameRoot(cwdRoot, root) {
		return cc, "", nil
	}
	if name == "" {
		return cc, "", nil
	}
	return cc, name, nil
}
