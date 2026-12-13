package main

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestBuild(t *testing.T) {
	out := t.TempDir()
	tl := scriptedJobs()
	if err := build(out, "/rwe", tl, time.Now()); err != nil {
		t.Fatal(err)
	}

	absolute := regexp.MustCompile(`="/(?:rwe/)?`)
	pages := 0
	err := fs.WalkDir(os.DirFS(out), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".html") || path == "index.html" {
			return err
		}
		pages++
		body, err := os.ReadFile(out + "/" + path)
		if err != nil {
			return err
		}
		for _, m := range absolute.FindAllString(string(body), -1) {
			if m != `="/rwe/` {
				t.Errorf("%s: absolute path without /rwe prefix", path)
			}
		}
		if !strings.Contains(string(body), `<script src="/rwe/demo.js" data-app="/rwe/ui/static/app.js?v=`) {
			t.Errorf("%s: app.js not loaded through demo.js", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	final := tl.at(tl.steps()[len(tl.steps())-1], time.Now())
	want := 1 + len(tl)
	want += len(tl.steps()) * ((len(final.statuses())+1)*(len(final.workspaces())+1) + len(tl))
	if pages != want {
		t.Errorf("got %d pages, want %d", pages, want)
	}
}

func TestTimelineFitsTwoWorkers(t *testing.T) {
	tl := scriptedJobs()
	now := time.Now()
	for _, step := range tl.steps() {
		busy := 0
		for _, job := range tl.at(step, now).jobs {
			if job.Status == "running" {
				busy++
			}
		}
		if busy > 2 {
			t.Errorf("at %s: %d jobs running on 2 workers", step, busy)
		}
	}
}
