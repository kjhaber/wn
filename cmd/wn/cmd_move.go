package main

import (
	"fmt"
	"strings"

	"github.com/kjhaber/wn/internal/wn"
	"github.com/spf13/cobra"
)

func newMoveCmd() *cobra.Command {
	var dropDeps bool
	cmd := &cobra.Command{
		Use:   "move <id> <project>",
		Short: "Move a work item to another registered project",
		Long: `Move a work item to another registered project. The id may be qualified
(<project>:<id>) or bare (auto-global outside a project).

The id is kept unless it already exists in the destination, in which case a new
id is assigned. Claimed items cannot be moved. Items with dependencies (or
dependents) are refused unless --drop-deps is given, which unlinks them first.
Notes such as duplicate-of, wn:branch and wn:commit are not rewritten.`,
		Args:         cobra.ExactArgs(2),
		RunE:         runMove(&dropDeps),
		SilenceUsage: true,
	}
	cmd.Flags().BoolVar(&dropDeps, "drop-deps", false, "Unlink dependencies and dependents before moving")
	return cmd
}

func runMove(dropDeps *bool) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		cc, id, err := newCmdCtxForID(args[0])
		if err != nil {
			return err
		}
		reg, err := wn.LoadRegistry()
		if err != nil {
			return err
		}
		dstName := args[1]
		dstRoot, err := reg.AvailableRoot(dstName)
		if err != nil {
			return err
		}
		srcName := reg.NameForRoot(cc.Root)
		if srcName == "" {
			srcName = cc.Root
		}
		res, err := wn.MoveItem(
			wn.MoveEndpoint{Root: cc.Root, Name: srcName},
			wn.MoveEndpoint{Root: dstRoot, Name: dstName},
			id, wn.MoveOptions{DropDeps: *dropDeps})
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		_, _ = fmt.Fprintf(out, "moved %s:%s → %s:%s\n", srcName, id, dstName, res.NewID)
		if res.IDChanged {
			_, _ = fmt.Fprintf(out, "id changed: %s already exists in %s\n", id, dstName)
		}
		if len(res.DroppedDeps) > 0 {
			_, _ = fmt.Fprintf(out, "unlinked: %s\n", strings.Join(res.DroppedDeps, ", "))
		}
		return nil
	}
}
