package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/kjhaber/wn/internal/wn"
	"github.com/spf13/cobra"
)

var version = "dev"

type rootFlags struct {
	picker  string
	project string
	global  bool
}

func newRootCmd() *cobra.Command {
	rf := &rootFlags{}
	scopeOpts = wn.TargetOptions{}
	root := &cobra.Command{
		Use:           "wn",
		SilenceErrors: true,
		Short:         "What's Next — local task/work item tracker",
		Long:          `wn is a CLI for tracking work items. Use wn init to create a tracker in the current directory.`,
		Args:          cobra.MaximumNArgs(1),
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if rf.project != "" && rf.global {
				return errors.New("--project and --global cannot be used together")
			}
			scopeOpts = newScopeOpts(rf.project, rf.global)
			mode := ""
			t, err := wn.ResolveTarget(scopeOpts, "")
			if err == nil {
				settings, _ := wn.ReadSettingsInRoot(t.Root)
				mode = settings.Picker
			}
			if cmd.Root().PersistentFlags().Changed("picker") {
				mode = rf.picker
			}
			return wn.SetPickerMode(mode)
		},
		RunE: runCurrent,
	}
	root.Version = version
	root.SetVersionTemplate("wn version {{.Version}}\n")
	root.PersistentFlags().StringVar(&rf.picker, "picker", "", "Picker mode: fzf, numbered, or empty (auto-detect)")
	root.PersistentFlags().StringVarP(&rf.project, "project", "p", "", "Registered project name to operate on")
	root.PersistentFlags().BoolVarP(&rf.global, "global", "g", false, "Search all registered projects")
	root.AddCommand(
		newInitCmd(), newAddCmd(), newRmCmd(), newArchiveCmd(), newEditCmd(), newTagCmd(), newDependCmd(),
		newDoneCmd(), newUndoneCmd(), newStatusCmd(), newClaimCmd(), newReleaseCmd(), newReviewReadyCmd(), newCleanupCmd(),
		newLogCmd(), newShowCmd(), newNextCmd(), newPickCmd(), newMCPCmd(), newDoCmd(), newLaunchCmd(), newWorktreeSetupCmd(),
		newSettingsCmd(), newVerifyCmd(), newExportCmd(), newImportCmd(), newListCmd(), newNoteCmd(), newTUICmd(),
		newPromptCmd(), newRespondCmd(), newSummaryCmd(), newMergeCmd(), newRepoRootCmd(), newProjectCmd(), newMoveCmd(),
	)
	root.CompletionOptions.DisableDefaultCmd = false
	registerCompletions(root)
	return root
}

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, formatCLIError(err))
		os.Exit(1)
	}
}

// formatCLIError renders a command error for stderr. Cobra's own error printing is
// silenced on the root command so each error is printed exactly once, here.
func formatCLIError(err error) string {
	return "Error: " + err.Error()
}
