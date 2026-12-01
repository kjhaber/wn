package wn

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// MoveEndpoint identifies one side of a move. Name is used only in messages.
type MoveEndpoint struct{ Root, Name string }

// MoveOptions controls MoveItem.
type MoveOptions struct{ DropDeps bool }

// MoveResult describes a completed move.
type MoveResult struct {
	NewID       string
	IDChanged   bool
	DroppedDeps []string // ids whose links were removed
}

// moveBeforeDelete is a test hook called just before the source item is deleted.
var moveBeforeDelete func()

// MoveItem moves an item from the src project to the dst project. The id is kept
// unless it already exists in dst. All checks run before the first write.
func MoveItem(src, dst MoveEndpoint, id string, opts MoveOptions) (MoveResult, error) {
	var res MoveResult
	if SameRoot(src.Root, dst.Root) {
		return res, fmt.Errorf("item %s is already in %s", id, dst.Name)
	}
	srcStore, err := NewFileStore(src.Root)
	if err != nil {
		return res, err
	}
	dstStore, err := NewFileStore(dst.Root)
	if err != nil {
		return res, err
	}
	it, err := srcStore.Get(id)
	if err != nil {
		return res, err
	}
	now := time.Now().UTC()
	if IsInProgress(it, now) {
		return res, fmt.Errorf("item %s is claimed; release it before moving", id)
	}
	dependents, err := Dependents(srcStore, id)
	if err != nil {
		return res, err
	}
	linked := append(append([]string{}, it.DependsOn...), dependents...)
	sort.Strings(linked)
	uniq := linked[:0]
	for i, l := range linked {
		if i == 0 || l != linked[i-1] {
			uniq = append(uniq, l)
		}
	}
	linked = uniq
	if len(linked) > 0 && !opts.DropDeps {
		return res, fmt.Errorf("item %s has dependencies (%s); use --drop-deps to unlink and move", id, strings.Join(linked, ", "))
	}

	newID := id
	if _, err := dstStore.Get(id); err == nil {
		if newID, err = GenerateID(dstStore); err != nil {
			return res, err
		}
		res.IDChanged = true
	}
	res.NewID = newID

	cp := *it
	cp.ID = newID
	cp.Updated = now
	if opts.DropDeps {
		cp.DependsOn = []string{}
	}
	cp.Log = append(append([]LogEntry{}, it.Log...), LogEntry{At: now, Kind: "moved", Msg: fmt.Sprintf("from %s to %s", src.Name, dst.Name)})
	if err := dstStore.Put(&cp); err != nil {
		return res, err
	}

	if opts.DropDeps {
		for _, depID := range dependents {
			err := srcStore.UpdateItem(depID, func(d *Item) (*Item, error) {
				kept := d.DependsOn[:0]
				for _, x := range d.DependsOn {
					if x != id {
						kept = append(kept, x)
					}
				}
				d.DependsOn = kept
				d.Updated = now
				d.Log = append(d.Log, LogEntry{At: now, Kind: "dependency_removed", Msg: "moved to " + dst.Name})
				return d, nil
			})
			if err != nil {
				return res, err
			}
		}
		res.DroppedDeps = linked
	}

	if moveBeforeDelete != nil {
		moveBeforeDelete()
	}
	if err := srcStore.Delete(id); err != nil {
		return res, fmt.Errorf("moved copy written to %s:%s but removing %s:%s failed: %v", dst.Name, newID, src.Name, id, err)
	}

	err = WithMetaLock(src.Root, func(m Meta) (Meta, error) {
		if m.CurrentID == id {
			m.CurrentID = ""
		}
		if m.PreviousID == id {
			m.PreviousID = ""
		}
		return m, nil
	})
	return res, err
}
