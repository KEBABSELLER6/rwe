package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
	"uuid"
)

func (s *JobService) Start(ctx context.Context) {
	var wg sync.WaitGroup
	for range max(s.limits.Workers, 1) {
		wg.Go(func() { s.work(ctx) })
	}
	s.prune(time.Now())
	prune := time.NewTicker(pruneInterval)
	defer prune.Stop()
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case now := <-prune.C:
			s.prune(now)
		}
	}
}

func (s *JobService) work(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-s.queue:
			s.run(ctx, id)
		}
	}
}

func (s *JobService) run(ctx context.Context, id uuid.UUID) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	s.mu.Lock()
	job := s.jobs[id]
	if job.Status == JobCancelled {
		s.mu.Unlock()
		return
	}
	job.Status = JobRunning
	job.StartedAt = time.Now()
	job.cancel = cancel
	spec, artifacts := job.spec, job.artifactPaths
	s.saveOrWarn(job)
	s.notifyLocked()
	s.mu.Unlock()

	phases := newPhaseTimer()
	code, collected, err := s.runOnCopy(ctx, id, spec, artifacts, phases)
	phases.log(id)
	s.workspaces.Release(job.WorkspaceID)

	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.saveOrWarn(job)
	job.FinishedAt = time.Now()
	job.DurationMS = job.FinishedAt.Sub(job.StartedAt).Milliseconds()
	job.PhasesMS = phases.ms
	job.Artifacts = collected
	switch {
	case err != nil && errors.Is(context.Cause(ctx), errCancelled):
		job.Status = JobCancelled
	case errors.Is(err, context.DeadlineExceeded):
		job.Status = JobTimeout
		job.Error = fmt.Sprintf("timed out after %s", spec.Timeout)
	case err != nil:
		job.Status = JobError
		job.Error = err.Error()
	case code == 0:
		job.Status = JobPassed
		job.ExitCode = &code
	default:
		job.Status = JobFailed
		job.ExitCode = &code
	}
	s.notifyLocked()
}

func (s *JobService) runOnCopy(ctx context.Context, id uuid.UUID, spec RunSpec, artifacts []string, t *phaseTimer) (int, []Artifact, error) {
	filesDir := s.jobFilesDir(id)
	defer s.useCaches(spec.Caches)()
	defer func() {
		forceRemoveAll(filesDir)
		t.done("cleanup")
	}()
	err := copyTree(filesDir, spec.FilesDir)
	if err != nil {
		err = fmt.Errorf("copy workspace for job: %w", err)
	} else {
		err = prepareCaches(spec.Caches, filesDir)
	}
	t.done("copy")
	if err != nil {
		return -1, nil, err
	}
	spec.FilesDir = filesDir
	return s.runWithLog(ctx, id, spec, artifacts, t)
}

func (s *JobService) runWithLog(ctx context.Context, id uuid.UUID, spec RunSpec, artifacts []string, t *phaseTimer) (int, []Artifact, error) {
	log, err := os.OpenFile(s.logPath(id), os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return -1, nil, err
	}
	code, runErr := s.runner.Run(ctx, spec, log)
	t.done("run")
	s.runner.Remove(spec.Name)
	t.done("cleanup")
	collected := s.collectArtifacts(filepath.Dir(s.logPath(id)), artifacts, log)
	t.done("artifacts")
	return code, collected, errors.Join(runErr, log.Close())
}

type phaseTimer struct {
	last  time.Time
	order []string
	ms    map[string]int64
}

func newPhaseTimer() *phaseTimer {
	return &phaseTimer{last: time.Now(), ms: map[string]int64{}}
}

func (t *phaseTimer) done(phase string) {
	now := time.Now()
	if _, seen := t.ms[phase]; !seen {
		t.order = append(t.order, phase)
	}
	t.ms[phase] += now.Sub(t.last).Milliseconds()
	t.last = now
}

func (t *phaseTimer) log(id uuid.UUID) {
	attrs := []any{"job", id}
	for _, phase := range t.order {
		attrs = append(attrs, phase, time.Duration(t.ms[phase])*time.Millisecond)
	}
	slog.Info("job phases", attrs...)
}
