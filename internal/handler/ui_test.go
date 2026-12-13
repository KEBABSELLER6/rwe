package handler

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestJobsPage(t *testing.T) {
	srv := newTestServer(t)
	wsA := createWorkspace(t, srv, map[string]string{"a.txt": "a"})
	wsB := createWorkspace(t, srv, map[string]string{"b.txt": "b"})
	a := submit(t, srv, wsA, "")
	followLogs(t, srv, a.ID.String())
	b := submit(t, srv, wsB, "")
	followLogs(t, srv, b.ID.String())

	tests := []struct {
		query     string
		want      []string
		notWanted []string
	}{
		{"", []string{shortID(a.ID), shortID(b.ID), "status-passed", "build", `<code class="muted">img</code>`, "all <b>2</b>", "passed <b>2</b>", "failed <b>0</b>", "0/1 workers busy", `data-events="/jobs/events"`}, nil},
		{"?workspace=" + wsA.ID.String(), []string{shortID(a.ID), "clear", "all <b>1</b>", "passed <b>1</b>"}, []string{shortID(b.ID)}},
		{"?status=failed", []string{"No jobs.", "passed <b>2</b>"}, []string{shortID(a.ID)}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			status, raw := do(t, "GET", srv.URL+"/ui/"+tt.query, "", nil)
			if status != http.StatusOK {
				t.Fatalf("status = %d %s", status, raw)
			}
			for _, s := range tt.want {
				if !strings.Contains(string(raw), s) {
					t.Errorf("page lacks %q", s)
				}
			}
			for _, s := range tt.notWanted {
				if strings.Contains(string(raw), s) {
					t.Errorf("page has %q", s)
				}
			}
		})
	}
}

func TestJobPage(t *testing.T) {
	srv := newTestServer(t)
	ws := createWorkspace(t, srv, map[string]string{"a.txt": "a"})
	job := submit(t, srv, ws, `,"artifacts":["out.txt"],"caches":["/root/go/pkg/mod"]`)
	followLogs(t, srv, job.ID.String())

	status, raw := do(t, "GET", srv.URL+"/ui/jobs/"+job.ID.String(), "", nil)
	if status != http.StatusOK {
		t.Fatalf("status = %d %s", status, raw)
	}
	for _, s := range []string{job.ID.String(), ws.ID.String(), "status-passed", "img", "build", "/root/go/pkg/mod", "out.txt", "5 B", "/jobs/" + job.ID.String() + "/artifacts", "exit <strong>0</strong>", `<span class="ph-run" style="flex-grow: `, `id="log-filter"`, `data-copy="` + job.ID.String() + `"`} {
		if !strings.Contains(string(raw), s) {
			t.Errorf("page lacks %q", s)
		}
	}

	_, page := do(t, "GET", srv.URL+"/ui/", "", nil)
	if !strings.Contains(string(page), `href="/ui/jobs/`+job.ID.String()+`"`) {
		t.Error("jobs list does not link to the job page")
	}
}

func TestJobPageRejected(t *testing.T) {
	srv := newTestServer(t)
	for path, want := range map[string]int{"/ui/jobs/nope": http.StatusBadRequest, "/ui/jobs/" + unknownID: http.StatusNotFound} {
		if status, raw := do(t, "GET", srv.URL+path, "", nil); status != want {
			t.Errorf("%s = %d %s, want %d", path, status, raw, want)
		}
	}
}

func TestJobsPageRejectsBadFilter(t *testing.T) {
	srv := newTestServer(t)
	if status, raw := do(t, "GET", srv.URL+"/ui/?status=nope", "", nil); status != http.StatusBadRequest {
		t.Errorf("status = %d %s, want 400", status, raw)
	}
}

func TestRootRedirectsToUI(t *testing.T) {
	srv := newTestServer(t)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, path := range []string{"/", "/ui"} {
		resp, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/ui/" {
			t.Errorf("%s = %d %q, want 302 /ui/", path, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
}

func TestStaticFiles(t *testing.T) {
	srv := newTestServer(t)
	for name, contentType := range map[string]string{"app.css": "text/css", "app.js": "text/javascript"} {
		resp, err := http.Get(srv.URL + staticURL(name))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s = %d", name, resp.StatusCode)
		}
		if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, contentType) {
			t.Errorf("%s content-type = %q", name, ct)
		}
		if cc := resp.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
			t.Errorf("%s cache-control = %q", name, cc)
		}
	}
	if status, _ := do(t, "GET", srv.URL+"/ui/static/nope.js", "", nil); status != http.StatusNotFound {
		t.Errorf("unknown static file = %d, want 404", status)
	}
}

func TestJobPageLogIsLiveOnlyWhileRunning(t *testing.T) {
	runner := blockingRunner{started: make(chan struct{})}
	srv, _ := newTestServerWith(t, runner)
	ws := createWorkspace(t, srv, map[string]string{"a.txt": "a"})
	job := submit(t, srv, ws, "")
	<-runner.started

	page := func() string {
		_, raw := do(t, "GET", srv.URL+"/ui/jobs/"+job.ID.String(), "", nil)
		return string(raw)
	}
	running := page()
	if !strings.Contains(running, `data-src="/jobs/`+job.ID.String()+`/logs" data-live`) {
		t.Error("running job's log is not live")
	}
	if !strings.Contains(running, "1/1 workers busy") {
		t.Error("header does not count the running job")
	}
	if strings.Contains(running, "data-events") {
		t.Error("running job's page still waits for it to start")
	}

	other := createWorkspace(t, srv, map[string]string{"b.txt": "b"})
	queued := submit(t, srv, other, "")
	_, raw := do(t, "GET", srv.URL+"/ui/jobs/"+queued.ID.String(), "", nil)
	if !strings.Contains(string(raw), `data-events="/jobs/events" data-job="/jobs/`+queued.ID.String()+`"`) {
		t.Error("queued job's page does not wait for it to start")
	}
	do(t, "DELETE", srv.URL+"/jobs/"+queued.ID.String(), "", nil)

	do(t, "DELETE", srv.URL+"/jobs/"+job.ID.String(), "", nil)
	followLogs(t, srv, job.ID.String())
	if strings.Contains(page(), "data-live") {
		t.Error("cancelled job's log is still live")
	}
}

func TestAgoAndTook(t *testing.T) {
	if got := ago(time.Now().Add(-90 * time.Second)); got != "1m ago" {
		t.Errorf("ago = %q", got)
	}
	if got := ago(time.Now().Add(-49 * time.Hour)); got != "2d ago" {
		t.Errorf("ago = %q", got)
	}
	if got := took(0); got != "—" {
		t.Errorf("took(0) = %q", got)
	}
	if got := took(41_234); got != "41.2s" {
		t.Errorf("took = %q", got)
	}
	if got := took(125_600); got != "2m6s" {
		t.Errorf("took = %q", got)
	}
	got := phases(map[string]int64{"cleanup": 3, "pull": 4, "run": 2, "copy": 1})
	if want := []phase{{"copy", 1}, {"run", 2}, {"cleanup", 3}, {"pull", 4}}; !slices.Equal(got, want) {
		t.Errorf("phases = %v, want %v", got, want)
	}
	if got := size(3 << 20); got != "3.0 MiB" {
		t.Errorf("size = %q", got)
	}
}
