package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KEBABSELLER6/rwe/internal/client"
)

func TestStatsTool(t *testing.T) {
	dir := t.TempDir()
	for i := range 3 {
		if err := client.SaveRun(dir, client.RunRecord{JobID: fmt.Sprint("job-", i), Status: client.JobPassed}); err != nil {
			t.Fatal(err)
		}
	}
	tool := statsTool(config{dir: dir})

	for raw, want := range map[string]string{`{"limit": 2}`: "last 2 runs", `{}`: "last 3 runs", `{"limit": 0}`: "last 3 runs"} {
		got, err := tool.Call(t.Context(), []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(got, want) {
			t.Errorf("stats %s = %q, want it to start with %q", raw, got, want)
		}
	}
}

func TestProjectSubdir(t *testing.T) {
	root := t.TempDir()
	for dir, want := range map[string]string{
		"":                              "",
		".":                             "",
		"apps/api/":                     "apps/api",
		"apps/./api":                    "apps/api",
		".github":                       ".github",
		filepath.Join(root, "apps/api"): "apps/api",
		root:                            "",
	} {
		if got, err := projectSubdir(root, dir); err != nil || got != want {
			t.Errorf("projectSubdir(%q) = %q, %v; want %q", dir, got, err, want)
		}
	}
	for _, dir := range []string{"..", "../other", "apps/../../x", filepath.Dir(root)} {
		if got, err := projectSubdir(root, dir); err == nil {
			t.Errorf("projectSubdir(%q) = %q, want an error", dir, got)
		}
	}
}
