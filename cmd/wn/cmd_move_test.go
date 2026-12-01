package main

import (
	"strings"
	"testing"
	"time"

	"github.com/kjhaber/wn/internal/wn"
)

func TestMoveCmdQualified(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	out := runCmd(t, []string{"move", "b:def456", "a"})
	if !strings.Contains(out, "moved b:def456 → a:def456") {
		t.Errorf("out = %q", out)
	}
	aStore, _ := wn.NewFileStore(aDir)
	if _, err := aStore.Get("def456"); err != nil {
		t.Errorf("not in a: %v", err)
	}
	bStore, _ := wn.NewFileStore(bDir)
	if _, err := bStore.Get("def456"); err == nil {
		t.Error("still in b")
	}
}

func TestMoveCmdBareAutoGlobal(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	out := runCmd(t, []string{"move", "def456", "a"})
	if !strings.Contains(out, "moved b:def456 → a:def456") {
		t.Errorf("out = %q", out)
	}
	aStore, _ := wn.NewFileStore(aDir)
	if _, err := aStore.Get("def456"); err != nil {
		t.Errorf("not in a: %v", err)
	}
}

func TestMoveCmdCollision(t *testing.T) {
	setupTwoProjects(t)
	out := runCmd(t, []string{"move", "b:abc123", "a"})
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 2 || lines[1] != "id changed: abc123 already exists in a" {
		t.Errorf("out = %q", out)
	}
}

func TestMoveCmdUnknownProject(t *testing.T) {
	setupTwoProjects(t)
	_, err := runCmdErr(t, []string{"move", "b:def456", "nope"})
	if err == nil || !strings.Contains(err.Error(), "a, b") {
		t.Errorf("err = %v", err)
	}
}

func TestMoveCmdDepsRefusedThenDropDeps(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	bStore, _ := wn.NewFileStore(bDir)
	it, _ := bStore.Get("def456")
	it.DependsOn = []string{"abc123"}
	it.Updated = time.Now().UTC()
	if err := bStore.Put(it); err != nil {
		t.Fatal(err)
	}
	_, err := runCmdErr(t, []string{"move", "b:def456", "a"})
	want := "item def456 has dependencies (abc123); use --drop-deps to unlink and move"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	out := runCmd(t, []string{"move", "b:def456", "a", "--drop-deps"})
	if !strings.Contains(out, "moved b:def456 → a:def456") {
		t.Errorf("out = %q", out)
	}
}

func TestMoveCmdMissingArgs(t *testing.T) {
	setupTwoProjects(t)
	_, err := runCmdErr(t, []string{"move", "b:def456"})
	if err == nil || !strings.Contains(err.Error(), "accepts 2 arg(s)") {
		t.Errorf("err = %v", err)
	}
}
