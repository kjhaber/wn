package main

import (
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/kjhaber/wn/internal/wn"
	"github.com/spf13/cobra"
)

func newProjectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Manage the registry of wn projects",
	}
	cmd.AddCommand(newProjectAddCmd(), newProjectRmCmd(), newProjectListCmd())
	return cmd
}

func newProjectAddCmd() *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   "add [path]",
		Short: "Register a project (default: the project containing the current directory)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var dir string
			if len(args) == 1 {
				dir = args[0]
			} else {
				cwd, err := os.Getwd()
				if err != nil {
					return err
				}
				dir = cwd
			}
			reg, err := wn.LoadRegistry()
			if err != nil {
				return err
			}
			added, root, err := reg.Add(name, dir)
			if err != nil {
				return err
			}
			if err := wn.SaveRegistry(reg); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "registered %s → %s\n", added, root)
			return err
		},
		SilenceUsage: true,
	}
	cmd.Flags().StringVar(&name, "name", "", "Project name (default: derived from directory name)")
	return cmd
}

func newProjectRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <name>",
		Short: "Unregister a project (does not touch its files)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			reg, err := wn.LoadRegistry()
			if err != nil {
				return err
			}
			if err := reg.Remove(args[0]); err != nil {
				return err
			}
			if err := wn.SaveRegistry(reg); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "removed %s\n", args[0])
			return err
		},
		SilenceUsage: true,
	}
}

func newProjectListCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List registered projects",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			reg, err := wn.LoadRegistry()
			if err != nil {
				return err
			}
			list := reg.List()
			out := cmd.OutOrStdout()
			if asJSON {
				if list == nil {
					list = []wn.ProjectStatus{}
				}
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(list)
			}
			if len(list) == 0 {
				_, err := fmt.Fprintln(out, "no projects registered; use 'wn project add [path]'")
				return err
			}
			tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			for _, p := range list {
				_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", p.Name, p.Path, p.Status)
			}
			return tw.Flush()
		},
		SilenceUsage: true,
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output as JSON")
	return cmd
}
