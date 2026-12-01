package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kjhaber/wn/internal/wn"
)

func TestDoneQualifiedEmptyID(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	_, err := runCmdErr(t, []string{"done", "b:", "-m", "x"})
	if err == nil || !strings.Contains(err.Error(), `missing item id after "b:"`) {
		t.Fatalf("err = %v", err)
	}
	bStore, _ := wn.NewFileStore(bDir)
	it, err := bStore.Get("abc123")
	if err != nil {
		t.Fatal(err)
	}
	if it.Done {
		t.Error("b's current item must be unchanged")
	}
}

func TestWorktreeQualifiedOutsideProject(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	execIn(t, bDir, "git", "init")
	writeFile(t, filepath.Join(bDir, "readme"), "x")
	execIn(t, bDir, "git", "add", "readme")
	execIn(t, bDir, "git", "commit", "-m", "init")
	base := filepath.Join(t.TempDir(), "wts")
	runCmd(t, []string{"worktree", "b:def456", "--worktree-base", base})
	bStore, _ := wn.NewFileStore(bDir)
	it, err := bStore.Get("def456")
	if err != nil {
		t.Fatal(err)
	}
	if it.InProgressUntil.IsZero() {
		t.Error("b:def456 should be claimed")
	}
}

func TestDependAddInteractiveQualifiedWid(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	t.Setenv("PATH", "")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	origStdin := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = origStdin })
	if _, err := w.WriteString("1\n"); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	t.Chdir(aDir)
	_, err = runCmdErr(t, []string{"depend", "add", "-i", "--wid", "b:def456"})
	if err != nil {
		t.Fatalf("depend add -i: %v", err)
	}
	bStore, _ := wn.NewFileStore(mustRoot(t, "b"))
	it, _ := bStore.Get("def456")
	if len(it.DependsOn) != 1 || it.DependsOn[0] != "abc123" {
		t.Errorf("DependsOn = %v", it.DependsOn)
	}
}

func mustRoot(t *testing.T, name string) string {
	t.Helper()
	reg, err := wn.LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r, err := reg.Lookup(name)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSettingsSetHonoursProjectFlag(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	t.Chdir(aDir)
	runCmd(t, []string{"-p", "b", "settings", "set", "verify", "echo hi", "--scope", "project"})
	if _, err := os.Stat(wn.ProjectSettingsPath(aDir)); err == nil {
		if data, _ := os.ReadFile(wn.ProjectSettingsPath(aDir)); strings.Contains(string(data), "echo hi") {
			t.Error("a's settings must be unchanged")
		}
	}
	data, err := os.ReadFile(wn.ProjectSettingsPath(bDir))
	if err != nil || !strings.Contains(string(data), "echo hi") {
		t.Errorf("b settings = %q, err %v", data, err)
	}
}

func TestProjectAndGlobalRejectedForAllCommands(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	t.Chdir(aDir)
	_, err := runCmdErr(t, []string{"-p", "a", "-g", "project", "list"})
	if err == nil || err.Error() != "--project and --global cannot be used together" {
		t.Errorf("err = %v", err)
	}
}
