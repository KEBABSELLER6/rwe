package main

import (
	"embed"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/KEBABSELLER6/rwe/internal/handler"
)

//go:embed logs
var logsFS embed.FS

//go:embed demo.js
var demoJS string

func main() {
	out := flag.String("out", "_site", "output directory")
	base := flag.String("base", "/rwe", "path the site is served under")
	flag.Parse()

	if err := build(*out, *base, scriptedJobs(time.Now())); err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}

func build(out, base string, svc *jobService) error {
	router := handler.NewRouter(nil, svc, slog.New(slog.DiscardHandler))
	prefix := strings.NewReplacer(
		`<script src="/ui/static/app.js`, `<script src="`+base+`/demo.js"></script>
<script src="`+base+`/ui/static/app.js`,
		`="/ui/`, `="`+base+`/ui/`,
		`="/jobs/`, `="`+base+`/jobs/`,
	)

	page := func(path, file string) error {
		body, err := get(router, path)
		if err != nil {
			return err
		}
		return write(out, file, prefix.Replace(string(body)))
	}

	if err := write(out, "index.html", redirect(base+"/ui/")); err != nil {
		return err
	}
	if err := write(out, "demo.js", demoJS); err != nil {
		return err
	}
	if err := page("/ui/", "ui/index.html"); err != nil {
		return err
	}
	for _, status := range append([]string{"all"}, svc.statuses()...) {
		for _, ws := range append([]string{"all"}, svc.workspaces()...) {
			q := url.Values{}
			if status != "all" {
				q.Set("status", status)
			}
			if ws != "all" {
				q.Set("workspace", ws)
			}
			if err := page("/ui/?"+q.Encode(), "ui/views/"+status+"/"+ws+".html"); err != nil {
				return err
			}
		}
	}
	for _, name := range []string{"app.css", "app.js"} {
		if err := page("/ui/static/"+name, "ui/static/"+name); err != nil {
			return err
		}
	}
	for _, job := range svc.jobs {
		if err := page("/ui/jobs/"+job.ID.String(), "ui/jobs/"+job.ID.String()+"/index.html"); err != nil {
			return err
		}
		log, err := logsFS.ReadFile("logs/" + svc.logs[job.ID])
		if err != nil {
			return err
		}
		if err := write(out, "jobs/"+job.ID.String()+"/logs.txt", string(log)); err != nil {
			return err
		}
	}
	return nil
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

func redirect(to string) string {
	return `<!DOCTYPE html><meta http-equiv="refresh" content="0; url=` + to + `"><a href="` + to + `">rwe demo</a>`
}
