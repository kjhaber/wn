package main

import (
	"bytes"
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

func TestDependAddCrossProjectRejected(t *testing.T) {
	setupTwoProjects(t)
	_, err := runCmdErr(t, []string{"depend", "add", "--wid", "a:abc123", "--on", "b:def456"})
	if err == nil || !strings.Contains(err.Error(), "items are in different projects") {
		t.Fatalf("err = %v", err)
	}
}

func TestDependAddQualifiedSameProject(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	runCmd(t, []string{"depend", "add", "--wid", "b:abc123", "--on", "b:def456"})
	store, err := wn.NewFileStore(bDir)
	if err != nil {
		t.Fatal(err)
	}
	it, err := store.Get("abc123")
	if err != nil {
		t.Fatal(err)
	}
	if len(it.DependsOn) != 1 || it.DependsOn[0] != "def456" {
		t.Errorf("DependsOn = %v", it.DependsOn)
	}
	runCmd(t, []string{"depend", "rm", "--wid", "b:abc123", "--on", "b:def456"})
	it, _ = store.Get("abc123")
	if len(it.DependsOn) != 0 {
		t.Errorf("DependsOn after rm = %v", it.DependsOn)
	}
}

func TestRmMultipleQualified(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	_, err := runCmdErr(t, []string{"rm", "a:abc123", "b:def456"})
	if err == nil || !strings.Contains(err.Error(), "items are in different projects") {
		t.Fatalf("err = %v", err)
	}
	aStore, _ := wn.NewFileStore(aDir)
	bStore, _ := wn.NewFileStore(bDir)
	if _, err := aStore.Get("abc123"); err != nil {
		t.Errorf("a:abc123 should remain: %v", err)
	}
	if _, err := bStore.Get("def456"); err != nil {
		t.Errorf("b:def456 should remain: %v", err)
	}
	runCmd(t, []string{"rm", "b:abc123", "b:def456"})
	for _, id := range []string{"abc123", "def456"} {
		if _, err := bStore.Get(id); err == nil {
			t.Errorf("b:%s should be removed", id)
		}
	}
	if _, err := aStore.Get("abc123"); err != nil {
		t.Errorf("a:abc123 should remain: %v", err)
	}
}

func TestLaunchQualifiedOutsideProject(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	outside, _ := os.Getwd()
	execIn(t, bDir, "git", "init")
	writeFile(t, filepath.Join(bDir, "readme"), "x")
	execIn(t, bDir, "git", "add", "readme")
	execIn(t, bDir, "git", "commit", "-m", "init")
	rec := filepath.Join(t.TempDir(), "cwd.txt")
	writeLaunchRunnerSettings(t, bDir, "rec", "pwd > "+rec)
	base := filepath.Join(t.TempDir(), "wts")
	runCmd(t, []string{"launch", "rec", "b:def456", "--worktree-base", base})
	if wd, _ := os.Getwd(); wd != outside {
		t.Errorf("cwd changed")
	}
	var data []byte
	for i := 0; i < 50; i++ {
		data, _ = os.ReadFile(rec)
		if len(data) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	got, _ := filepath.EvalSymlinks(strings.TrimSpace(string(data)))
	baseResolved, _ := filepath.EvalSymlinks(base)
	if got == "" || !strings.HasPrefix(got, baseResolved) {
		t.Errorf("recorded cwd %q not under worktree base %q", got, baseResolved)
	}
	bStore, _ := wn.NewFileStore(bDir)
	it, err := bStore.Get("def456")
	if err != nil {
		t.Fatal(err)
	}
	if it.InProgressUntil.IsZero() {
		t.Error("b:def456 should be claimed")
	}
}

func TestLaunchRunnerOnlyOutsideProject(t *testing.T) {
	setupTwoProjects(t)
	cfg := t.TempDir()
	reg, rerr := os.ReadFile(filepath.Join(os.Getenv("WN_CONFIG_DIR"), "projects.json"))
	if rerr != nil {
		t.Fatal(rerr)
	}
	if err := os.WriteFile(filepath.Join(cfg, "projects.json"), reg, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WN_CONFIG_DIR", cfg)
	t.Setenv("WN_SETTINGS_USER", "")
	t.Setenv("WN_SETTINGS_USER_LOCAL", "")
	body := `{"runners":{"rec":{"cmd":"true"}}}`
	if err := os.WriteFile(filepath.Join(cfg, "settings.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := runCmdErr(t, []string{"launch", "rec"})
	if !errors.Is(err, wn.ErrNoProjectInScope) {
		t.Fatalf("err = %v, want ErrNoProjectInScope", err)
	}
}

func TestScopeCtxProjectFlagResolvesRoot(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	old := scopeOpts
	defer func() { scopeOpts = old }()
	scopeOpts = wn.TargetOptions{Project: "b"}
	sc, err := newScopeCtx()
	if err != nil {
		t.Fatal(err)
	}
	if sc.Multi != nil {
		t.Fatal("-p b should give a single-project scope")
	}
	want, _ := filepath.EvalSymlinks(bDir)
	g, _ := filepath.EvalSymlinks(sc.Root)
	if g != want {
		t.Errorf("scope root = %q, want %q", g, want)
	}
}

func TestRmMixedBareAndQualifiedViaSymlink(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	aStore, _ := wn.NewFileStore(aDir)
	now := time.Now().UTC()
	for _, id := range []string{"aaa111", "bbb222"} {
		if err := aStore.Put(&wn.Item{ID: id, Description: id, Created: now, Updated: now,
			Log: []wn.LogEntry{{At: now, Kind: "created"}}}); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(t.TempDir(), "alink")
	if err := os.Symlink(aDir, link); err != nil {
		t.Fatal(err)
	}
	t.Chdir(link)
	runCmd(t, []string{"rm", "aaa111", "a:bbb222"})
	for _, id := range []string{"aaa111", "bbb222"} {
		if _, err := aStore.Get(id); err == nil {
			t.Errorf("%s should be removed", id)
		}
	}
}

func TestDependAddNoWidInsideOtherProjectRejected(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	t.Chdir(aDir)
	_, err := runCmdErr(t, []string{"depend", "add", "--on", "b:def456"})
	if err == nil || !strings.Contains(err.Error(), "items are in different projects") {
		t.Fatalf("err = %v", err)
	}
	bStore, _ := wn.NewFileStore(bDir)
	it, _ := bStore.Get("abc123")
	if len(it.DependsOn) != 0 {
		t.Errorf("b items changed: %v", it.DependsOn)
	}
	meta, _ := wn.ReadMeta(bDir)
	if meta.CurrentID != "abc123" {
		t.Errorf("b current changed: %q", meta.CurrentID)
	}
}

func TestDependAddNoWidOutsideProjectRejected(t *testing.T) {
	setupTwoProjects(t)
	_, err := runCmdErr(t, []string{"depend", "add", "--on", "b:def456"})
	if !errors.Is(err, wn.ErrNoProjectInScope) {
		t.Fatalf("err = %v", err)
	}
}

func TestDependAddNoWidInsideSameProject(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	t.Chdir(bDir)
	runCmd(t, []string{"depend", "add", "--on", "b:def456"})
	bStore, _ := wn.NewFileStore(bDir)
	it, _ := bStore.Get("abc123")
	if len(it.DependsOn) != 1 || it.DependsOn[0] != "def456" {
		t.Errorf("DependsOn = %v", it.DependsOn)
	}
}

func TestProjectAddDefault(t *testing.T) {
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	dir, _ := setupWnRoot(t)
	out := runCmd(t, []string{"project", "add", dir, "--name", "p", "--default"})
	if !strings.Contains(out, "registered p → ") || !strings.Contains(out, "set p as default_project\n") {
		t.Errorf("output = %q", out)
	}
	s, err := wn.ReadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.DefaultProject != "p" {
		t.Errorf("DefaultProject = %q", s.DefaultProject)
	}
}

func TestProjectListMarksDefault(t *testing.T) {
	setupTwoProjects(t)
	if err := wn.SetUserDefaultProject("b"); err != nil {
		t.Fatal(err)
	}
	out := runCmd(t, []string{"project", "list"})
	var sawB bool
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if f[0] == "b*" {
			sawB = true
		}
		if f[0] == "a*" {
			t.Errorf("a should not be marked: %q", out)
		}
	}
	if !sawB {
		t.Errorf("b not marked in %q", out)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(runCmd(t, []string{"project", "list", "--json"})), &rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		switch r["name"] {
		case "b":
			if r["default"] != true {
				t.Errorf("b row = %v", r)
			}
		case "a":
			if _, ok := r["default"]; ok {
				t.Errorf("a row has default: %v", r)
			}
		}
	}
}

func TestProjectRmDefaultClearsSetting(t *testing.T) {
	setupTwoProjects(t)
	if err := wn.SetUserDefaultProject("b"); err != nil {
		t.Fatal(err)
	}
	out := runCmd(t, []string{"project", "rm", "b"})
	if !strings.Contains(out, "note: b was the default project; global capture will recreate an inbox") {
		t.Errorf("output = %q", out)
	}
	s, err := wn.ReadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.DefaultProject != "" {
		t.Errorf("DefaultProject = %q", s.DefaultProject)
	}
}

func TestProjectRmNonDefaultNoNote(t *testing.T) {
	setupTwoProjects(t)
	if err := wn.SetUserDefaultProject("b"); err != nil {
		t.Fatal(err)
	}
	out := runCmd(t, []string{"project", "rm", "a"})
	if strings.Contains(out, "note:") {
		t.Errorf("output = %q", out)
	}
	s, _ := wn.ReadSettings()
	if s.DefaultProject != "b" {
		t.Errorf("DefaultProject = %q", s.DefaultProject)
	}
}

func TestProjectListToleratesBadSettings(t *testing.T) {
	setupTwoProjects(t)
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WN_SETTINGS_USER", bad)

	var stderr bytes.Buffer
	var err error
	out := captureStdout(t, func() {
		root := newRootCmd()
		root.SetArgs([]string{"project", "list"})
		root.SetErr(&stderr)
		root.SilenceErrors = true
		err = root.Execute()
	})
	if err != nil {
		t.Fatalf("list should tolerate bad settings: %v", err)
	}
	if !strings.Contains(out, "a") || !strings.Contains(out, "b") || strings.Contains(out, "*") {
		t.Errorf("out = %q, want both projects and no default marker", out)
	}
	if !strings.HasPrefix(stderr.String(), "wn: could not read settings: ") {
		t.Errorf("stderr = %q", stderr.String())
	}

	if _, err := runCmdErr(t, []string{"project", "rm", "b"}); err == nil {
		t.Error("rm should still error on unreadable settings")
	}
}
