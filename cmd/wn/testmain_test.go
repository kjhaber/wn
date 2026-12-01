package main

import (
	"os"
	"testing"
)

// TestMain isolates the whole test run from the user's real wn config dir and
// settings env vars. Per-test t.Setenv still overrides these.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "wn-test-config-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("WN_CONFIG_DIR", dir)
	_ = os.Unsetenv("WN_SETTINGS_USER")
	_ = os.Unsetenv("WN_SETTINGS_USER_LOCAL")
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
