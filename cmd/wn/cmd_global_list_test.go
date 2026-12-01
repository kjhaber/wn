package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	defer func() { os.Stderr = old }()
	fn()
	_ = w.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	return buf.String()
}

func TestListGlobalGroupedByProject(t *testing.T) {
	setupTwoProjects(t)
	out := runCmd(t, []string{"list"})
	ia, ib := strings.Index(out, "--- a ---"), strings.Index(out, "--- b ---")
	if ia < 0 || ib < 0 || ia > ib {
		t.Fatalf("headers missing/out of order: %q", out)
	}
	for _, id := range []string{"a:abc123", "b:abc123", "b:def456"} {
		if !strings.Contains(out, id) {
			t.Errorf("missing %s in %q", id, out)
		}
	}
	found := false
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "a:abc123") {
			found = true
			if !strings.HasPrefix(l, "  a:abc123  ") {
				t.Errorf("line = %q", l)
			}
		}
	}
	if !found {
		t.Error("no a:abc123 line")
	}
}

func TestListGlobalFlagFromInsideProject(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	t.Chdir(aDir)
	out := runCmd(t, []string{"list", "-g"})
	if !strings.Contains(out, "b:def456") {
		t.Errorf("-g out = %q", out)
	}
	out = runCmd(t, []string{"list"})
	if strings.Contains(out, "b:def456") || strings.Contains(out, "---") {
		t.Errorf("plain out = %q", out)
	}
}

func TestListGlobalNoGroup(t *testing.T) {
	setupTwoProjects(t)
	out := runCmd(t, []string{"list", "--no-group"})
	if strings.Contains(out, "---") {
		t.Errorf("out = %q", out)
	}
	for _, id := range []string{"a:abc123", "b:abc123", "b:def456"} {
		if !strings.Contains(out, id) {
			t.Errorf("missing %s in %q", id, out)
		}
	}
}

func TestListGlobalGroupStatus(t *testing.T) {
	setupTwoProjects(t)
	out := runCmd(t, []string{"list", "--group", "status"})
	if !strings.Contains(out, "--- undone ---") || !strings.Contains(out, "a:abc123") || strings.Contains(out, "--- a ---") {
		t.Errorf("out = %q", out)
	}
}

func TestListGroupProjectRequiresGlobal(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	t.Chdir(aDir)
	_, err := runCmdErr(t, []string{"list", "--group", "project"})
	if err == nil || err.Error() != "--group project requires global scope (-g)" {
		t.Errorf("err = %v", err)
	}
}

func TestListGroupAndNoGroupConflict(t *testing.T) {
	setupTwoProjects(t)
	_, err := runCmdErr(t, []string{"list", "--group", "status", "--no-group"})
	if err == nil || err.Error() != "--group and --no-group cannot be used together" {
		t.Errorf("err = %v", err)
	}
}

func TestListGlobalJSONIgnoresDefaultGrouping(t *testing.T) {
	setupTwoProjects(t)
	out := runCmd(t, []string{"list", "--json"})
	var data struct {
		Items []struct {
			ID      string `json:"id"`
			Project string `json:"project"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(out), &data); err != nil {
		t.Fatalf("%v: %q", err, out)
	}
	if len(data.Items) != 3 {
		t.Fatalf("items = %d", len(data.Items))
	}
	for _, it := range data.Items {
		if it.Project == "" || !strings.HasPrefix(it.ID, it.Project+":") {
			t.Errorf("item = %+v", it)
		}
	}
}

func TestListProjectScopeJSONHasNoProjectField(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	t.Chdir(aDir)
	out := runCmd(t, []string{"list", "--json"})
	if strings.Contains(out, `"project"`) {
		t.Errorf("out = %q", out)
	}
}

func TestListGlobalSkipsMissingProject(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	if err := os.RemoveAll(bDir + "/.wn"); err != nil {
		t.Fatal(err)
	}
	var out string
	errOut := captureStderr(t, func() { out = runCmd(t, []string{"list"}) })
	if !strings.Contains(out, "a:abc123") {
		t.Errorf("out = %q", out)
	}
	if !strings.Contains(errOut, "skipping project b") {
		t.Errorf("stderr = %q", errOut)
	}
}
