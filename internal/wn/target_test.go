package wn

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// setupProjects registers one project per name and returns name -> root.
// It also clears WN_ROOT and points WN_CONFIG_DIR at a temp dir.
func setupProjects(t *testing.T, names ...string) map[string]string {
	t.Helper()
	setupRegistryEnv(t)
	t.Setenv("WN_ROOT", "")
	reg, err := LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	roots := map[string]string{}
	for _, n := range names {
		dir := newProjectDir(t, n)
		_, root, err := reg.Add(n, dir)
		if err != nil {
			t.Fatal(err)
		}
		roots[n] = root
	}
	if err := SaveRegistry(reg); err != nil {
		t.Fatal(err)
	}
	return roots
}

func putTestItem(t *testing.T, root, id string) {
	t.Helper()
	store, err := NewFileStore(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := store.Put(&Item{ID: id, Description: "d", Created: now, Updated: now,
		Log: []LogEntry{{At: now, Kind: "created"}}}); err != nil {
		t.Fatal(err)
	}
}

func wantRoot(t *testing.T, got Target, root string) {
	t.Helper()
	if !pathsEqualForRoot(got.Root, root) {
		t.Errorf("Root = %q, want %q", got.Root, root)
	}
}

func TestSplitQualifiedID(t *testing.T) {
	cases := []struct {
		in, p, id string
		q         bool
	}{
		{"wn:abc123", "wn", "abc123", true},
		{"abc123", "", "abc123", false},
		{"a:b:c", "a", "b:c", true},
	}
	for _, c := range cases {
		p, id, q := SplitQualifiedID(c.in)
		if p != c.p || id != c.id || q != c.q {
			t.Errorf("SplitQualifiedID(%q) = (%q,%q,%v)", c.in, p, id, q)
		}
	}
}

func TestResolveTarget_qualifiedID(t *testing.T) {
	roots := setupProjects(t, "a", "b")
	t.Chdir(t.TempDir())
	got, err := ResolveTarget(TargetOptions{}, "a:abc123")
	if err != nil {
		t.Fatal(err)
	}
	wantRoot(t, got, roots["a"])
	if got.ID != "abc123" || got.Project != "a" {
		t.Errorf("got %+v", got)
	}
}

func TestResolveTarget_qualifiedBeatsCwd(t *testing.T) {
	roots := setupProjects(t, "a", "b")
	t.Chdir(roots["b"])
	got, err := ResolveTarget(TargetOptions{}, "a:x")
	if err != nil {
		t.Fatal(err)
	}
	wantRoot(t, got, roots["a"])
}

func TestResolveTarget_qualifiedBeatsWNRoot(t *testing.T) {
	roots := setupProjects(t, "a", "b")
	t.Setenv("WN_ROOT", roots["b"])
	got, err := ResolveTarget(TargetOptions{}, "a:x")
	if err != nil {
		t.Fatal(err)
	}
	wantRoot(t, got, roots["a"])
}

func TestResolveTarget_qualifiedUnknownProject(t *testing.T) {
	setupProjects(t, "a", "b")
	_, err := ResolveTarget(TargetOptions{}, "zzz:x")
	if err == nil || !strings.Contains(err.Error(), "a, b") {
		t.Errorf("want error listing names, got %v", err)
	}
}

func TestResolveTarget_qualifiedConflictsWithProjectFlag(t *testing.T) {
	setupProjects(t, "a", "b")
	if _, err := ResolveTarget(TargetOptions{Project: "b"}, "a:x"); err == nil {
		t.Error("want conflict error")
	}
}

func TestResolveTarget_projectFlag(t *testing.T) {
	roots := setupProjects(t, "a", "b")
	t.Chdir(t.TempDir())
	got, err := ResolveTarget(TargetOptions{Project: "a"}, "")
	if err != nil {
		t.Fatal(err)
	}
	wantRoot(t, got, roots["a"])
	if got.ID != "" || got.Project != "a" {
		t.Errorf("got %+v", got)
	}
}

func TestResolveTarget_projectAndGlobal(t *testing.T) {
	setupProjects(t, "a")
	_, err := ResolveTarget(TargetOptions{Project: "a", Global: true}, "")
	if err == nil || err.Error() != "--project and --global cannot be used together" {
		t.Errorf("got %v", err)
	}
}

func TestResolveTarget_cwdUnchanged(t *testing.T) {
	roots := setupProjects(t, "a", "b")
	t.Chdir(roots["a"])
	got, err := ResolveTarget(TargetOptions{}, "")
	if err != nil {
		t.Fatal(err)
	}
	wantRoot(t, got, roots["a"])
	if got.Project != "" {
		t.Errorf("Project = %q, want empty", got.Project)
	}
}

func TestResolveTarget_cwdBeatsGlobalForBareID(t *testing.T) {
	roots := setupProjects(t, "a", "b")
	putTestItem(t, roots["a"], "abc123")
	putTestItem(t, roots["b"], "abc123")
	t.Chdir(roots["a"])
	got, err := ResolveTarget(TargetOptions{}, "abc123")
	if err != nil {
		t.Fatal(err)
	}
	wantRoot(t, got, roots["a"])
	if got.ID != "abc123" {
		t.Errorf("ID = %q", got.ID)
	}
}

func TestResolveTarget_autoGlobalSingleMatch(t *testing.T) {
	roots := setupProjects(t, "a", "b")
	putTestItem(t, roots["b"], "abc123")
	t.Chdir(t.TempDir())
	got, err := ResolveTarget(TargetOptions{}, "abc123")
	if err != nil {
		t.Fatal(err)
	}
	wantRoot(t, got, roots["b"])
	if got.Project != "b" || got.ID != "abc123" {
		t.Errorf("got %+v", got)
	}
}

func TestResolveTarget_globalFlagInsideProject(t *testing.T) {
	roots := setupProjects(t, "a", "b")
	putTestItem(t, roots["b"], "abc123")
	t.Chdir(roots["a"])
	got, err := ResolveTarget(TargetOptions{Global: true}, "abc123")
	if err != nil {
		t.Fatal(err)
	}
	wantRoot(t, got, roots["b"])
}

func TestResolveTarget_globalNotFound(t *testing.T) {
	setupProjects(t, "a", "b")
	t.Chdir(t.TempDir())
	_, err := ResolveTarget(TargetOptions{Global: true}, "zzz999")
	want := "item zzz999 not found in any registered project"
	if err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}
}

func TestResolveTarget_globalAmbiguous(t *testing.T) {
	roots := setupProjects(t, "b", "a")
	putTestItem(t, roots["a"], "abc123")
	putTestItem(t, roots["b"], "abc123")
	t.Chdir(t.TempDir())
	_, err := ResolveTarget(TargetOptions{Global: true}, "abc123")
	want := "ambiguous id abc123; use one of: a:abc123, b:abc123"
	if err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}
}

func TestResolveTarget_globalNoID(t *testing.T) {
	setupProjects(t, "a")
	t.Chdir(t.TempDir())
	_, err := ResolveTarget(TargetOptions{Global: true}, "")
	if !errors.Is(err, ErrNoProjectInScope) {
		t.Errorf("got %v", err)
	}
}

func TestResolveTarget_globalSkipsMissingProject(t *testing.T) {
	roots := setupProjects(t, "a", "b")
	putTestItem(t, roots["a"], "abc123")
	if err := os.RemoveAll(filepath.Join(roots["b"], ".wn")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	var warn bytes.Buffer
	got, err := ResolveTarget(TargetOptions{Global: true, Warn: &warn}, "abc123")
	if err != nil {
		t.Fatal(err)
	}
	wantRoot(t, got, roots["a"])
	if !strings.Contains(warn.String(), "b") {
		t.Errorf("warn = %q", warn.String())
	}
	if _, err := os.Stat(filepath.Join(roots["b"], ".wn")); err == nil {
		t.Error("missing project's .wn must not be recreated")
	}
}

func TestResolveTarget_emptyRegistryOutsideProject(t *testing.T) {
	setupProjects(t)
	t.Chdir(t.TempDir())
	_, err := ResolveTarget(TargetOptions{}, "abc123")
	if !errors.Is(err, ErrNoRoot) || !strings.Contains(err.Error(), "wn project add") {
		t.Errorf("got %v", err)
	}
}

func TestResolveTarget_projectFlagMissingPath(t *testing.T) {
	roots := setupProjects(t, "a", "b")
	if err := os.RemoveAll(filepath.Join(roots["b"], ".wn")); err != nil {
		t.Fatal(err)
	}
	_, err := ResolveTarget(TargetOptions{Project: "b"}, "")
	if err == nil || !strings.Contains(err.Error(), "b") {
		t.Errorf("got %v", err)
	}
}

func TestResolveTarget_qualifiedMissingPath(t *testing.T) {
	roots := setupProjects(t, "a", "b")
	if err := os.RemoveAll(filepath.Join(roots["b"], ".wn")); err != nil {
		t.Fatal(err)
	}
	_, err := ResolveTarget(TargetOptions{}, "b:x")
	if err == nil || !strings.Contains(err.Error(), "b") {
		t.Errorf("got %v", err)
	}
}

func TestResolveTarget_qualifiedEmptyID(t *testing.T) {
	setupProjects(t, "b")
	_, err := ResolveTarget(TargetOptions{}, "b:")
	if err == nil || err.Error() != `missing item id after "b:"` {
		t.Errorf("err = %v", err)
	}
}

func TestResolveTarget_qualifiedEmptyProject(t *testing.T) {
	setupProjects(t, "b")
	_, err := ResolveTarget(TargetOptions{}, ":abc")
	if err == nil || err.Error() != `missing project name before ":abc"` {
		t.Errorf("err = %v", err)
	}
}
