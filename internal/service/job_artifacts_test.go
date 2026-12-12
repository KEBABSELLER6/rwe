package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"uuid"
)

func TestJob_CollectsArtifacts(t *testing.T) {
	outside := t.TempDir()
	env := newJobEnv(t, func(_ context.Context, spec RunSpec, _ io.Writer) (int, error) {
		write := func(name, content string) {
			p := filepath.Join(spec.FilesDir, name)
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte(content), 0o644)
		}
		write("coverage.out", "12345")
		write("dist/a.bin", "aa")
		write("dist/sub/b.bin", "bbb")
		os.Symlink(outside, filepath.Join(spec.FilesDir, "escape"))
		return 1, nil
	})
	os.WriteFile(filepath.Join(outside, "secret"), []byte("x"), 0o644)

	req := env.request()
	req.Artifacts = []string{"coverage.out", "dist/", "missing.txt", "escape/secret"}
	job, err := env.jobs.Submit(req)
	if err != nil {
		t.Fatal(err)
	}
	done := waitFinished(t, env.jobs, job.ID)
	if done.Status != JobFailed {
		t.Fatalf("status = %s, want failed jobs to keep their artifacts too", done.Status)
	}

	want := []Artifact{{Path: "coverage.out", Size: 5}, {Path: "dist", Size: 5}}
	if !slices.Equal(done.Artifacts, want) {
		t.Errorf("artifacts = %v, want %v", done.Artifacts, want)
	}
	artifacts := filepath.Join(filepath.Dir(env.jobs.logPath(job.ID)), artifactsDirName)
	if got, _ := os.ReadFile(filepath.Join(artifacts, "dist", "sub", "b.bin")); string(got) != "bbb" {
		t.Errorf("dist/sub/b.bin = %q, want it kept after the job copy is removed", got)
	}
	if _, err := os.Stat(filepath.Join(outside, "secret")); err != nil {
		t.Errorf("file outside the job dir was moved: %v", err)
	}

	log, _ := os.ReadFile(env.jobs.logPath(job.ID))
	for _, line := range []string{"artifact missing.txt not found", "artifact escape/secret not found"} {
		if !strings.Contains(string(log), line) {
			t.Errorf("log %q does not mention %q", log, line)
		}
	}
}

func TestValidateArtifacts(t *testing.T) {
	tests := []struct {
		name  string
		paths []string
	}{
		{"parent", []string{"../x"}},
		{"absolute", []string{"/etc/passwd"}},
		{"whole workspace", []string{"."}},
		{"duplicate", []string{"dist", "dist/"}},
		{"nested", []string{"dist/a", "dist"}},
		{"too many", slices.Repeat([]string{"x"}, maxArtifacts+1)},
		{"bad pattern", []string{"reports/[a-"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := validateArtifacts(tt.paths); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("err = %v, want ErrInvalidInput", err)
			}
		})
	}

	got, err := validateArtifacts([]string{"dist/", "./coverage.out", "distx"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"dist", "coverage.out", "distx"}; !slices.Equal(got, want) {
		t.Errorf("clean = %v, want %v", got, want)
	}
}

func TestJob_DownloadArtifacts(t *testing.T) {
	env := newJobEnv(t, func(_ context.Context, spec RunSpec, _ io.Writer) (int, error) {
		os.MkdirAll(filepath.Join(spec.FilesDir, "dist"), 0o755)
		os.WriteFile(filepath.Join(spec.FilesDir, "dist", "a.bin"), []byte("aa"), 0o755)
		os.Symlink("/etc/passwd", filepath.Join(spec.FilesDir, "dist", "link"))
		return 0, os.WriteFile(filepath.Join(spec.FilesDir, "coverage.out"), []byte("cov"), 0o644)
	})
	req := env.request()
	req.Artifacts = []string{"dist", "coverage.out"}
	job, err := env.jobs.Submit(req)
	if err != nil {
		t.Fatal(err)
	}
	waitFinished(t, env.jobs, job.ID)

	root, err := env.jobs.OpenArtifacts(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var buf bytes.Buffer
	if err := WriteTarGz(&buf, root.FS()); err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	zr, err := gzip.NewReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(tr)
		got[hdr.Name] = fmt.Sprintf("%o %s", hdr.Mode&0o777, body)
	}
	want := map[string]string{"coverage.out": "644 cov", "dist/": "755 ", "dist/a.bin": "755 aa"}
	if !maps.Equal(got, want) {
		t.Errorf("tar entries = %v, want %v (symlinks skipped)", got, want)
	}
}

func TestJob_OpenArtifactsErrors(t *testing.T) {
	release := make(chan struct{})
	env := newJobEnv(t, func(_ context.Context, spec RunSpec, _ io.Writer) (int, error) {
		<-release
		return 0, os.WriteFile(filepath.Join(spec.FilesDir, "out.txt"), []byte("x"), 0o644)
	})
	req := env.request()
	req.Artifacts = []string{"out.txt"}
	running, err := env.jobs.Submit(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.jobs.OpenArtifacts(running.ID); !errors.Is(err, ErrConflict) {
		t.Errorf("unfinished job: err = %v, want ErrConflict", err)
	}
	close(release)
	waitFinished(t, env.jobs, running.ID)

	plain, err := env.jobs.Submit(env.request())
	if err != nil {
		t.Fatal(err)
	}
	waitFinished(t, env.jobs, plain.ID)
	if _, err := env.jobs.OpenArtifacts(plain.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("job without artifacts: err = %v, want ErrNotFound", err)
	}
	if _, err := env.jobs.OpenArtifacts(uuid.NewV7()); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown job: err = %v, want ErrNotFound", err)
	}

	os.RemoveAll(filepath.Join(filepath.Dir(env.jobs.logPath(running.ID)), artifactsDirName))
	if _, err := env.jobs.OpenArtifacts(running.ID); !errors.Is(err, ErrGone) {
		t.Errorf("expired artifacts: err = %v, want ErrGone", err)
	}
}

func TestJob_DropsArtifactsOverSizeLimit(t *testing.T) {
	env := newJobEnv(t, func(_ context.Context, spec RunSpec, _ io.Writer) (int, error) {
		os.WriteFile(filepath.Join(spec.FilesDir, "a.bin"), make([]byte, 6), 0o644)
		return 0, os.WriteFile(filepath.Join(spec.FilesDir, "b.bin"), make([]byte, 6), 0o644)
	})
	limits := DefaultJobLimits
	limits.ArtifactMaxSize = 10
	jobs, err := NewJobService(t.TempDir(), t.TempDir(), env.ws, env.runner, limits)
	if err != nil {
		t.Fatal(err)
	}
	req := env.request()
	req.Artifacts = []string{"a.bin", "b.bin"}
	job, err := jobs.Submit(req)
	if err != nil {
		t.Fatal(err)
	}
	jobs.run(t.Context(), job.ID)

	done, _ := jobs.Get(job.ID)
	if done.Status != JobPassed || done.Artifacts != nil {
		t.Errorf("status = %s, artifacts = %v; want passed with no artifacts", done.Status, done.Artifacts)
	}
	if _, err := os.Stat(jobs.artifactsDir(job.ID)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("artifacts dir kept over the limit: %v", err)
	}
	if log, _ := os.ReadFile(jobs.logPath(job.ID)); !strings.Contains(string(log), "over the 10 byte limit") {
		t.Errorf("log %q does not mention the limit", log)
	}
}

func TestJob_CollectsArtifactGlobs(t *testing.T) {
	env := newJobEnv(t, func(_ context.Context, spec RunSpec, _ io.Writer) (int, error) {
		for _, name := range []string{"reports/a/junit.xml", "reports/b/junit.xml", "reports/b/other.txt", "out/x.log", "out/y.log", "out/z.txt"} {
			p := filepath.Join(spec.FilesDir, name)
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte("1"), 0o644)
		}
		return 0, nil
	})
	req := env.request()
	req.Artifacts = []string{"reports/*/junit.xml", "o*", "out/*.log", "*.none"}
	job, err := env.jobs.Submit(req)
	if err != nil {
		t.Fatal(err)
	}
	done := waitFinished(t, env.jobs, job.ID)

	want := []Artifact{{Path: "out", Size: 3}, {Path: "reports/a/junit.xml", Size: 1}, {Path: "reports/b/junit.xml", Size: 1}}
	if !slices.Equal(done.Artifacts, want) {
		t.Errorf("artifacts = %v, want %v (globs expanded, paths inside out/ folded into it)", done.Artifacts, want)
	}
	if log, _ := os.ReadFile(env.jobs.logPath(job.ID)); !strings.Contains(string(log), "artifact *.none not found") {
		t.Errorf("log %q does not mention the empty glob", log)
	}
}

func TestJob_RemovesContainerBeforeCollectingArtifacts(t *testing.T) {
	env := newJobEnv(t, func(_ context.Context, spec RunSpec, _ io.Writer) (int, error) {
		os.MkdirAll(filepath.Join(spec.FilesDir, "dist"), 0o755)
		os.WriteFile(filepath.Join(spec.FilesDir, "dist", "a.bin"), []byte("aa"), 0o644)
		return -1, context.DeadlineExceeded
	})
	env.runner.remove = func(string) {
		env.runner.mu.Lock()
		filesDir := env.runner.specs[0].FilesDir
		env.runner.mu.Unlock()
		os.WriteFile(filepath.Join(filesDir, "dist", "late.bin"), []byte("bbb"), 0o644)
	}

	req := env.request()
	req.Artifacts = []string{"dist/"}
	job, err := env.jobs.Submit(req)
	if err != nil {
		t.Fatal(err)
	}
	done := waitFinished(t, env.jobs, job.ID)

	if want := []Artifact{{Path: "dist", Size: 5}}; !slices.Equal(done.Artifacts, want) {
		t.Errorf("artifacts = %v, want %v with the write made before removal", done.Artifacts, want)
	}
}
