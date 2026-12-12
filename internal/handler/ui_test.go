package handler

import (
	"net/http"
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
		{"", []string{shortID(a.ID), shortID(b.ID), "status-passed", "build"}, nil},
		{"?workspace=" + wsA.ID.String(), []string{shortID(a.ID), "clear"}, []string{shortID(b.ID)}},
		{"?status=failed", []string{"No jobs."}, []string{shortID(a.ID)}},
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
	for _, s := range []string{job.ID.String(), ws.ID.String(), "status-passed", "img", "build", "/root/go/pkg/mod", "out.txt", "5 B", "/jobs/" + job.ID.String() + "/artifacts"} {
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

func TestCSSIsCached(t *testing.T) {
	srv := newTestServer(t)
	resp, err := http.Get(srv.URL + "/ui/static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Errorf("content-type = %q", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("cache-control = %q", cc)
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
	if got := phases(map[string]int64{"run": 1500, "pull": 200}); got != "pull 200ms, run 1.5s" {
		t.Errorf("phases = %q", got)
	}
	if got := size(3 << 20); got != "3.0 MiB" {
		t.Errorf("size = %q", got)
	}
}
