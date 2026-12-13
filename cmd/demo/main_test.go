package main

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestBuildPrefixesEveryPath(t *testing.T) {
	out := t.TempDir()
	svc := scriptedJobs(time.Now())
	if err := build(out, "/rwe", svc); err != nil {
		t.Fatal(err)
	}

	unprefixed := regexp.MustCompile(`="/(?:rwe/)?`)
	pages := 0
	err := fs.WalkDir(os.DirFS(out), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".html") {
			return err
		}
		pages++
		body, err := os.ReadFile(out + "/" + path)
		if err != nil {
			return err
		}
		for _, m := range unprefixed.FindAllString(string(body), -1) {
			if m != `="/rwe/` {
				t.Errorf("%s: absolute path without /rwe prefix", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := len(svc.jobs) + 2 + (len(svc.statuses())+1)*(len(svc.workspaces())+1); pages != want {
		t.Errorf("got %d pages, want %d", pages, want)
	}
}
