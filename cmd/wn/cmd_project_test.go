package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kjhaber/wn/internal/wn"
)

func TestProjectAddListRm(t *testing.T) {
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	dir, _ := setupWnRoot(t)

	out := runCmd(t, []string{"project", "add", dir, "--name", "foo"})
	if !strings.Contains(out, "registered foo") || !strings.Contains(out, dir) {
		t.Errorf("add output = %q", out)
	}
	out = runCmd(t, []string{"project", "list"})
	for _, want := range []string{"foo", dir, "ok"} {
		if !strings.Contains(out, want) {
			t.Errorf("list output %q missing %q", out, want)
		}
	}
	runCmd(t, []string{"project", "rm", "foo"})
	out = runCmd(t, []string{"project", "list"})
	if !strings.Contains(out, "wn project add") {
		t.Errorf("empty list output = %q", out)
	}
	if _, err := os.Stat(filepath.Join(dir, ".wn")); err != nil {
		t.Errorf(".wn should remain: %v", err)
	}
}

func TestProjectAddDefaultsToCwdProject(t *testing.T) {
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	dir, _ := setupWnRoot(t)
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	runCmd(t, []string{"project", "add", "--name", "foo"})
	reg, err := wn.LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	list := reg.List()
	if len(list) != 1 {
		t.Fatalf("list = %+v", list)
	}
	want, _ := filepath.EvalSymlinks(dir)
	got, _ := filepath.EvalSymlinks(list[0].Path)
	if got != want {
		t.Errorf("path = %q, want %q", got, want)
	}
}

func TestProjectListJSON(t *testing.T) {
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	dir, _ := setupWnRoot(t)
	runCmd(t, []string{"project", "add", dir, "--name", "foo"})
	out := runCmd(t, []string{"project", "list", "--json"})
	var got []wn.ProjectStatus
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("parse %q: %v", out, err)
	}
	if len(got) != 1 || got[0].Name != "foo" || got[0].Status != "ok" || got[0].Path == "" {
		t.Errorf("got %+v", got)
	}
}

func TestProjectAddErrors(t *testing.T) {
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	if _, err := runCmdErr(t, []string{"project", "add", t.TempDir(), "--name", "x"}); err == nil {
		t.Error("expected error for dir without .wn")
	}
	dir, _ := setupWnRoot(t)
	runCmd(t, []string{"project", "add", dir, "--name", "foo"})
	if _, err := runCmdErr(t, []string{"project", "add", dir, "--name", "foo"}); err == nil {
		t.Error("expected error for duplicate name")
	}
}

// setupTwoProjects creates projects a and b (both with abc123; b also has
// def456), registers them, and chdirs into a non-project temp dir.
func setupTwoProjects(t *testing.T) (aDir, bDir string) {
	t.Helper()
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	t.Setenv("WN_ROOT", "")
	aDir, _ = setupWnRoot(t)
	bDir, _ = setupWnRoot(t)
	bStore, err := wn.NewFileStore(bDir)
	if err != nil {
		t.Fatal(err)
	}
	it, err := bStore.Get("abc123")
	if err != nil {
		t.Fatal(err)
	}
	it.Description = "bravo description"
	if err := bStore.Put(it); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := bStore.Put(&wn.Item{ID: "def456", Description: "only in b", Created: now, Updated: now,
		Log: []wn.LogEntry{{At: now, Kind: "created"}}}); err != nil {
		t.Fatal(err)
	}
	runCmd(t, []string{"project", "add", aDir, "--name", "a"})
	runCmd(t, []string{"project", "add", bDir, "--name", "b"})
	t.Chdir(t.TempDir())
	return aDir, bDir
}

func TestShowQualifiedOutsideProject(t *testing.T) {
	setupTwoProjects(t)
	out := runCmd(t, []string{"show", "b:abc123"})
	if !strings.Contains(out, "bravo description") {
		t.Errorf("out = %q", out)
	}
}

func TestShowBareIDAutoGlobal(t *testing.T) {
	setupTwoProjects(t)
	out := runCmd(t, []string{"show", "def456"})
	if !strings.Contains(out, "only in b") {
		t.Errorf("out = %q", out)
	}
}

func TestShowAmbiguousOutsideProject(t *testing.T) {
	setupTwoProjects(t)
	_, err := runCmdErr(t, []string{"show", "abc123"})
	want := "ambiguous id abc123; use one of: a:abc123, b:abc123"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestDoneQualified(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	runCmd(t, []string{"done", "b:def456"})
	store, _ := wn.NewFileStore(bDir)
	it, err := store.Get("def456")
	if err != nil {
		t.Fatal(err)
	}
	if !it.Done {
		t.Errorf("item not done: %+v", it)
	}
}

func TestBareWnQualified(t *testing.T) {
	setupTwoProjects(t)
	out := runCmd(t, []string{"b:def456"})
	if !strings.Contains(out, "only in b") {
		t.Errorf("out = %q", out)
	}
}

func TestProjectFlagAdd(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	runCmd(t, []string{"-p", "a", "add", "-m", "hello"})
	store, _ := wn.NewFileStore(aDir)
	items, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range items {
		if strings.Contains(it.Description, "hello") {
			found = true
		}
	}
	if !found {
		t.Errorf("hello not in a's store: %d items", len(items))
	}
}

func TestAddOutsideProjectErrors(t *testing.T) {
	setupTwoProjects(t)
	cwd, _ := os.Getwd()
	_, err := runCmdErr(t, []string{"add", "-m", "x"})
	if !errors.Is(err, wn.ErrNoProjectInScope) {
		t.Errorf("err = %v", err)
	}
	if _, serr := os.Stat(filepath.Join(cwd, ".wn")); serr == nil {
		t.Error(".wn created in cwd")
	}
}

func TestGlobalFlagInsideProject(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	t.Chdir(aDir)
	out := runCmd(t, []string{"-g", "show", "def456"})
	if !strings.Contains(out, "only in b") {
		t.Errorf("out = %q", out)
	}
}

func TestProjectAndGlobalFlags(t *testing.T) {
	setupTwoProjects(t)
	_, err := runCmdErr(t, []string{"-p", "a", "-g", "show", "abc123"})
	if err == nil || err.Error() != "--project and --global cannot be used together" {
		t.Errorf("err = %v", err)
	}
}

func TestDoneNoIDOutsideProject(t *testing.T) {
	setupTwoProjects(t)
	_, err := runCmdErr(t, []string{"done"})
	if !errors.Is(err, wn.ErrNoProjectInScope) {
		t.Errorf("err = %v", err)
	}
}

func getItem(t *testing.T, dir, id string) *wn.Item {
	t.Helper()
	store, err := wn.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	it, err := store.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func TestClaimReleaseQualified(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	runCmd(t, []string{"claim", "b:def456", "--for", "1h"})
	if it := getItem(t, bDir, "def456"); it.InProgressUntil.IsZero() {
		t.Errorf("not claimed: %+v", it)
	}
	runCmd(t, []string{"release", "b:def456"})
	if it := getItem(t, bDir, "def456"); !it.InProgressUntil.IsZero() {
		t.Errorf("not released: %+v", it)
	}
}

func TestStatusQualified(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	runCmd(t, []string{"status", "review", "b:def456"})
	if it := getItem(t, bDir, "def456"); !it.ReviewReady {
		t.Errorf("not review-ready: %+v", it)
	}
}

func TestNoteAddQualified(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	runCmd(t, []string{"note", "add", "foo", "b:def456", "-m", "bar"})
	it := getItem(t, bDir, "def456")
	idx := it.NoteIndexByName("foo")
	if idx < 0 || it.Notes[idx].Body != "bar" {
		t.Errorf("notes = %+v", it.Notes)
	}
}

func TestNoteShowNameWithColonInProject(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	t.Chdir(aDir)
	runCmd(t, []string{"note", "add", "wn:branch", "abc123", "-m", "x"})
	out := runCmd(t, []string{"note", "show", "wn:branch"})
	if strings.TrimSpace(out) != "x" {
		t.Errorf("out = %q", out)
	}
}

func TestTagAddQualifiedWid(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	runCmd(t, []string{"tag", "add", "urgent", "--wid", "b:def456"})
	it := getItem(t, bDir, "def456")
	if len(it.Tags) != 1 || it.Tags[0] != "urgent" {
		t.Errorf("tags = %v", it.Tags)
	}
}

func TestTagAddProjectFlagFromOtherProject(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	aStore, err := wn.NewFileStore(aDir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := aStore.Put(&wn.Item{ID: "aonly1", Description: "only in a", Created: now, Updated: now,
		Log: []wn.LogEntry{{At: now, Kind: "created"}}}); err != nil {
		t.Fatal(err)
	}
	if err := wn.WriteMeta(aDir, wn.Meta{CurrentID: "aonly1"}); err != nil {
		t.Fatal(err)
	}
	t.Chdir(bDir)
	runCmd(t, []string{"-p", "a", "tag", "add", "urgent"})
	if it := getItem(t, aDir, "aonly1"); len(it.Tags) != 1 || it.Tags[0] != "urgent" {
		t.Errorf("a's current tags = %v", it.Tags)
	}
	bStore, _ := wn.NewFileStore(bDir)
	items, err := bStore.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if len(it.Tags) != 0 {
			t.Errorf("b item %s gained tags %v", it.ID, it.Tags)
		}
	}
}

func TestPickQualified(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	runCmd(t, []string{"pick", "b:def456"})
	bm, err := wn.ReadMeta(bDir)
	if err != nil {
		t.Fatal(err)
	}
	if bm.CurrentID != "def456" {
		t.Errorf("b current = %q", bm.CurrentID)
	}
	am, _ := wn.ReadMeta(aDir)
	if am.CurrentID != "abc123" {
		t.Errorf("a current = %q", am.CurrentID)
	}
}
