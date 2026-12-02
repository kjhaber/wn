package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func markerEditor(t *testing.T) {
	t.Helper()
	script := filepath.Join(t.TempDir(), "ed.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho MARKER >> \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", script)
}

func TestSettingsEditProjectFileFlag(t *testing.T) {
	dir, _ := setupWnRoot(t)
	t.Chdir(dir)
	t.Setenv("WN_SETTINGS_USER", filepath.Join(t.TempDir(), "user.json"))
	t.Setenv("WN_SETTINGS_USER_LOCAL", "")
	markerEditor(t)
	runCmd(t, []string{"settings", "edit", "--project-file"})
	data, err := os.ReadFile(filepath.Join(dir, ".wn", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "MARKER") {
		t.Errorf("project settings not edited: %q", data)
	}
}

func TestSettingsEditHonorsProjectFlag(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	t.Setenv("WN_SETTINGS_USER", filepath.Join(t.TempDir(), "user.json"))
	t.Setenv("WN_SETTINGS_USER_LOCAL", "")
	markerEditor(t)
	runCmd(t, []string{"-p", "b", "settings", "edit", "--project-file"})
	data, err := os.ReadFile(filepath.Join(bDir, ".wn", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "MARKER") {
		t.Errorf("b settings not edited: %q", data)
	}
	if _, err := os.Stat(filepath.Join(aDir, ".wn", "settings.json")); err == nil {
		t.Errorf("a settings should not have been touched")
	}
}

func TestSettingsUnknownProjectErrors(t *testing.T) {
	setupTwoProjects(t)
	_, err := runCmdErr(t, []string{"-p", "typo", "settings", "get", "sort"})
	if err == nil || !strings.Contains(err.Error(), "typo") || !strings.Contains(err.Error(), "a") || !strings.Contains(err.Error(), "b") {
		t.Fatalf("err = %v", err)
	}
}

func TestSettingsOutsideProjectFallsBack(t *testing.T) {
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	t.Setenv("WN_ROOT", "")
	userPath := filepath.Join(t.TempDir(), "user.json")
	if err := os.WriteFile(userPath, []byte(`{"sort":"created:asc"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WN_SETTINGS_USER", userPath)
	t.Chdir(t.TempDir())
	out := runCmd(t, []string{"settings", "get", "sort"})
	if strings.TrimSpace(out) != "created:asc" {
		t.Errorf("out = %q", out)
	}
}
