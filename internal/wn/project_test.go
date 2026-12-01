package wn

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupRegistryEnv(t *testing.T) string {
	t.Helper()
	cfg := t.TempDir()
	t.Setenv("WN_CONFIG_DIR", cfg)
	return cfg
}

func newProjectDir(t *testing.T, base string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), base)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := InitRoot(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRegistryPath_usesWNConfigDir(t *testing.T) {
	cfg := setupRegistryEnv(t)
	p, err := RegistryPath()
	if err != nil {
		t.Fatal(err)
	}
	if p != filepath.Join(cfg, "projects.json") {
		t.Errorf("RegistryPath = %q", p)
	}
}

func TestLoadRegistry_missingFileIsEmpty(t *testing.T) {
	setupRegistryEnv(t)
	r, err := LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if r.Projects == nil || len(r.Projects) != 0 {
		t.Errorf("want empty non-nil map, got %v", r.Projects)
	}
}

func TestLoadRegistry_malformed(t *testing.T) {
	cfg := setupRegistryEnv(t)
	p := filepath.Join(cfg, "projects.json")
	if err := os.WriteFile(p, []byte("{not json"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadRegistry()
	if err == nil || !strings.Contains(err.Error(), p) {
		t.Errorf("want error naming %q, got %v", p, err)
	}
}

func TestRegistryAdd_defaultNameIsLowercaseBasename(t *testing.T) {
	setupRegistryEnv(t)
	dir := newProjectDir(t, "MyProj")
	r := &Registry{Projects: map[string]RegistryEntry{}}
	name, root, err := r.Add("", dir)
	if err != nil {
		t.Fatal(err)
	}
	if name != "myproj" {
		t.Errorf("name = %q", name)
	}
	if !pathsEqualForRoot(root, dir) {
		t.Errorf("root = %q, want %q", root, dir)
	}
	if r.Projects["myproj"].Path != root {
		t.Errorf("entry path = %q", r.Projects["myproj"].Path)
	}
}

func TestRegistryAdd_explicitName(t *testing.T) {
	dir := newProjectDir(t, "x")
	r := &Registry{Projects: map[string]RegistryEntry{}}
	name, _, err := r.Add("foo.bar_1-x", dir)
	if err != nil || name != "foo.bar_1-x" {
		t.Fatalf("name=%q err=%v", name, err)
	}
}

func TestRegistryAdd_invalidName(t *testing.T) {
	dir := newProjectDir(t, "x")
	for _, n := range []string{"Bad Name", "a:b", "-x"} {
		r := &Registry{Projects: map[string]RegistryEntry{}}
		if _, _, err := r.Add(n, dir); err == nil {
			t.Errorf("name %q: expected error", n)
		}
	}
}

func TestValidateProjectNameInboxAllowed(t *testing.T) {
	if err := ValidateProjectName("inbox"); err != nil {
		t.Errorf("inbox should be allowed: %v", err)
	}
	dir := newProjectDir(t, "x")
	r := &Registry{Projects: map[string]RegistryEntry{}}
	if _, _, err := r.Add("inbox", dir); err != nil {
		t.Errorf("Add inbox: %v", err)
	}
}

func TestRegistryNameForRoot(t *testing.T) {
	setupRegistryEnv(t)
	dir := newProjectDir(t, "x")
	other := newProjectDir(t, "y")
	r := &Registry{Projects: map[string]RegistryEntry{}}
	if _, _, err := r.Add("xx", dir); err != nil {
		t.Fatal(err)
	}
	if got := r.NameForRoot(dir); got != "xx" {
		t.Errorf("NameForRoot = %q, want xx", got)
	}
	if got := r.NameForRoot(other); got != "" {
		t.Errorf("NameForRoot(other) = %q, want empty", got)
	}
}

func TestRegistryAdd_invalidDefaultNameSuggestsFlag(t *testing.T) {
	dir := newProjectDir(t, "My Proj")
	r := &Registry{Projects: map[string]RegistryEntry{}}
	_, _, err := r.Add("", dir)
	if err == nil || !strings.Contains(err.Error(), "--name") {
		t.Errorf("err = %v", err)
	}
}

func TestRegistryAdd_duplicateName(t *testing.T) {
	r := &Registry{Projects: map[string]RegistryEntry{}}
	if _, _, err := r.Add("a", newProjectDir(t, "p1")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Add("a", newProjectDir(t, "p2")); err == nil {
		t.Error("expected duplicate name error")
	}
}

func TestRegistryAdd_duplicatePath(t *testing.T) {
	dir := newProjectDir(t, "p1")
	r := &Registry{Projects: map[string]RegistryEntry{}}
	if _, _, err := r.Add("first", dir); err != nil {
		t.Fatal(err)
	}
	_, _, err := r.Add("second", dir)
	if err == nil || !strings.Contains(err.Error(), "first") {
		t.Errorf("err = %v", err)
	}
}

func TestRegistryAdd_noWn(t *testing.T) {
	r := &Registry{Projects: map[string]RegistryEntry{}}
	if _, _, err := r.Add("a", t.TempDir()); err == nil {
		t.Error("expected error for dir without .wn")
	}
}

func TestRegistryAdd_subdirResolvesToRoot(t *testing.T) {
	dir := newProjectDir(t, "p1")
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	r := &Registry{Projects: map[string]RegistryEntry{}}
	_, root, err := r.Add("a", sub)
	if err != nil {
		t.Fatal(err)
	}
	if !pathsEqualForRoot(root, dir) {
		t.Errorf("root = %q, want %q", root, dir)
	}
}

func TestRegistryRemove_unknown(t *testing.T) {
	r := &Registry{Projects: map[string]RegistryEntry{}}
	if err := r.Remove("nope"); err == nil {
		t.Error("expected error")
	}
	if _, _, err := r.Add("a", newProjectDir(t, "p")); err != nil {
		t.Fatal(err)
	}
	if err := r.Remove("a"); err != nil || len(r.Projects) != 0 {
		t.Errorf("remove: err=%v projects=%v", err, r.Projects)
	}
}

func TestRegistrySaveLoad_roundTrip(t *testing.T) {
	cfg := setupRegistryEnv(t)
	r := &Registry{Projects: map[string]RegistryEntry{}}
	if _, _, err := r.Add("a", newProjectDir(t, "p1")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Add("b", newProjectDir(t, "p2")); err != nil {
		t.Fatal(err)
	}
	if err := SaveRegistry(r); err != nil {
		t.Fatal(err)
	}
	got, err := LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Projects) != 2 || got.Projects["a"] != r.Projects["a"] || got.Projects["b"] != r.Projects["b"] {
		t.Errorf("got %v want %v", got.Projects, r.Projects)
	}
	entries, _ := os.ReadDir(cfg)
	if len(entries) != 1 || entries[0].Name() != "projects.json" {
		t.Errorf("unexpected files in config dir: %v", entries)
	}
}

func TestRegistryList_statusMissing(t *testing.T) {
	r := &Registry{Projects: map[string]RegistryEntry{}}
	dirB := newProjectDir(t, "pb")
	if _, _, err := r.Add("zeta", newProjectDir(t, "pz")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Add("beta", dirB); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Add("alpha", newProjectDir(t, "pa")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dirB, ".wn")); err != nil {
		t.Fatal(err)
	}
	l := r.List()
	if len(l) != 3 || l[0].Name != "alpha" || l[1].Name != "beta" || l[2].Name != "zeta" {
		t.Fatalf("list = %v", l)
	}
	if l[0].Status != "ok" || l[1].Status != "missing" || l[2].Status != "ok" {
		t.Errorf("statuses = %v", l)
	}
}

func TestRegistryLookup_unknownListsNames(t *testing.T) {
	r := &Registry{Projects: map[string]RegistryEntry{}}
	for _, n := range []string{"one", "two"} {
		if _, _, err := r.Add(n, newProjectDir(t, n)); err != nil {
			t.Fatal(err)
		}
	}
	_, err := r.Lookup("three")
	if err == nil || !strings.Contains(err.Error(), "one") || !strings.Contains(err.Error(), "two") {
		t.Errorf("err = %v", err)
	}
	root, err := r.Lookup("one")
	if err != nil || root != r.Projects["one"].Path {
		t.Errorf("root=%q err=%v", root, err)
	}
}
