package main

import (
	"strings"

	"github.com/kjhaber/wn/internal/wn"
	"github.com/spf13/cobra"
)

// completionScope reads -p/-g from the command's flags. PersistentPreRunE does
// not run during shell completion, so scopeOpts cannot be relied on.
func completionScope(cmd *cobra.Command) (project string, global bool) {
	if f := cmd.Flags().Lookup("project"); f != nil {
		project = f.Value.String()
	}
	if f := cmd.Flags().Lookup("global"); f != nil {
		global = f.Value.String() == "true"
	}
	return project, global
}

func undoneCandidates(root, prefix, toComplete string) []string {
	store, err := wn.NewFileStore(root)
	if err != nil {
		return nil
	}
	items, err := wn.ListableUndoneItems(store)
	if err != nil {
		return nil
	}
	var out []string
	for _, it := range items {
		c := prefix + it.ID + "\t" + wn.FirstLine(it.Description)
		if strings.HasPrefix(prefix+it.ID, toComplete) {
			out = append(out, c)
		}
	}
	return out
}

// completeProjectNames completes registered project names with status ok.
func completeProjectNames(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	reg, err := wn.LoadRegistry()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, ps := range reg.List() {
		if ps.Status == "ok" && strings.HasPrefix(ps.Name, toComplete) {
			out = append(out, ps.Name)
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

// completeItemIDs completes undone item ids: proj:id when toComplete has a
// colon or scope is global, bare ids in project scope.
func completeItemIDs(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	const dir = cobra.ShellCompDirectiveNoFileComp
	reg, err := wn.LoadRegistry()
	if err != nil {
		reg = &wn.Registry{Projects: map[string]wn.RegistryEntry{}}
	}
	if proj, _, ok := wn.SplitQualifiedID(toComplete); ok {
		root, err := reg.AvailableRoot(proj)
		if err != nil {
			return nil, dir
		}
		return undoneCandidates(root, proj+":", toComplete), dir
	}
	project, global := completionScope(cmd)
	if project != "" {
		root, err := reg.AvailableRoot(project)
		if err != nil {
			return nil, dir
		}
		return undoneCandidates(root, "", toComplete), dir
	}
	if !global {
		if root, err := wn.FindRootForCLI(); err == nil {
			return undoneCandidates(root, "", toComplete), dir
		}
	}
	var out []string
	for _, ps := range reg.List() {
		if ps.Status == "ok" {
			out = append(out, undoneCandidates(ps.Path, ps.Name+":", toComplete)...)
		}
	}
	return out, dir
}

// completeLaunchArgs completes launch's and do's [runner] [id]: ids for the second
// argument, or for the first when it looks like a qualified id.
func completeLaunchArgs(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) == 1 || strings.Contains(toComplete, ":") {
		return completeItemIDs(cmd, args, toComplete)
	}
	return nil, cobra.ShellCompDirectiveNoFileComp
}

func completeMoveArgs(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	switch len(args) {
	case 0:
		return completeItemIDs(cmd, args, toComplete)
	case 1:
		return completeProjectNames(cmd, args, toComplete)
	}
	return nil, cobra.ShellCompDirectiveNoFileComp
}

// registerCompletions wires shell completion for project names and item ids.
// Commands are looked up by name; missing ones are skipped.
func registerCompletions(root *cobra.Command) {
	_ = root.RegisterFlagCompletionFunc("project", completeProjectNames)
	find := func(name string) *cobra.Command {
		for _, c := range root.Commands() {
			if c.Name() == name {
				return c
			}
		}
		return nil
	}
	for _, name := range []string{"show", "done", "undone", "claim", "release", "log", "rm", "pick", "edit", "worktree"} {
		if c := find(name); c != nil {
			c.ValidArgsFunction = completeItemIDs
		}
	}
	for _, name := range []string{"launch", "do"} {
		if c := find(name); c != nil {
			c.ValidArgsFunction = completeLaunchArgs
		}
	}
	if c := find("move"); c != nil {
		c.ValidArgsFunction = completeMoveArgs
	}
}
