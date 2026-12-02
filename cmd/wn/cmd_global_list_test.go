package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/kjhaber/wn/internal/wn"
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

func TestNextGlobalSetsCurrentInOwningProject(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	runCmd(t, []string{"done", "a:abc123"})
	runCmd(t, []string{"done", "b:abc123"})
	aBefore, err := wn.ReadMeta(aDir)
	if err != nil {
		t.Fatal(err)
	}
	out := runCmd(t, []string{"next"})
	if !strings.Contains(out, "  b:def456: ") {
		t.Errorf("out = %q", out)
	}
	bm, err := wn.ReadMeta(bDir)
	if err != nil {
		t.Fatal(err)
	}
	if bm.CurrentID != "def456" {
		t.Errorf("b current = %q", bm.CurrentID)
	}
	am, err := wn.ReadMeta(aDir)
	if err != nil {
		t.Fatal(err)
	}
	if am.CurrentID != aBefore.CurrentID {
		t.Errorf("a current changed: %q -> %q", aBefore.CurrentID, am.CurrentID)
	}
}

func TestNextGlobalClaim(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	runCmd(t, []string{"done", "a:abc123"})
	runCmd(t, []string{"done", "b:abc123"})
	out := runCmd(t, []string{"next", "--claim", "30m"})
	if !strings.Contains(out, "b:def456") || !strings.Contains(out, "claimed for 30m") {
		t.Errorf("out = %q", out)
	}
	store, err := wn.NewFileStore(bDir)
	if err != nil {
		t.Fatal(err)
	}
	it, err := store.Get("def456")
	if err != nil {
		t.Fatal(err)
	}
	if it.InProgressUntil.IsZero() {
		t.Error("InProgressUntil not set")
	}
}

func TestNextGlobalNone(t *testing.T) {
	setupTwoProjects(t)
	for _, id := range []string{"a:abc123", "b:abc123", "b:def456"} {
		runCmd(t, []string{"done", id})
	}
	out := runCmd(t, []string{"next"})
	if !strings.Contains(out, "No next task.") {
		t.Errorf("out = %q", out)
	}
}

func TestNextProjectScopeUnchanged(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	t.Chdir(aDir)
	out := runCmd(t, []string{"next"})
	if !strings.Contains(out, "  abc123: ") || strings.Contains(out, "a:abc123") {
		t.Errorf("out = %q", out)
	}
}

func TestListGlobalDefaultGroupFirst(t *testing.T) {
	setupTwoProjects(t)
	path, err := wn.SettingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := wn.SettingsSetValue(path, "default_project", "b"); err != nil {
		t.Fatal(err)
	}
	out := runCmd(t, []string{"list"})
	ia, ib := strings.Index(out, "--- a ---"), strings.Index(out, "--- b ---")
	if ia < 0 || ib < 0 || ib > ia {
		t.Fatalf("expected b before a: %q", out)
	}
}

// pickStdin replaces os.Stdin with the given input for the test's duration.
func pickStdin(t *testing.T, input string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdin
	os.Stdin = r
	t.Cleanup(func() {
		os.Stdin = orig
		_ = r.Close()
	})
	if _, err := w.WriteString(input); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
}

// pickIndexOf runs a cancelled pick (empty stdin line) and returns the 1-based
// row number of the given qualified id in the numbered list.
func pickIndexOf(t *testing.T, args []string, qid string) string {
	t.Helper()
	t.Setenv("WN_PICKER", "numbered")
	pickStdin(t, "\n")
	out := runCmd(t, args)
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && strings.TrimSuffix(f[1], ":") == qid {
			return strings.TrimSuffix(f[0], ".")
		}
	}
	t.Fatalf("%s not listed in %q", qid, out)
	return ""
}

func TestPickGlobalSetsCurrentInOwningProject(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	n := pickIndexOf(t, []string{"pick"}, "b:def456")
	pickStdin(t, n+"\n")
	out := runCmd(t, []string{"pick"})
	if !strings.Contains(out, "b:def456") {
		t.Errorf("out = %q, want qualified id", out)
	}
	meta, err := wn.ReadMeta(bDir)
	if err != nil {
		t.Fatal(err)
	}
	if meta.CurrentID != "def456" {
		t.Errorf("b CurrentID = %q, want def456", meta.CurrentID)
	}
}

func TestPickGlobalFilters(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	aStore, err := wn.NewFileStore(aDir)
	if err != nil {
		t.Fatal(err)
	}
	it, err := aStore.Get("abc123")
	if err != nil {
		t.Fatal(err)
	}
	it.Done = true
	if err := aStore.Put(it); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WN_PICKER", "numbered")
	pickStdin(t, "\n")
	out := runCmd(t, []string{"pick", "--done"})
	if !strings.Contains(out, "a:abc123") {
		t.Errorf("done item missing: %q", out)
	}
	if strings.Contains(out, "b:def456") || strings.Contains(out, "b:abc123") {
		t.Errorf("undone items listed with --done: %q", out)
	}
}

func TestPickGlobalDashErrors(t *testing.T) {
	setupTwoProjects(t)
	_, err := runCmdErr(t, []string{"pick", "-"})
	if err == nil || !strings.Contains(err.Error(), "no project in scope") {
		t.Errorf("err = %v, want no project in scope", err)
	}
}

func TestPickProjectScopeUnchanged(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	t.Chdir(aDir)
	t.Setenv("WN_PICKER", "numbered")
	pickStdin(t, "1\n")
	out := runCmd(t, []string{"pick"})
	if strings.Contains(out, "a:") || strings.Contains(out, "b:") {
		t.Errorf("project-scope pick should use bare ids: %q", out)
	}
	meta, err := wn.ReadMeta(aDir)
	if err != nil {
		t.Fatal(err)
	}
	if meta.CurrentID != "abc123" {
		t.Errorf("CurrentID = %q, want abc123", meta.CurrentID)
	}
}
