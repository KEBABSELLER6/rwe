package handler

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/KEBABSELLER6/rwe/internal/service"
)

type scriptRunner struct{}

func (scriptRunner) Remove(string) {}

func (scriptRunner) Run(ctx context.Context, spec service.RunSpec, logs io.Writer) (int, error) {
	fmt.Fprint(logs, "hello\nworld\n")
	return 0, os.WriteFile(filepath.Join(spec.FilesDir, "out.txt"), []byte("built"), 0o644)
}

type blockingRunner struct{ started chan struct{} }

func (blockingRunner) Remove(string) {}

func (r blockingRunner) Run(ctx context.Context, spec service.RunSpec, logs io.Writer) (int, error) {
	close(r.started)
	<-ctx.Done()
	return -1, ctx.Err()
}

func submit(t *testing.T, srv *httptest.Server, ws service.Workspace, extra string) service.Job {
	t.Helper()
	body := fmt.Sprintf(`{"expected_hash":%q,"image":"img","command":["build"]%s}`, ws.ManifestHash, extra)
	status, raw := do(t, "POST", srv.URL+"/workspaces/"+ws.ID.String()+"/jobs", "application/json", []byte(body))
	if status != http.StatusCreated {
		t.Fatalf("submit = %d %s", status, raw)
	}
	var job service.Job
	if err := json.Unmarshal(raw, &job); err != nil {
		t.Fatal(err)
	}
	return job
}

func followLogs(t *testing.T, srv *httptest.Server, id string) (string, http.Header) {
	t.Helper()
	resp, err := http.Get(srv.URL + "/jobs/" + id + "/logs")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw), resp.Header
}

func finalJob(t *testing.T, stream string) service.Job {
	t.Helper()
	_, done, ok := strings.Cut(stream, "event: done\ndata: ")
	if !ok {
		t.Fatalf("stream has no done event:\n%s", stream)
	}
	var job service.Job
	if err := json.Unmarshal([]byte(strings.TrimSuffix(done, "\n\n")), &job); err != nil {
		t.Fatalf("done event: %v\n%s", err, stream)
	}
	return job
}

func TestSubmitWithWorkdir(t *testing.T) {
	srv := newTestServer(t)
	ws := createWorkspace(t, srv, map[string]string{"apps/api/build.sh": "true"})

	job := submit(t, srv, ws, `,"workdir":"apps/api"`)
	followLogs(t, srv, job.ID.String())
	if job.Workdir != "apps/api" {
		t.Errorf("workdir = %q, want apps/api", job.Workdir)
	}
}

func listJobs(t *testing.T, srv *httptest.Server, query string) []string {
	t.Helper()
	status, raw := do(t, "GET", srv.URL+"/jobs"+query, "", nil)
	if status != http.StatusOK {
		t.Fatalf("list = %d %s", status, raw)
	}
	var list JobList
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, job := range list.Jobs {
		ids = append(ids, job.ID.String())
	}
	return ids
}

func TestListJobs(t *testing.T) {
	srv := newTestServer(t)
	if got := listJobs(t, srv, ""); len(got) != 0 {
		t.Fatalf("empty server lists %v", got)
	}

	wsA := createWorkspace(t, srv, map[string]string{"a.txt": "a"})
	wsB := createWorkspace(t, srv, map[string]string{"b.txt": "b"})
	first := submit(t, srv, wsA, "")
	followLogs(t, srv, first.ID.String())
	second := submit(t, srv, wsB, "")
	followLogs(t, srv, second.ID.String())
	a, b := first.ID.String(), second.ID.String()

	tests := []struct {
		query string
		want  []string
	}{
		{"", []string{b, a}},
		{"?workspace=" + wsA.ID.String(), []string{a}},
		{"?status=passed&status=running", []string{b, a}},
		{"?status=failed", []string{}},
		{"?limit=1", []string{b}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			if got := listJobs(t, srv, tt.query); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestJobRequestsRejected(t *testing.T) {
	srv := newTestServer(t)
	ws := createWorkspace(t, srv, map[string]string{"a.txt": "a"})
	jobsPath := "/workspaces/" + ws.ID.String() + "/jobs"
	stale := strings.Repeat("0", 64)

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{"submit with stale expected_hash", "POST", jobsPath, `{"expected_hash":"` + stale + `","image":"img","command":["true"]}`, 409},
		{"submit with typo'd key", "POST", jobsPath, `{"expected_hash":"` + ws.ManifestHash + `","image":"img","command":["true"],"timout_seconds":5}`, 400},
		{"submit with missing workdir", "POST", jobsPath, `{"expected_hash":"` + ws.ManifestHash + `","image":"img","command":["true"],"workdir":"nope"}`, 400},
		{"submit without command", "POST", jobsPath, `{"expected_hash":"` + ws.ManifestHash + `","image":"img"}`, 400},
		{"submit with bad workspace id", "POST", "/workspaces/nope/jobs", `{"expected_hash":"` + ws.ManifestHash + `","image":"img","command":["true"]}`, 400},
		{"get with bad id", "GET", "/jobs/nope", "", 400},
		{"get unknown job", "GET", "/jobs/" + unknownID, "", 404},
		{"logs of unknown job", "GET", "/jobs/" + unknownID + "/logs", "", 404},
		{"artifacts of unknown job", "GET", "/jobs/" + unknownID + "/artifacts", "", 404},
		{"cancel unknown job", "DELETE", "/jobs/" + unknownID, "", 404},
		{"list with bad workspace id", "GET", "/jobs?workspace=nope", "", 400},
		{"list with unknown status", "GET", "/jobs?status=done", "", 400},
		{"list with non-numeric limit", "GET", "/jobs?limit=ten", "", 400},
		{"list with too large limit", "GET", "/jobs?limit=501", "", 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, raw := do(t, tt.method, srv.URL+tt.path, "application/json", []byte(tt.body))
			if status != tt.want {
				t.Errorf("status = %d, want %d; body %s", status, tt.want, raw)
			}
		})
	}
}

func TestLogsStreamLinesThenDone(t *testing.T) {
	srv := newTestServer(t)
	ws := createWorkspace(t, srv, map[string]string{"a.txt": "a"})
	job := submit(t, srv, ws, "")

	stream, header := followLogs(t, srv, job.ID.String())
	if ct := header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("content-type = %q, want text/event-stream", ct)
	}
	if !strings.HasPrefix(stream, "data: hello\n\ndata: world\n\nevent: done\n") {
		t.Errorf("stream does not start with the log lines and then done:\n%s", stream)
	}
	if final := finalJob(t, stream); final.ID != job.ID || final.Status != service.JobPassed {
		t.Errorf("final job = %s %s, want %s passed", final.ID, final.Status, job.ID)
	}
}

func TestEventsStreamSignalsChanges(t *testing.T) {
	srv := newTestServer(t)
	ws := createWorkspace(t, srv, map[string]string{"a.txt": "a"})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/jobs/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("content-type = %q, want text/event-stream", ct)
	}
	events := bufio.NewReader(resp.Body)
	if line, err := events.ReadString('\n'); err != nil || line != ": connected\n" {
		t.Fatalf("first line = %q, %v", line, err)
	}

	submit(t, srv, ws, "")
	for {
		line, err := events.ReadString('\n')
		if err != nil {
			t.Fatalf("no changed event after submit: %v", err)
		}
		if line == "event: changed\n" {
			return
		}
	}
}

func TestRawLog(t *testing.T) {
	srv := newTestServer(t)
	ws := createWorkspace(t, srv, map[string]string{"a.txt": "a"})
	job := submit(t, srv, ws, "")
	followLogs(t, srv, job.ID.String())

	resp, err := http.Get(srv.URL + "/jobs/" + job.ID.String() + "/logs.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "hello\nworld\n" {
		t.Errorf("raw log = %d %q, want 200 \"hello\\nworld\\n\"", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("content-type = %q", ct)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("raw log is not marked nosniff")
	}

	for path, want := range map[string]int{"/jobs/nope/logs.txt": http.StatusBadRequest, "/jobs/" + unknownID + "/logs.txt": http.StatusNotFound} {
		if status, raw := do(t, "GET", srv.URL+path, "", nil); status != want {
			t.Errorf("GET %s = %d %s, want %d", path, status, raw, want)
		}
	}
}

func TestRunningJobBlocksSyncAndArtifactsUntilCancelled(t *testing.T) {
	runner := blockingRunner{started: make(chan struct{})}
	srv, _ := newTestServerWith(t, runner)
	ws := createWorkspace(t, srv, map[string]string{"a.txt": "a"})
	job := submit(t, srv, ws, "")
	<-runner.started

	if status, raw := do(t, "POST", srv.URL+"/workspaces/"+ws.ID.String()+"/sync", "application/json", []byte(`{"files":{}}`)); status != http.StatusConflict {
		t.Errorf("sync while the job runs = %d %s, want 409", status, raw)
	}
	if status, raw := do(t, "GET", srv.URL+"/jobs/"+job.ID.String()+"/artifacts", "", nil); status != http.StatusConflict {
		t.Errorf("artifacts while the job runs = %d %s, want 409", status, raw)
	}
	if status, raw := do(t, "DELETE", srv.URL+"/jobs/"+job.ID.String(), "", nil); status != http.StatusAccepted {
		t.Errorf("cancel = %d %s, want 202", status, raw)
	}

	stream, _ := followLogs(t, srv, job.ID.String())
	if final := finalJob(t, stream); final.Status != service.JobCancelled {
		t.Errorf("final status = %s, want cancelled", final.Status)
	}
}

func TestArtifactsDownloadMissingAndExpired(t *testing.T) {
	srv, data := newTestServerWith(t, scriptRunner{})
	ws := createWorkspace(t, srv, map[string]string{"a.txt": "a"})

	with := submit(t, srv, ws, `,"artifacts":["out.txt"]`)
	followLogs(t, srv, with.ID.String())
	status, raw := do(t, "GET", srv.URL+"/jobs/"+with.ID.String()+"/artifacts", "", nil)
	if status != http.StatusOK {
		t.Fatalf("artifacts = %d %s, want 200", status, raw)
	}
	if names := tarNames(t, raw); len(names) != 1 || names[0] != "out.txt" {
		t.Errorf("archive holds %v, want [out.txt]", names)
	}

	without := submit(t, srv, ws, "")
	followLogs(t, srv, without.ID.String())
	if status, raw := do(t, "GET", srv.URL+"/jobs/"+without.ID.String()+"/artifacts", "", nil); status != http.StatusNotFound {
		t.Errorf("artifacts of a job without any = %d %s, want 404", status, raw)
	}

	if err := os.RemoveAll(filepath.Join(data, "jobs", with.ID.String(), "artifacts")); err != nil {
		t.Fatal(err)
	}
	if status, raw := do(t, "GET", srv.URL+"/jobs/"+with.ID.String()+"/artifacts", "", nil); status != http.StatusGone {
		t.Errorf("expired artifacts = %d %s, want 410", status, raw)
	}
}

func tarNames(t *testing.T, archive []byte) []string {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var names []string
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return names
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag == tar.TypeReg {
			names = append(names, hdr.Name)
		}
	}
}
