package main

// Integration tests for "wn add" (cmd_add.go).

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/kjhaber/wn/internal/wn"
)

func listDescs(t *testing.T, root string) []string {
	t.Helper()
	store, err := wn.NewFileStore(root)
	if err != nil {
		t.Fatal(err)
	}
	items, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, it := range items {
		out = append(out, it.Description)
	}
	return out
}

func hasDesc(t *testing.T, root, d string) bool {
	t.Helper()
	for _, x := range listDescs(t, root) {
		if x == d {
			return true
		}
	}
	return false
}

func TestAddBootstrapsInbox(t *testing.T) {
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	t.Setenv("WN_ROOT", "")
	t.Chdir(t.TempDir())
	var out string
	stderr := captureStderr(t, func() {
		out = runCmd(t, []string{"add", "-m", "hello"})
	})
	m := regexp.MustCompile(`^added entry inbox:([0-9a-f]{6})\n$`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("stdout = %q", out)
	}
	if !strings.Contains(stderr, "created inbox project at") {
		t.Errorf("stderr = %q", stderr)
	}
	root, err := wn.InboxRoot()
	if err != nil {
		t.Fatal(err)
	}
	if !hasDesc(t, root, "hello") {
		t.Errorf("item not in inbox: %v", listDescs(t, root))
	}
	meta, err := wn.ReadMeta(root)
	if err != nil {
		t.Fatal(err)
	}
	if meta.CurrentID != m[1] {
		t.Errorf("CurrentID = %q, want %q", meta.CurrentID, m[1])
	}
}

func TestAddSecondTimeNoNotice(t *testing.T) {
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	t.Setenv("WN_ROOT", "")
	t.Chdir(t.TempDir())
	runCmd(t, []string{"add", "-m", "one"})
	stderr := captureStderr(t, func() {
		runCmd(t, []string{"add", "-m", "two"})
	})
	if stderr != "" {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestAddToConfiguredDefault(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	if err := wn.SetUserDefaultProject("b"); err != nil {
		t.Fatal(err)
	}
	out := runCmd(t, []string{"add", "-m", "x"})
	if !regexp.MustCompile(`^added entry b:[0-9a-f]{6}\n$`).MatchString(out) {
		t.Errorf("stdout = %q", out)
	}
	if !hasDesc(t, bDir, "x") {
		t.Errorf("item not in b")
	}
}

func TestAddGlobalFlagInsideProjectGoesToDefault(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	if err := wn.SetUserDefaultProject("b"); err != nil {
		t.Fatal(err)
	}
	t.Chdir(aDir)
	out := runCmd(t, []string{"add", "-g", "-m", "x"})
	if !strings.HasPrefix(out, "added entry b:") {
		t.Errorf("stdout = %q", out)
	}
	if !hasDesc(t, bDir, "x") || hasDesc(t, aDir, "x") {
		t.Errorf("wrong destination")
	}
}

func TestAddInsideProjectUnchanged(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	t.Chdir(aDir)
	out := runCmd(t, []string{"add", "-m", "x"})
	if !regexp.MustCompile(`^added entry [0-9a-f]{6}\n$`).MatchString(out) {
		t.Errorf("stdout = %q", out)
	}
	if !hasDesc(t, aDir, "x") {
		t.Errorf("item not in a")
	}
}

func TestAddProjectFlagSameAsCwdUnqualified(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	t.Chdir(aDir)
	out := runCmd(t, []string{"add", "-p", "a", "-m", "x"})
	if !regexp.MustCompile(`^added entry [0-9a-f]{6}\n$`).MatchString(out) {
		t.Errorf("stdout = %q", out)
	}
}

func TestAddProjectFlagOtherProjectQualified(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	t.Chdir(aDir)
	out := runCmd(t, []string{"add", "-p", "b", "-m", "x"})
	if !regexp.MustCompile(`^added entry b:[0-9a-f]{6}\n$`).MatchString(out) {
		t.Errorf("stdout = %q", out)
	}
	if !hasDesc(t, bDir, "x") {
		t.Errorf("item not in b")
	}
}

func TestAddDefaultUnavailableErrors(t *testing.T) {
	setupTwoProjects(t)
	if err := wn.SetUserDefaultProject("zz"); err != nil {
		t.Fatal(err)
	}
	_, err := runCmdErr(t, []string{"add", "-m", "x"})
	want := "default project zz is not available (not registered); set another with 'wn settings set default_project <name>' or pass -p"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	root, _ := wn.InboxRoot()
	if _, serr := os.Stat(filepath.Join(root, ".wn")); serr == nil {
		t.Errorf("inbox was created")
	}
}

func TestAddResolvesTargetBeforeEditor(t *testing.T) {
	setupTwoProjects(t)
	if err := wn.SetUserDefaultProject("zz"); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "editor-ran")
	script := filepath.Join(t.TempDir(), "ed.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch "+marker+"\necho typed > \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", script)
	_, err := runCmdErr(t, []string{"add"})
	if err == nil || !strings.Contains(err.Error(), "default project zz is not available") {
		t.Fatalf("err = %v", err)
	}
	if _, serr := os.Stat(marker); serr == nil {
		t.Errorf("editor was invoked before target resolution")
	}
}

func TestAddGlobalFlagDefaultIsCwdProjectUnqualified(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	if err := wn.SetUserDefaultProject("a"); err != nil {
		t.Fatal(err)
	}
	t.Chdir(aDir)
	out := runCmd(t, []string{"add", "-g", "-m", "x"})
	if !regexp.MustCompile(`^added entry [0-9a-f]{6}\n$`).MatchString(out) {
		t.Errorf("stdout = %q, want unqualified id", out)
	}
	if !hasDesc(t, aDir, "x") {
		t.Errorf("item not in a")
	}
}
