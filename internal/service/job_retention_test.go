package service

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestJobRetention_PrunesOnlyExpiredLogs(t *testing.T) {
	for _, tc := range []struct {
		name      string
		retention time.Duration
		age       time.Duration
		wantLog   bool
	}{
		{"expired", time.Hour, 2 * time.Hour, false},
		{"recent", time.Hour, time.Minute, true},
		{"disabled", 0, 1000 * time.Hour, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newJobEnv(t, exitWith(0, nil, "hello\n"))
			limits := DefaultJobLimits
			limits.LogRetention = tc.retention
			jobs, err := NewJobService(t.TempDir(), t.TempDir(), env.ws, env.runner, limits)
			if err != nil {
				t.Fatal(err)
			}
			job, err := jobs.Submit(env.request())
			if err != nil {
				t.Fatal(err)
			}
			jobs.run(t.Context(), job.ID)
			finished, _ := jobs.Get(job.ID)

			jobs.pruneLogs(finished.FinishedAt.Add(tc.age))

			_, err = os.Stat(jobs.logPath(job.ID))
			if gotLog := err == nil; gotLog != tc.wantLog {
				t.Errorf("log exists = %v, want %v (stat err %v)", gotLog, tc.wantLog, err)
			}
			if _, err := os.Stat(jobs.statePath(job.ID)); err != nil {
				t.Errorf("job state removed: %v", err)
			}
			if got, err := jobs.Get(job.ID); err != nil || got.Status != JobPassed {
				t.Errorf("get after prune = %s, %v; want passed", got.Status, err)
			}
		})
	}
}

func TestJobRetention_KeepsUnfinishedJobLogs(t *testing.T) {
	env := newJobEnv(t, exitWith(0, nil, ""))
	jobs, err := NewJobService(t.TempDir(), t.TempDir(), env.ws, env.runner, DefaultJobLimits)
	if err != nil {
		t.Fatal(err)
	}
	job, err := jobs.Submit(env.request())
	if err != nil {
		t.Fatal(err)
	}

	jobs.pruneLogs(time.Now().Add(365 * 24 * time.Hour))

	if _, err := os.Stat(jobs.logPath(job.ID)); err != nil {
		t.Errorf("queued job log removed: %v", err)
	}
}

func TestJobRetention_PrunedLogsFollowAsEmpty(t *testing.T) {
	env := newJobEnv(t, exitWith(0, nil, "hello\n"))
	job, err := env.jobs.Submit(env.request())
	if err != nil {
		t.Fatal(err)
	}
	waitFinished(t, env.jobs, job.ID)
	if err := os.Remove(env.jobs.logPath(job.ID)); err != nil {
		t.Fatal(err)
	}

	var lines int
	err = env.jobs.FollowLogs(t.Context(), job.ID, func([]byte) error { lines++; return nil })
	if err != nil || lines != 0 {
		t.Errorf("follow pruned log = %d lines, %v; want 0, nil", lines, err)
	}
}

func TestJobRetention_PrunesExpiredArtifacts(t *testing.T) {
	for _, tc := range []struct {
		name      string
		retention time.Duration
		age       time.Duration
		wantKept  bool
	}{
		{"expired", time.Hour, 2 * time.Hour, false},
		{"recent", time.Hour, time.Minute, true},
		{"disabled", 0, 1000 * time.Hour, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newJobEnv(t, func(_ context.Context, spec RunSpec, _ io.Writer) (int, error) {
				return 0, os.WriteFile(filepath.Join(spec.FilesDir, "out.txt"), []byte("x"), 0o644)
			})
			limits := DefaultJobLimits
			limits.ArtifactRetention = tc.retention
			jobs, err := NewJobService(t.TempDir(), t.TempDir(), env.ws, env.runner, limits)
			if err != nil {
				t.Fatal(err)
			}
			req := env.request()
			req.Artifacts = []string{"out.txt"}
			job, err := jobs.Submit(req)
			if err != nil {
				t.Fatal(err)
			}
			jobs.run(t.Context(), job.ID)
			finished, _ := jobs.Get(job.ID)

			jobs.pruneArtifacts(finished.FinishedAt.Add(tc.age))

			_, err = os.Stat(jobs.artifactsDir(job.ID))
			if kept := err == nil; kept != tc.wantKept {
				t.Errorf("artifacts kept = %v, want %v (stat err %v)", kept, tc.wantKept, err)
			}
			if _, err := os.Stat(jobs.logPath(job.ID)); err != nil {
				t.Errorf("job log removed with the artifacts: %v", err)
			}
		})
	}
}

func TestJobRetention_PrunesExpiredJobs(t *testing.T) {
	for _, tc := range []struct {
		name      string
		retention time.Duration
		age       time.Duration
		wantJob   bool
	}{
		{"expired", time.Hour, 2 * time.Hour, false},
		{"recent", time.Hour, time.Minute, true},
		{"disabled", 0, 1000 * time.Hour, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newJobEnv(t, exitWith(0, nil, "hello\n"))
			limits := withLimits(func(l *JobLimits) { l.JobRetention = tc.retention })
			jobs, err := NewJobService(t.TempDir(), t.TempDir(), env.ws, env.runner, limits)
			if err != nil {
				t.Fatal(err)
			}
			job, err := jobs.Submit(env.request())
			if err != nil {
				t.Fatal(err)
			}
			jobs.run(t.Context(), job.ID)
			finished, _ := jobs.Get(job.ID)

			jobs.pruneJobs(finished.FinishedAt.Add(tc.age))

			_, err = jobs.Get(job.ID)
			if gotJob := err == nil; gotJob != tc.wantJob {
				t.Errorf("job listed = %v, want %v (get err %v)", gotJob, tc.wantJob, err)
			}
			_, err = os.Stat(filepath.Dir(jobs.statePath(job.ID)))
			if gotDir := err == nil; gotDir != tc.wantJob {
				t.Errorf("job dir exists = %v, want %v (stat err %v)", gotDir, tc.wantJob, err)
			}
		})
	}
}

func TestJobRetention_KeepsUnfinishedJobs(t *testing.T) {
	env := newJobEnv(t, exitWith(0, nil, ""))
	limits := withLimits(func(l *JobLimits) { l.JobRetention = time.Hour })
	jobs, err := NewJobService(t.TempDir(), t.TempDir(), env.ws, env.runner, limits)
	if err != nil {
		t.Fatal(err)
	}
	job, err := jobs.Submit(env.request())
	if err != nil {
		t.Fatal(err)
	}

	jobs.pruneJobs(time.Now().Add(365 * 24 * time.Hour))

	if _, err := jobs.Get(job.ID); err != nil {
		t.Errorf("queued job pruned: %v", err)
	}
}
