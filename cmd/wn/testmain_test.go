package main

import (
	"os"
	"testing"
)

// TestMain isolates the whole test run from the user's real wn config dir
// (settings and project registry) unless WN_CONFIG_DIR is already set.
func TestMain(m *testing.M) {
	if os.Getenv("WN_CONFIG_DIR") == "" {
		dir, err := os.MkdirTemp("", "wn-test-config-")
		if err != nil {
			panic(err)
		}
		_ = os.Setenv("WN_CONFIG_DIR", dir)
		code := m.Run()
		_ = os.RemoveAll(dir)
		os.Exit(code)
	}
	os.Exit(m.Run())
}
