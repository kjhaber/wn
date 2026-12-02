package wn

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupDefaultEnv(t *testing.T) string {
	t.Helper()
	cfg := t.TempDir()
	t.Setenv("WN_CONFIG_DIR", cfg)
	t.Setenv("WN_SETTINGS_USER", "")
	t.Setenv("WN_SETTINGS_USER_LOCAL", "")
	return cfg
}

func registerProject(t *testing.T, name, dir string) {
	t.Helper()
	reg, err := LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := reg.Add(name, dir); err != nil {
		t.Fatal(err)
	}
	if err := SaveRegistry(reg); err != nil {
		t.Fatal(err)
	}
}

func userDefaultProject(t *testing.T) string {
	t.Helper()
	s, err := ReadSettings()
	if err != nil {
		t.Fatal(err)
	}
	return s.DefaultProject
}

func TestResolveDefaultProjectBootstrap(t *testing.T) {
	setupDefaultEnv(t)
	dp, err := ResolveDefaultProject()
	if err != nil {
		t.Fatal(err)
	}
	want, _ := InboxRoot()
	if !dp.Created || dp.Name != "inbox" || !SameRoot(dp.Root, want) {
		t.Errorf("dp = %+v, want created inbox at %s", dp, want)
	}
	if _, err := os.Stat(filepath.Join(dp.Root, ".wn", "items")); err != nil {
		t.Errorf("items dir: %v", err)
	}
	reg, _ := LoadRegistry()
	if got, err := reg.Lookup("inbox"); err != nil || !SameRoot(got, dp.Root) {
		t.Errorf("registry inbox = %q, %v", got, err)
	}
	if got := userDefaultProject(t); got != "inbox" {
		t.Errorf("setting = %q", got)
	}
}

func TestResolveDefaultProjectSecondCallNotCreated(t *testing.T) {
	setupDefaultEnv(t)
	first, err := ResolveDefaultProject()
	if err != nil {
		t.Fatal(err)
	}
	second, err := ResolveDefaultProject()
	if err != nil {
		t.Fatal(err)
	}
	if second.Created || !SameRoot(first.Root, second.Root) {
		t.Errorf("second = %+v, first = %+v", second, first)
	}
}

func TestResolveDefaultProjectConfigured(t *testing.T) {
	setupDefaultEnv(t)
	dir := newProjectDir(t, "b")
	registerProject(t, "b", dir)
	if err := SetUserDefaultProject("b"); err != nil {
		t.Fatal(err)
	}
	dp, err := ResolveDefaultProject()
	if err != nil {
		t.Fatal(err)
	}
	if dp.Name != "b" || dp.Created || !SameRoot(dp.Root, dir) {
		t.Errorf("dp = %+v", dp)
	}
	inbox, _ := InboxRoot()
	if _, err := os.Stat(inbox); err == nil {
		t.Error("inbox dir should not exist")
	}
}

func TestResolveDefaultProjectUnknown(t *testing.T) {
	setupDefaultEnv(t)
	if err := SetUserDefaultProject("zz"); err != nil {
		t.Fatal(err)
	}
	_, err := ResolveDefaultProject()
	want := "default project zz is not available (not registered); set another with 'wn settings set default_project <name>' or pass -p"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
	}
}

func TestResolveDefaultProjectMissingPath(t *testing.T) {
	setupDefaultEnv(t)
	dir := newProjectDir(t, "b")
	registerProject(t, "b", dir)
	if err := SetUserDefaultProject("b"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, ".wn")); err != nil {
		t.Fatal(err)
	}
	_, err := ResolveDefaultProject()
	if err == nil || !strings.Contains(err.Error(), "(path missing)") {
		t.Errorf("err = %v", err)
	}
}

func TestResolveDefaultProjectInboxRecovery(t *testing.T) {
	setupDefaultEnv(t)
	first, err := ResolveDefaultProject()
	if err != nil {
		t.Fatal(err)
	}
	reg, _ := LoadRegistry()
	if err := reg.Remove("inbox"); err != nil {
		t.Fatal(err)
	}
	if err := SaveRegistry(reg); err != nil {
		t.Fatal(err)
	}
	dp, err := ResolveDefaultProject()
	if err != nil {
		t.Fatal(err)
	}
	if dp.Created || dp.Name != "inbox" || !SameRoot(dp.Root, first.Root) {
		t.Errorf("dp = %+v", dp)
	}
	reg, _ = LoadRegistry()
	if _, err := reg.Lookup("inbox"); err != nil {
		t.Errorf("inbox not re-registered: %v", err)
	}
}

func TestResolveDefaultProjectInboxConflict(t *testing.T) {
	setupDefaultEnv(t)
	other := newProjectDir(t, "other")
	registerProject(t, "inbox", other)
	_, err := ResolveDefaultProject()
	reg, _ := LoadRegistry()
	want := "a project named inbox already exists at " + reg.Projects["inbox"].Path + "; set default_project explicitly"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
	}
	if len(reg.Projects) != 1 {
		t.Errorf("registry changed: %v", reg.Projects)
	}
	if got := userDefaultProject(t); got != "" {
		t.Errorf("setting = %q, want unset", got)
	}
}

func TestResolveDefaultProjectInboxAlreadyRegistered(t *testing.T) {
	setupDefaultEnv(t)
	root, _ := InboxRoot()
	if err := InitRoot(root); err != nil {
		t.Fatal(err)
	}
	registerProject(t, "inbox", root)
	dp, err := ResolveDefaultProject()
	if err != nil {
		t.Fatal(err)
	}
	if dp.Created || dp.Name != "inbox" {
		t.Errorf("dp = %+v", dp)
	}
	if got := userDefaultProject(t); got != "inbox" {
		t.Errorf("setting = %q", got)
	}
}

func TestResolveDefaultProjectIgnoresProjectSetting(t *testing.T) {
	setupDefaultEnv(t)
	proj := newProjectDir(t, "p")
	if err := os.WriteFile(ProjectSettingsPath(proj), []byte(`{"default_project":"b"}`), 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(proj)
	dp, err := ResolveDefaultProject()
	if err != nil {
		t.Fatal(err)
	}
	if !dp.Created || dp.Name != "inbox" {
		t.Errorf("dp = %+v", dp)
	}
}

func TestSettingsDeleteValue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := SettingsDeleteValue(path, "a"); err != nil {
		t.Fatalf("missing file: %v", err)
	}
	if err := os.WriteFile(path, []byte(`{"a":"1","b":{"c":"2","d":"3"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := SettingsDeleteValue(path, "b.c"); err != nil {
		t.Fatal(err)
	}
	if err := SettingsDeleteValue(path, "a"); err != nil {
		t.Fatal(err)
	}
	if err := SettingsDeleteValue(path, "nope.x"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	got := string(data)
	if strings.Contains(got, `"a"`) || strings.Contains(got, `"c"`) || !strings.Contains(got, `"d"`) {
		t.Errorf("file = %s", got)
	}
}

func TestClearDefaultProjectAlsoClearsLocal(t *testing.T) {
	cfg := setupDefaultEnv(t)
	local := filepath.Join(cfg, "settings.local.json")
	t.Setenv("WN_SETTINGS_USER_LOCAL", local)
	if err := os.WriteFile(local, []byte(`{"default_project":"shadow"}`+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := SetUserDefaultProject("main"); err != nil {
		t.Fatal(err)
	}
	if got := userDefaultProject(t); got != "main" {
		t.Errorf("after Set, default = %q, want main", got)
	}
	if err := os.WriteFile(local, []byte(`{"default_project":"shadow"}`+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := ClearUserDefaultProject(); err != nil {
		t.Fatal(err)
	}
	if got := userDefaultProject(t); got != "" {
		t.Errorf("after Clear, default = %q, want empty", got)
	}
}

func TestProjectSettingsCannotSetMCP(t *testing.T) {
	setupDefaultEnv(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".wn"), 0755); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"mcp":{"cross_project":true}}`)
	if err := os.WriteFile(ProjectSettingsPath(root), body, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ProjectLocalSettingsPath(root), body, 0644); err != nil {
		t.Fatal(err)
	}
	s, err := ReadSettingsInRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	if s.MCP.CrossProject {
		t.Error("project settings must not enable mcp.cross_project")
	}
	userPath, err := userSettingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userPath, body, 0644); err != nil {
		t.Fatal(err)
	}
	s, err = ReadSettingsInRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	if !s.MCP.CrossProject {
		t.Error("user settings should enable mcp.cross_project")
	}
}
