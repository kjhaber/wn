package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
