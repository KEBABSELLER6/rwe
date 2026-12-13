package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/KEBABSELLER6/rwe/internal/handler"
	"github.com/KEBABSELLER6/rwe/internal/service"
)

//go:embed logs
var logsFS embed.FS

//go:embed artifacts
var artifactsFS embed.FS

//go:embed demo.js
var demoJS string

func main() {
	out := flag.String("out", "_site", "output directory")
	base := flag.String("base", "/rwe", "path the site is served under")
	flag.Parse()

	if err := build(*out, *base, scriptedJobs(), time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}

var appScript = regexp.MustCompile(`<script src="/ui/static/app.js(\?v=\w+)" defer></script>`)

type demoTimeline struct {
	Now   int64                `json:"now"`
	Steps []int64              `json:"steps"`
	Jobs  map[string]demoTimes `json:"jobs"`
}

type demoTimes struct {
	Start  int64             `json:"start"`
	Finish int64             `json:"finish"`
	Status service.JobStatus `json:"status"`
}

func build(out, base string, tl timeline, now time.Time) error {
	prefix := strings.NewReplacer(`="/ui/`, `="`+base+`/ui/`, `="/jobs/`, `="`+base+`/jobs/`)
	render := func(svc *jobService, path, file string) error {
		router := handler.NewRouter(nil, svc, slog.New(slog.DiscardHandler))
		body, err := get(router, path)
		if err != nil {
			return err
		}
		page := appScript.ReplaceAllString(string(body), `<script src="`+base+`/demo.js" data-app="`+base+`/ui/static/app.js$1"></script>`)
		return write(out, file, prefix.Replace(page))
	}

	steps := tl.steps()
	final := tl.at(steps[len(steps)-1], now)
	meta := demoTimeline{Now: now.UnixMilli(), Jobs: map[string]demoTimes{}}
	for _, step := range steps {
		meta.Steps = append(meta.Steps, step.Milliseconds())
	}

	if err := write(out, "index.html", redirect(base+"/ui/")); err != nil {
		return err
	}
	if err := write(out, "demo.js", demoJS); err != nil {
		return err
	}
	for _, name := range []string{"app.css", "app.js"} {
		if err := render(final, "/ui/static/"+name, "ui/static/"+name); err != nil {
			return err
		}
	}
	if err := render(final, "/ui/", "ui/index.html"); err != nil {
		return err
	}
	for _, sj := range tl {
		id := sj.id.String()
		meta.Jobs[id] = demoTimes{Start: sj.start.Milliseconds(), Finish: sj.finish.Milliseconds(), Status: sj.status}
		if err := render(final, "/ui/jobs/"+id, "ui/jobs/"+id+"/index.html"); err != nil {
			return err
		}
		log, err := logsFS.ReadFile("logs/" + sj.log)
		if err != nil {
			return err
		}
		if err := write(out, "jobs/"+id+"/logs.txt", string(log)); err != nil {
			return err
		}
		if sj.artifacts != "" {
			if err := writeArtifacts(out, id, sj.artifacts); err != nil {
				return err
			}
		}
	}

	for i, step := range steps {
		svc := tl.at(step, now)
		dir := fmt.Sprintf("steps/%d/", i)
		for _, status := range append([]string{"all"}, final.statuses()...) {
			for _, ws := range append([]string{"all"}, final.workspaces()...) {
				q := url.Values{}
				if status != "all" {
					q.Set("status", status)
				}
				if ws != "all" {
					q.Set("workspace", ws)
				}
				if err := render(svc, "/ui/?"+q.Encode(), dir+"views/"+status+"/"+ws+".html"); err != nil {
					return err
				}
			}
		}
		for _, sj := range tl {
			id := sj.id.String()
			if err := render(tl.at(max(step, sj.submit), now), "/ui/jobs/"+id, dir+"jobs/"+id+".html"); err != nil {
				return err
			}
		}
	}

	body, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return write(out, "timeline.json", string(body))
}

func get(h http.Handler, path string) ([]byte, error) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	body, _ := io.ReadAll(rec.Result().Body)
	if rec.Code != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %d %s", path, rec.Code, body)
	}
	return body, nil
}

func write(out, name, body string) error {
	path := filepath.Join(out, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(body), 0o644)
}

func writeArtifacts(out, id, dir string) error {
	sub, err := fs.Sub(artifactsFS, "artifacts/"+dir)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := service.WriteTarGz(&buf, sub); err != nil {
		return err
	}
	return write(out, "jobs/"+id+"/artifacts", buf.String())
}

func redirect(to string) string {
	return `<!DOCTYPE html><meta http-equiv="refresh" content="0; url=` + to + `"><a href="` + to + `">rwe demo</a>`
}
