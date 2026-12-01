package main

import (
	"fmt"

	"github.com/kjhaber/wn/internal/wn"
	"github.com/spf13/cobra"
)

// defaultShowFields is the built-in default for bare 'wn [id]' and 'wn show [id]'
// when no --fields flag is given and settings.Show.DefaultFields is empty.
const defaultShowFields = "title,body,deps,notes"

func runCurrent(cmd *cobra.Command, args []string) error {
	explicitID := ""
	if len(args) > 0 {
		explicitID = args[0]
	}
	cc, bareID, err := newCmdCtxForID(explicitID)
	if err != nil {
		return err
	}
	root := cc.Root
	meta, err := wn.ReadMeta(root)
	if err != nil {
		return err
	}
	var id string
	if explicitID != "" {
		id = bareID
	} else {
		if meta.CurrentID == "" {
			fmt.Println("No current task. Use 'wn pick' to choose one or 'wn next' to advance.")
			return nil
		}
		id = meta.CurrentID
	}
	store, err := wn.NewFileStore(root)
	if err != nil {
		return err
	}
	item, err := store.Get(id)
	if err != nil {
		if len(args) == 0 {
			fmt.Printf("Current task ID %s not found. Use 'wn pick' to choose one.\n", id)
			return nil
		}
		return fmt.Errorf("item %s not found", id)
	}
	settings, _ := wn.ReadSettingsInRoot(root)
	fields := resolveShowFields(false, "", settings)
	return renderItemHuman(item, fields, store)
}
