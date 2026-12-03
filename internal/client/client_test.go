package client

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/KEBABSELLER6/rwe/internal/handler"
	"github.com/KEBABSELLER6/rwe/internal/service"
	"golang.org/x/oauth2"
)

type lsRunner struct{}

func (lsRunner) Remove(string) {}

func (lsRunner) Run(ctx context.Context, spec service.RunSpec, logs io.Writer) (int, error) {
	entries, err := os.ReadDir(filepath.Join(spec.FilesDir, spec.Workdir))
	if err != nil {
		return 0, err
	}
	for _, e := range entries {
		fmt.Fprintln(logs, e.Name())
	}
	fmt.Fprint(logs, "no trailing newline")
	return 3, nil
}

func newTestClient(t *testing.T) *Client {
	t.Helper()
	return newTestClientWith(t, lsRunner{})
}

func newTestClientWith(t *testing.T, runner service.Runner) *Client {
	t.Helper()
	return New(newTestServerURL(t, runner, ""), nil)
}

func newTestServerURL(t *testing.T, runner service.Runner, token string) string {
	t.Helper()
	data := t.TempDir()
	ws, err := service.NewWorkspaceService(filepath.Join(data, "workspaces"), service.DefaultWorkspaceLimits.Retention)
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := service.NewJobService(filepath.Join(data, "jobs"), filepath.Join(data, "caches"), ws, runner, service.DefaultJobLimits)
	if err != nil {
		t.Fatal(err)
	}
	go jobs.Start(t.Context())

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(handler.RequireAuth(token, nil, handler.NewRouter(ws, jobs, logger)))
	t.Cleanup(srv.Close)
	return srv.URL
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunSyncsAndStreamsLogs(t *testing.T) {
	c := newTestClient(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.txt": "a", "sub/b.txt": "b"})

	var lines []string
	job, _, err := c.Run(t.Context(), dir, JobSpec{Image: "img", Command: []string{"ls"}}, func(l string) { lines = append(lines, l) })
	if err != nil {
		t.Fatal(err)
	}

	if job.Status != JobFailed || job.ExitCode == nil || *job.ExitCode != 3 {
		t.Fatalf("job = %+v, want failed with exit 3", job)
	}
	want := []string{"a.txt", "sub", "no trailing newline"}
	if !slices.Equal(lines, want) {
		t.Fatalf("lines = %q, want %q", lines, want)
	}
}

func TestRunInWorkdir(t *testing.T) {
	c := newTestClient(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.txt": "a", "sub/b.txt": "b"})

	var lines []string
	_, rec, err := c.Run(t.Context(), dir, JobSpec{Image: "img", Command: []string{"ls"}, Workdir: "sub"}, func(l string) { lines = append(lines, l) })
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"b.txt", "no trailing newline"}; !slices.Equal(lines, want) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
	if rec.Dir != "sub" {
		t.Errorf("record dir = %q, want sub", rec.Dir)
	}
}

func TestRunSendsToken(t *testing.T) {
	url := newTestServerURL(t, lsRunner{}, "s3cret")
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.txt": "a"})
	spec := JobSpec{Image: "img", Command: []string{"ls"}}

	if _, _, err := New(url, oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "s3cret"})).Run(t.Context(), dir, spec, func(string) {}); err != nil {
		t.Fatalf("with token: %v", err)
	}
	_, _, err := New(url, nil).Run(t.Context(), dir, spec, func(string) {})
	if !isStatus(err, http.StatusUnauthorized) {
		t.Fatalf("without token: err = %v, want 401", err)
	}
}

type blockingRunner struct{ started chan string }

func (blockingRunner) Remove(string) {}

func (r blockingRunner) Run(ctx context.Context, spec service.RunSpec, logs io.Writer) (int, error) {
	r.started <- spec.Name
	<-ctx.Done()
	return -1, ctx.Err()
}

type failingTokens struct{ err error }

func (f failingTokens) Token() (*oauth2.Token, error) { return nil, f.err }

func TestLoginErrorFailsAtOnce(t *testing.T) {
	notLoggedIn := errors.New("not logged in, run rwe login")
	c := New(newTestServerURL(t, lsRunner{}, "s3cret"), failingTokens{notLoggedIn})

	var lines []string
	start := time.Now()
	_, err := c.FollowLogs(t.Context(), "some-job", func(line string) { lines = append(lines, line) })
	if !errors.Is(err, notLoggedIn) || strings.Contains(err.Error(), "cannot reach") {
		t.Errorf("err = %v, want the login error itself", err)
	}
	if len(lines) > 0 || time.Since(start) > reconnectDelay {
		t.Errorf("lines = %q after %s, want no reconnect attempts", lines, time.Since(start))
	}
}

func TestRunCancelStopsServerJob(t *testing.T) {
	runner := blockingRunner{started: make(chan string, 1)}
	c := newTestClientWith(t, runner)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.txt": "a"})

	ctx, cancel := context.WithCancel(t.Context())
	errc := make(chan error, 1)
	go func() {
		_, _, err := c.Run(ctx, dir, JobSpec{Image: "img", Command: []string{"sleep"}}, func(string) {})
		errc <- err
	}()
	id := strings.TrimPrefix(<-runner.started, "rwe-")
	cancel()
	if err := <-errc; !errors.Is(err, context.Canceled) {
		t.Fatalf("run err = %v, want context.Canceled", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		job, err := c.Job(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if job.Status == JobCancelled {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("server job status = %s, want cancelled", job.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSyncUploadsOnlyChanges(t *testing.T) {
	c := newTestClient(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"keep.txt": "keep", "edit.txt": "v1", "gone.txt": "x"})

	first, err := c.Sync(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if first.Uploaded != 0 || first.Files != 3 {
		t.Fatalf("first sync = %+v, want 3 files sent via create, nothing uploaded", first)
	}

	writeFiles(t, dir, map[string]string{"edit.txt": "v2", "new.txt": "v2"})
	os.Remove(filepath.Join(dir, "gone.txt"))

	second, err := c.Sync(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if second.WorkspaceID != first.WorkspaceID || second.Uploaded != 1 || second.Files != 3 {
		t.Fatalf("second sync = %+v, want same workspace, one deduplicated upload, 3 files", second)
	}
}

func TestSyncFilesOver20MiB(t *testing.T) {
	c := newTestClient(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"big.bin": string(randomBytes(t, 21<<20))})

	if _, err := c.Sync(t.Context(), dir); err != nil {
		t.Fatalf("create: %v", err)
	}

	writeFiles(t, dir, map[string]string{"big.bin": string(randomBytes(t, 21<<20))})
	synced, err := c.Sync(t.Context(), dir)
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if synced.Uploaded != 1 {
		t.Fatalf("sync = %+v, want the big file uploaded", synced)
	}
}

func randomBytes(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	rand.Read(b)
	return b
}

func TestSyncRecreatesUnknownWorkspace(t *testing.T) {
	c := newTestClient(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.txt": "a"})
	stale := "00000000-0000-7000-8000-000000000000"
	if err := saveWorkspaceID(dir, stale); err != nil {
		t.Fatal(err)
	}

	synced, err := c.Sync(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	saved, _ := loadWorkspaceID(dir)
	if synced.WorkspaceID == stale || saved != synced.WorkspaceID {
		t.Fatalf("workspace %q (saved %q), want a fresh one", synced.WorkspaceID, saved)
	}
}

func TestListFilesSkipsStateAndSymlinks(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.txt": "a", ".rwe/workspace": "id", "d/b.txt": "b"})
	if err := os.Symlink("a.txt", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}

	files, symlinks, err := ListFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	if got := strings.Join(files, ","); got != "a.txt,d/b.txt" {
		t.Fatalf("files = %s", got)
	}
	if !slices.Equal(symlinks, []string{"link"}) {
		t.Fatalf("symlinks = %v, want [link]", symlinks)
	}
}

func TestSymlinkWarning(t *testing.T) {
	if got := SymlinkWarning(nil); got != "" {
		t.Errorf("no symlinks: %q, want empty", got)
	}
	if got := SymlinkWarning([]string{"AGENTS.md"}); !strings.HasSuffix(got, ": AGENTS.md") {
		t.Errorf("one symlink: %q", got)
	}
	got := SymlinkWarning([]string{"a", "b", "c", "d", "e", "f", "g"})
	if !strings.HasPrefix(got, "skipped 7 ") || !strings.HasSuffix(got, ": a, b, c, d, e and 2 more") {
		t.Errorf("seven symlinks: %q", got)
	}
}

func TestBuildManifestMarksExecutables(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"run.sh": "#!/bin/sh", "notes.txt": "hi"})
	if err := os.Chmod(filepath.Join(dir, "run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}

	tree, err := BuildManifest(dir, []string{"notes.txt", "run.sh"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tree.Executable, []string{"run.sh"}) {
		t.Errorf("executable = %v, want [run.sh]", tree.Executable)
	}
	if tree.Sizes["run.sh"] != 9 || tree.Sizes["notes.txt"] != 2 {
		t.Errorf("sizes = %v", tree.Sizes)
	}
}
