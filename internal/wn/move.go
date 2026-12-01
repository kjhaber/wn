package wn

import (
	"errors"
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

// Sentinel errors returned (via errors.Is) by MoveItem.
var (
	ErrMoveHasDeps = errors.New("item has dependencies")
	ErrMoveClaimed = errors.New("item is claimed")
	// ErrMovePartial means the destination copy was written but the source was not fully cleaned up.
	ErrMovePartial = errors.New("move partially completed")
)

// moveError carries the exact user-facing text while matching a sentinel.
type moveError struct {
	kind   error
	msg    string
	linked []string
}

// MoveLinkedIDs returns the sorted dependency/dependent ids behind an ErrMoveHasDeps error.
func MoveLinkedIDs(err error) []string {
	var me *moveError
	if errors.As(err, &me) {
		return me.linked
	}
	return nil
}

func (e *moveError) Error() string   { return e.msg }
func (e *moveError) Is(t error) bool { return t == e.kind }

// moveBeforeUnlink is a test hook called before each dependent unlink; a non-nil return fails it.
var moveBeforeUnlink func() error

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
		return res, &moveError{ErrMoveClaimed, fmt.Sprintf("item %s is claimed; release it before moving", id), nil}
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
		return res, &moveError{ErrMoveHasDeps, fmt.Sprintf("item %s has dependencies (%s); use --drop-deps to unlink and move", id, strings.Join(linked, ", ")), linked}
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
			var err error
			if moveBeforeUnlink != nil {
				err = moveBeforeUnlink()
			}
			if err == nil {
				err = srcStore.UpdateItem(depID, func(d *Item) (*Item, error) {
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
			}
			if err != nil {
				return res, &moveError{ErrMovePartial, fmt.Sprintf("moved copy written to %s:%s but unlinking dependents in %s failed: %v; %s:%s still exists", dst.Name, newID, src.Name, err, src.Name, id), nil}
			}
		}
		res.DroppedDeps = linked
	}

	if moveBeforeDelete != nil {
		moveBeforeDelete()
	}
	if err := srcStore.Delete(id); err != nil {
		return res, &moveError{ErrMovePartial, fmt.Sprintf("moved copy written to %s:%s but removing %s:%s failed: %v", dst.Name, newID, src.Name, id, err), nil}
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
