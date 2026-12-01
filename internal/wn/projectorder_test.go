package wn

import (
	"sort"
	"strings"
	"testing"
)

func TestProjectLess(t *testing.T) {
	names := []string{"a", "m", "z"}
	sort.Slice(names, func(i, j int) bool { return ProjectLess("m")(names[i], names[j]) })
	if got := strings.Join(names, ","); got != "m,a,z" {
		t.Errorf("default m: got %s", got)
	}
	names = []string{"z", "m", "a"}
	sort.Slice(names, func(i, j int) bool { return ProjectLess("")(names[i], names[j]) })
	if got := strings.Join(names, ","); got != "a,m,z" {
		t.Errorf("no default: got %s", got)
	}
}
