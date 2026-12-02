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
	var setDefault bool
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
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "registered %s → %s\n", added, root); err != nil {
				return err
			}
			if setDefault {
				if err := wn.SetUserDefaultProject(added); err != nil {
					return err
				}
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "set %s as default_project\n", added)
				return err
			}
			return nil
		},
		SilenceUsage: true,
	}
	cmd.Flags().StringVar(&name, "name", "", "Project name (default: derived from directory name)")
	cmd.Flags().BoolVar(&setDefault, "default", false, "Also set this project as default_project")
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
			settings, err := wn.ReadSettings()
			if err != nil {
				return err
			}
			wasDefault := settings.DefaultProject == args[0]
			if err := reg.Remove(args[0]); err != nil {
				return err
			}
			if err := wn.SaveRegistry(reg); err != nil {
				return err
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "removed %s\n", args[0]); err != nil {
				return err
			}
			if wasDefault {
				if err := wn.ClearUserDefaultProject(); err != nil {
					return err
				}
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "note: %s was the default project; global capture will recreate an inbox\n", args[0])
				return err
			}
			return nil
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
			def := ""
			if settings, err := wn.ReadSettings(); err != nil {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "wn: could not read settings: %v\n", err)
			} else {
				def = settings.DefaultProject
			}
			out := cmd.OutOrStdout()
			if asJSON {
				rows := make([]projectRow, 0, len(list))
				for _, p := range list {
					rows = append(rows, projectRow{ProjectStatus: p, Default: p.Name == def})
				}
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(rows)
			}
			if len(list) == 0 {
				_, err := fmt.Fprintln(out, "no projects registered; use 'wn project add [path]'")
				return err
			}
			tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			for _, p := range list {
				name := p.Name
				if name == def {
					name += "*"
				}
				_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", name, p.Path, p.Status)
			}
			return tw.Flush()
		},
		SilenceUsage: true,
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output as JSON")
	return cmd
}

// projectRow is the JSON shape of a `wn project list` entry.
type projectRow struct {
	wn.ProjectStatus
	Default bool `json:"default,omitempty"`
}
