package main

import (
	"bytes"
	"testing"
)

// TestRootDoesNotPrintErrors pins that cobra leaves error printing to main(),
// which prints each error exactly once.
func TestRootDoesNotPrintErrors(t *testing.T) {
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	var errBuf bytes.Buffer
	root := newRootCmd()
	root.SetErr(&errBuf)
	root.SetArgs([]string{"move"}) // wrong arg count: always an error
	_ = captureStdout(t, func() {
		if err := root.Execute(); err == nil {
			t.Fatal("expected an error")
		}
	})
	if bytes.Contains(errBuf.Bytes(), []byte("accepts 2 arg(s)")) {
		t.Errorf("cobra printed the error itself; main() prints it too:\n%s", errBuf.String())
	}
}

func TestFormatCLIError(t *testing.T) {
	if got := formatCLIError(errString("boom")); got != "Error: boom" {
		t.Errorf("formatCLIError = %q, want %q", got, "Error: boom")
	}
}

type errString string

func (e errString) Error() string { return string(e) }
