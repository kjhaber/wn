package wn

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func setupMulti(t *testing.T) (*MultiStore, string, string) {
	t.Helper()
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	aRoot, bRoot := t.TempDir(), t.TempDir()
	for _, r := range []string{aRoot, bRoot} {
		if err := InitRoot(r); err != nil {
			t.Fatal(err)
		}
	}
	reg := &Registry{}
	if _, _, err := reg.Add("a", aRoot); err != nil {
		t.Fatal(err)
	}
	if _, _, err := reg.Add("b", bRoot); err != nil {
		t.Fatal(err)
	}
	if err := SaveRegistry(reg); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	put := func(root string, it *Item) {
		s, err := NewFileStore(root)
		if err != nil {
			t.Fatal(err)
		}
		it.Created, it.Updated = now, now
		if err := s.Put(it); err != nil {
			t.Fatal(err)
		}
	}
	put(aRoot, &Item{ID: "abc123", Description: "a1"})
	put(aRoot, &Item{ID: "def456", Description: "a2", DependsOn: []string{"abc123"}})
	put(bRoot, &Item{ID: "abc123", Description: "b1"})
	m, err := NewMultiStore(reg, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	return m, aRoot, bRoot
}

func listIDs(items []*Item) []string {
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	return ids
}

func TestMultiStoreListQualifiesIDs(t *testing.T) {
	m, _, _ := setupMulti(t)
	items, err := m.List()
	if err != nil {
		t.Fatal(err)
	}
	got := listIDs(items)
	want := []string{"a:abc123", "a:def456", "b:abc123"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
}

func TestMultiStoreListQualifiesDeps(t *testing.T) {
	m, _, _ := setupMulti(t)
	items, _ := m.List()
	var def *Item
	for _, it := range items {
		if it.ID == "a:def456" {
			def = it
		}
	}
	if def == nil || !reflect.DeepEqual(def.DependsOn, []string{"a:abc123"}) {
		t.Fatalf("def = %+v", def)
	}
	if !BlockedSet(items)["a:def456"] {
		t.Error("a:def456 should be blocked")
	}
}

func TestMultiStoreGet(t *testing.T) {
	m, _, _ := setupMulti(t)
	it, err := m.Get("b:abc123")
	if err != nil {
		t.Fatal(err)
	}
	if it.ID != "b:abc123" || it.Description != "b1" {
		t.Errorf("got %+v", it)
	}
	_, err = m.Get("abc123")
	if err == nil || err.Error() != "multistore requires qualified id: abc123" {
		t.Errorf("bare err = %v", err)
	}
	if _, err := m.Get("zz:abc123"); err == nil {
		t.Error("expected error for unknown project")
	}
}

func TestMultiStoreUpdateItemRoutesAndStrips(t *testing.T) {
	m, aRoot, bRoot := setupMulti(t)
	err := m.UpdateItem("a:def456", func(it *Item) (*Item, error) {
		if it.ID != "a:def456" || !reflect.DeepEqual(it.DependsOn, []string{"a:abc123"}) {
			t.Errorf("callback saw %+v", it)
		}
		it.Description = "x"
		return it, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	as, _ := NewFileStore(aRoot)
	got, err := as.Get("def456")
	if err != nil {
		t.Fatal(err)
	}
	if got.Description != "x" || got.ID != "def456" || !reflect.DeepEqual(got.DependsOn, []string{"abc123"}) {
		t.Errorf("stored = %+v", got)
	}
	bs, _ := NewFileStore(bRoot)
	b, _ := bs.Get("abc123")
	if b.Description != "b1" {
		t.Errorf("b changed: %+v", b)
	}
}

func TestMultiStorePutAndDelete(t *testing.T) {
	m, _, bRoot := setupMulti(t)
	now := time.Now().UTC()
	if err := m.Put(&Item{ID: "b:fff000", Description: "n", Created: now, Updated: now}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(bRoot, ".wn", "items", "fff000.json")); err != nil {
		t.Fatalf("not in b: %v", err)
	}
	if err := m.Delete("b:fff000"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(bRoot, ".wn", "items", "fff000.json")); !os.IsNotExist(err) {
		t.Errorf("still present: %v", err)
	}
	if err := m.Put(&Item{ID: "fff000"}); err == nil {
		t.Error("bare Put should error")
	}
}

func TestMultiStoreRejectsCrossProjectDep(t *testing.T) {
	m, aRoot, _ := setupMulti(t)
	err := m.Put(&Item{ID: "a:fff111", DependsOn: []string{"b:abc123"}})
	if !errors.Is(err, ErrDifferentProjects) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(aRoot, ".wn", "items", "fff111.json")); !os.IsNotExist(err) {
		t.Errorf("item written: %v", err)
	}
}

func TestMultiStoreSameBareIDDistinct(t *testing.T) {
	m, _, _ := setupMulti(t)
	err := m.UpdateItem("a:abc123", func(it *Item) (*Item, error) {
		it.Description = "A"
		return it, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.Get("b:abc123")
	if err != nil || b.Description != "b1" {
		t.Errorf("b = %+v, %v", b, err)
	}
}

func TestMultiStoreSkipsMissing(t *testing.T) {
	_, _, bRoot := setupMulti(t)
	cRoot := t.TempDir()
	if err := InitRoot(cRoot); err != nil {
		t.Fatal(err)
	}
	reg, err := LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := reg.Add("c", cRoot); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(cRoot, ".wn")); err != nil {
		t.Fatal(err)
	}
	var warn bytes.Buffer
	m, err := NewMultiStore(reg, &warn)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warn.String(), "wn: skipping project c:") {
		t.Errorf("warn = %q", warn.String())
	}
	if !reflect.DeepEqual(m.Projects(), []string{"a", "b"}) {
		t.Errorf("projects = %v", m.Projects())
	}
	if !reflect.DeepEqual(m.Skipped(), []string{"c"}) {
		t.Errorf("skipped = %v", m.Skipped())
	}

	warn.Reset()
	if err := os.RemoveAll(filepath.Join(bRoot, ".wn")); err != nil {
		t.Fatal(err)
	}
	items, err := m.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if ItemProject(it) != "a" {
			t.Errorf("unexpected item %s", it.ID)
		}
	}
	if len(items) != 2 {
		t.Errorf("len = %d", len(items))
	}
	if !strings.Contains(warn.String(), "wn: skipping project b:") {
		t.Errorf("warn = %q", warn.String())
	}
	if !reflect.DeepEqual(m.Skipped(), []string{"b", "c"}) {
		t.Errorf("skipped = %v", m.Skipped())
	}
}

func TestMultiStoreRootFor(t *testing.T) {
	m, _, bRoot := setupMulti(t)
	root, proj, id, err := m.RootFor("b:abc123")
	if err != nil || root != bRoot || proj != "b" || id != "abc123" {
		t.Errorf("got %q %q %q %v", root, proj, id, err)
	}
	if _, _, _, err := m.RootFor("abc123"); err == nil || err.Error() != "multistore requires qualified id: abc123" {
		t.Errorf("err = %v", err)
	}
}

func TestItemProject(t *testing.T) {
	if got := ItemProject(&Item{ID: "a:x"}); got != "a" {
		t.Errorf("got %q", got)
	}
	if got := ItemProject(&Item{ID: "x"}); got != "" {
		t.Errorf("got %q", got)
	}
}
