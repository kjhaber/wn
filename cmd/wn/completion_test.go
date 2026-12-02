package main

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func completionCmd(t *testing.T, flags map[string]string) *cobra.Command {
	t.Helper()
	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().StringP("project", "p", "", "")
	cmd.Flags().BoolP("global", "g", false, "")
	for k, v := range flags {
		if err := cmd.Flags().Set(k, v); err != nil {
			t.Fatal(err)
		}
	}
	return cmd
}

func candidateIDs(c []string) []string {
	out := make([]string, len(c))
	for i, s := range c {
		out[i], _, _ = strings.Cut(s, "\t")
	}
	sort.Strings(out)
	return out
}

func TestCompleteProjectNames(t *testing.T) {
	setupTwoProjects(t)
	got, dir := completeProjectNames(completionCmd(t, nil), nil, "b")
	if !reflect.DeepEqual(got, []string{"b"}) {
		t.Errorf("got %v", got)
	}
	if dir != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("dir = %v", dir)
	}
}

func TestCompleteItemIDsQualifiedPrefix(t *testing.T) {
	setupTwoProjects(t)
	got, _ := completeItemIDs(completionCmd(t, nil), nil, "b:")
	if want := []string{"b:abc123", "b:def456"}; !reflect.DeepEqual(candidateIDs(got), want) {
		t.Errorf("got %v", got)
	}
	for _, c := range got {
		if !strings.Contains(c, "\t") {
			t.Errorf("no description in %q", c)
		}
	}
}

func TestCompleteItemIDsGlobal(t *testing.T) {
	setupTwoProjects(t)
	got, _ := completeItemIDs(completionCmd(t, nil), nil, "")
	want := []string{"a:abc123", "b:abc123", "b:def456"}
	if !reflect.DeepEqual(candidateIDs(got), want) {
		t.Errorf("got %v", got)
	}
}

func TestCompleteItemIDsProjectScope(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	t.Chdir(aDir)
	got, _ := completeItemIDs(completionCmd(t, nil), nil, "")
	if want := []string{"abc123"}; !reflect.DeepEqual(candidateIDs(got), want) {
		t.Errorf("got %v", got)
	}
	got, _ = completeItemIDs(completionCmd(t, map[string]string{"project": "b"}), nil, "")
	if want := []string{"abc123", "def456"}; !reflect.DeepEqual(candidateIDs(got), want) {
		t.Errorf("-p b: got %v", got)
	}
}

func TestRegisterCompletionsWires(t *testing.T) {
	root := newRootCmd()
	registerCompletions(root)
	show, _, err := root.Find([]string{"show"})
	if err != nil || show.ValidArgsFunction == nil {
		t.Fatalf("show not wired: %v", err)
	}
	if _, ok := root.GetFlagCompletionFunc("project"); !ok {
		t.Error("-p has no completion function")
	}
}

func TestCompleteDoArgsShape(t *testing.T) {
	setupTwoProjects(t)
	root := newRootCmd()
	registerCompletions(root)
	do, _, err := root.Find([]string{"do"})
	if err != nil || do.ValidArgsFunction == nil {
		t.Fatalf("do not wired: %v", err)
	}
	// Arg 0 (runner) must not offer item ids.
	got, _ := do.ValidArgsFunction(completionCmd(t, nil), nil, "")
	if len(got) != 0 {
		t.Errorf("arg 0 offered %v, want no item ids", got)
	}
	// Arg 1 offers ids.
	got, _ = do.ValidArgsFunction(completionCmd(t, nil), []string{"runner"}, "")
	if want := []string{"a:abc123", "b:abc123", "b:def456"}; !reflect.DeepEqual(candidateIDs(got), want) {
		t.Errorf("arg 1 got %v", got)
	}
}
