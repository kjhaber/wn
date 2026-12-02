package wn

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

func moveSetup(t *testing.T) (sr, dr string, s, d Store) {
	t.Helper()
	sr, dr = t.TempDir(), t.TempDir()
	for _, r := range []string{sr, dr} {
		if err := InitRoot(r); err != nil {
			t.Fatal(err)
		}
	}
	var err error
	if s, err = NewFileStore(sr); err != nil {
		t.Fatal(err)
	}
	if d, err = NewFileStore(dr); err != nil {
		t.Fatal(err)
	}
	return
}

func moveItemFixture(id string, deps ...string) *Item {
	then := time.Now().UTC().Add(-time.Hour)
	return &Item{
		ID: id, Description: "thing " + id, Created: then, Updated: then,
		Tags: []string{"a", "b"}, DependsOn: deps,
		Notes: []Note{{Name: "n1", Body: "body", Created: then}},
		Log:   []LogEntry{{At: then, Kind: "created"}},
	}
}

func TestMoveKeepsID(t *testing.T) {
	sr, dr, s, d := moveSetup(t)
	orig := moveItemFixture("aa1111")
	_ = s.Put(orig)
	res, err := MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{dr, "d"}, "aa1111", MoveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.NewID != "aa1111" || res.IDChanged {
		t.Errorf("res = %+v", res)
	}
	if _, err := s.Get("aa1111"); err == nil {
		t.Error("item still in source")
	}
	got, err := d.Get("aa1111")
	if err != nil {
		t.Fatal(err)
	}
	if got.Description != orig.Description || !got.Created.Equal(orig.Created) ||
		strings.Join(got.Tags, ",") != "a,b" || len(got.Notes) != 1 || got.Notes[0].Body != "body" {
		t.Errorf("fields not preserved: %+v", got)
	}
	if !got.Updated.After(orig.Updated) {
		t.Error("Updated did not advance")
	}
	last := got.Log[len(got.Log)-1]
	if last.Kind != "moved" || last.Msg != "from s to d" {
		t.Errorf("last log = %+v", last)
	}
}

func TestMoveIDCollision(t *testing.T) {
	sr, dr, s, d := moveSetup(t)
	_ = s.Put(moveItemFixture("aa1111"))
	other := moveItemFixture("aa1111")
	other.Description = "dst original"
	_ = d.Put(other)
	res, err := MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{dr, "d"}, "aa1111", MoveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IDChanged || res.NewID == "aa1111" || !regexp.MustCompile(`^[0-9a-f]{6}$`).MatchString(res.NewID) {
		t.Errorf("res = %+v", res)
	}
	o, _ := d.Get("aa1111")
	if o.Description != "dst original" {
		t.Error("dst original modified")
	}
	m, err := d.Get(res.NewID)
	if err != nil || m.ID != res.NewID || m.Description != "thing aa1111" {
		t.Errorf("moved = %+v, %v", m, err)
	}
}

func TestMoveClearsSourceCurrent(t *testing.T) {
	sr, dr, s, _ := moveSetup(t)
	_ = s.Put(moveItemFixture("aa1111"))
	setMeta := func(root string, m Meta) {
		if err := WithMetaLock(root, func(Meta) (Meta, error) { return m, nil }); err != nil {
			t.Fatal(err)
		}
	}
	setMeta(sr, Meta{CurrentID: "aa1111"})
	setMeta(dr, Meta{CurrentID: "zz9999", PreviousID: "aa1111"})
	if _, err := MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{dr, "d"}, "aa1111", MoveOptions{}); err != nil {
		t.Fatal(err)
	}
	sm, _ := ReadMeta(sr)
	if sm.CurrentID != "" {
		t.Errorf("src meta = %+v", sm)
	}
	dm, _ := ReadMeta(dr)
	if dm.CurrentID != "zz9999" || dm.PreviousID != "aa1111" {
		t.Errorf("dst meta changed: %+v", dm)
	}
}

func TestMoveClearsSourcePrevious(t *testing.T) {
	sr, dr, s, _ := moveSetup(t)
	_ = s.Put(moveItemFixture("aa1111"))
	_ = WithMetaLock(sr, func(Meta) (Meta, error) { return Meta{CurrentID: "other", PreviousID: "aa1111"}, nil })
	if _, err := MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{dr, "d"}, "aa1111", MoveOptions{}); err != nil {
		t.Fatal(err)
	}
	sm, _ := ReadMeta(sr)
	if sm.PreviousID != "" || sm.CurrentID != "other" {
		t.Errorf("src meta = %+v", sm)
	}
}

func TestMoveSameProjectErrors(t *testing.T) {
	sr, _, s, _ := moveSetup(t)
	_ = s.Put(moveItemFixture("aa1111"))
	_, err := MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{sr, "d"}, "aa1111", MoveOptions{})
	if err == nil || err.Error() != "item aa1111 is already in d" {
		t.Errorf("err = %v", err)
	}
}

func TestMoveClaimedErrors(t *testing.T) {
	sr, dr, s, d := moveSetup(t)
	it := moveItemFixture("aa1111")
	it.InProgressUntil = time.Now().Add(time.Hour)
	_ = s.Put(it)
	_, err := MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{dr, "d"}, "aa1111", MoveOptions{})
	if err == nil || err.Error() != "item aa1111 is claimed; release it before moving" {
		t.Errorf("err = %v", err)
	}
	if _, err := s.Get("aa1111"); err != nil {
		t.Error("source item removed")
	}
	if l, _ := d.List(); len(l) != 0 {
		t.Error("dst written")
	}
}

func moveDepsSetup(t *testing.T) (sr, dr string, s, d Store) {
	sr, dr, s, d = moveSetup(t)
	_ = s.Put(moveItemFixture("aa1111", "x"))
	_ = s.Put(moveItemFixture("x"))
	_ = s.Put(moveItemFixture("y", "aa1111"))
	return
}

func TestMoveWithDepsRefused(t *testing.T) {
	sr, dr, s, d := moveDepsSetup(t)
	_, err := MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{dr, "d"}, "aa1111", MoveOptions{})
	want := "item aa1111 has dependencies (x, y); use --drop-deps to unlink and move"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v", err)
	}
	if l, _ := d.List(); len(l) != 0 {
		t.Error("dst written")
	}
	y, _ := s.Get("y")
	if len(y.DependsOn) != 1 {
		t.Error("source modified")
	}
}

func TestMoveDropDeps(t *testing.T) {
	sr, dr, s, d := moveDepsSetup(t)
	res, err := MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{dr, "d"}, "aa1111", MoveOptions{DropDeps: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(res.DroppedDeps, ",") != "x,y" {
		t.Errorf("DroppedDeps = %v", res.DroppedDeps)
	}
	m, _ := d.Get("aa1111")
	if len(m.DependsOn) != 0 {
		t.Errorf("moved deps = %v", m.DependsOn)
	}
	y, _ := s.Get("y")
	for _, dep := range y.DependsOn {
		if dep == "aa1111" {
			t.Error("y still depends on moved item")
		}
	}
	last := y.Log[len(y.Log)-1]
	if last.Kind != "dependency_removed" || last.Msg != "moved to d" {
		t.Errorf("y last log = %+v", last)
	}
	if _, err := s.Get("aa1111"); err == nil {
		t.Error("source item still exists after move")
	}
	x, err := s.Get("x")
	if err != nil {
		t.Fatalf("x missing: %v", err)
	}
	if len(x.DependsOn) != 0 || len(x.Log) != 1 || x.Log[0].Kind != "created" {
		t.Errorf("x was modified: %+v", x)
	}
}

func TestMoveDropDepsWithCollision(t *testing.T) {
	sr, dr, s, d := moveDepsSetup(t)
	other := moveItemFixture("aa1111")
	other.Description = "dst original"
	_ = d.Put(other)
	res, err := MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{dr, "d"}, "aa1111", MoveOptions{DropDeps: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IDChanged || res.NewID == "aa1111" {
		t.Fatalf("res = %+v", res)
	}
	if strings.Join(res.DroppedDeps, ",") != "x,y" {
		t.Errorf("DroppedDeps = %v", res.DroppedDeps)
	}
	o, _ := d.Get("aa1111")
	if o.Description != "dst original" {
		t.Error("dst original modified")
	}
	m, err := d.Get(res.NewID)
	if err != nil || len(m.DependsOn) != 0 || m.Description != "thing aa1111" {
		t.Errorf("moved = %+v, %v", m, err)
	}
	y, _ := s.Get("y")
	for _, dep := range y.DependsOn {
		if dep == "aa1111" {
			t.Error("y still depends on moved item")
		}
	}
	if _, err := s.Get("aa1111"); err == nil {
		t.Error("source item still exists")
	}
}

func TestMoveDropDepsNoLinks(t *testing.T) {
	sr, dr, s, d := moveSetup(t)
	_ = s.Put(moveItemFixture("aa1111"))
	res, err := MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{dr, "d"}, "aa1111", MoveOptions{DropDeps: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.DroppedDeps) != 0 {
		t.Errorf("DroppedDeps = %v, want empty", res.DroppedDeps)
	}
	if _, err := d.Get("aa1111"); err != nil {
		t.Errorf("dst missing: %v", err)
	}
	if _, err := s.Get("aa1111"); err == nil {
		t.Error("source item still exists")
	}
}

func TestMoveDeleteFailureReportsDuplicate(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("chmod semantics differ on Windows / as root")
	}
	sr, dr, s, d := moveSetup(t)
	_ = s.Put(moveItemFixture("aa1111"))
	itemsDir := filepath.Join(sr, ".wn", "items")
	moveBeforeDelete = func() { _ = os.Chmod(itemsDir, 0555) }
	t.Cleanup(func() {
		moveBeforeDelete = nil
		_ = os.Chmod(itemsDir, 0755)
	})
	_, err := MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{dr, "d"}, "aa1111", MoveOptions{})
	if err == nil || !strings.HasPrefix(err.Error(), "moved copy written to d:aa1111 but removing s:aa1111 failed:") {
		t.Fatalf("err = %v", err)
	}
	if _, err := d.Get("aa1111"); err != nil {
		t.Error("dst copy missing")
	}
}

func TestMoveSentinelErrors(t *testing.T) {
	sr, dr, s, _ := moveSetup(t)
	_ = s.Put(moveItemFixture("aa1111", "x"))
	_ = s.Put(moveItemFixture("x"))
	_, err := MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{dr, "d"}, "aa1111", MoveOptions{})
	if !errors.Is(err, ErrMoveHasDeps) {
		t.Errorf("deps err = %v", err)
	}
	_ = s.Put(moveItemFixture("cc3333"))
	cl, _ := s.Get("cc3333")
	cl.InProgressUntil = time.Now().UTC().Add(time.Hour)
	if err := s.Put(cl); err != nil {
		t.Fatal(err)
	}
	_, err = MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{dr, "d"}, "cc3333", MoveOptions{})
	if !errors.Is(err, ErrMoveClaimed) {
		t.Errorf("claimed err = %v", err)
	}
}

func TestMoveUnlinkFailureReportsPartial(t *testing.T) {
	sr, dr, s, d := moveDepsSetup(t)
	moveBeforeUnlink = func() error { return errors.New("boom") }
	t.Cleanup(func() { moveBeforeUnlink = nil })
	_, err := MoveItem(MoveEndpoint{sr, "s"}, MoveEndpoint{dr, "d"}, "aa1111", MoveOptions{DropDeps: true})
	want := "moved copy written to d:aa1111 but unlinking dependents in s failed: boom; s:aa1111 still exists"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if !errors.Is(err, ErrMovePartial) {
		t.Error("not ErrMovePartial")
	}
	if _, err := d.Get("aa1111"); err != nil {
		t.Error("dst copy missing")
	}
	if _, err := s.Get("aa1111"); err != nil {
		t.Error("src missing")
	}
}
