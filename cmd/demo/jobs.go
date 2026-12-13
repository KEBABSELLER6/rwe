package main

import (
	"slices"
	"time"
	"uuid"

	"github.com/KEBABSELLER6/rwe/internal/handler"
	"github.com/KEBABSELLER6/rwe/internal/service"
)

type jobService struct {
	handler.JobService
	jobs []service.Job
	logs map[uuid.UUID]string
}

func (s *jobService) List(filter service.JobFilter) ([]service.Job, error) {
	var out []service.Job
	for _, job := range s.jobs {
		if s.matches(job, filter.WorkspaceID) && (len(filter.Statuses) == 0 || slices.Contains(filter.Statuses, job.Status)) {
			out = append(out, job)
		}
	}
	return out, nil
}

func (s *jobService) Get(id uuid.UUID) (service.Job, error) {
	for _, job := range s.jobs {
		if job.ID == id {
			return job, nil
		}
	}
	return service.Job{}, service.ErrNotFound
}

func (s *jobService) CountByStatus(workspaceID uuid.UUID) map[service.JobStatus]int {
	counts := map[service.JobStatus]int{}
	for _, job := range s.jobs {
		if s.matches(job, workspaceID) {
			counts[job.Status]++
		}
	}
	return counts
}

func (s *jobService) Workers() int {
	return 2
}

func (s *jobService) statuses() []string {
	all := []service.JobStatus{
		service.JobQueued, service.JobRunning, service.JobPassed, service.JobFailed,
		service.JobTimeout, service.JobError, service.JobCancelled,
	}
	out := make([]string, len(all))
	for i, status := range all {
		out[i] = string(status)
	}
	return out
}

func (s *jobService) workspaces() []string {
	var out []string
	for _, job := range s.jobs {
		if id := job.WorkspaceID.String(); !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func (s *jobService) matches(job service.Job, workspaceID uuid.UUID) bool {
	return workspaceID == uuid.Nil() || job.WorkspaceID == workspaceID
}

var (
	api  = mustUUID("019b1f0a-4c2e-7d31-9a10-5e0c3a7f2b41")
	web  = mustUUID("019b1f0a-4c2e-7d31-9a10-8d4e61c0a9f7")
	core = mustUUID("019b1f0a-4c2e-7d31-9a10-2b7f9e15c3d8")
)

func scriptedJobs(now time.Time) *jobService {
	s := &jobService{logs: map[uuid.UUID]string{}}
	add := func(id string, ws uuid.UUID, image string, command []string, status service.JobStatus, exit int, ago, took time.Duration, phases map[string]int64, log string) *service.Job {
		created := now.Add(-ago)
		job := service.Job{
			ID: mustUUID(id), WorkspaceID: ws, Image: image, Command: command, Status: status,
			ExitCode: &exit, CreatedAt: created, StartedAt: created.Add(300 * time.Millisecond),
			FinishedAt: created.Add(300*time.Millisecond + took), DurationMS: took.Milliseconds(), PhasesMS: phases,
		}
		s.jobs = append(s.jobs, job)
		s.logs[job.ID] = log
		return &s.jobs[len(s.jobs)-1]
	}

	add("019b1f3c-0e11-7a20-8c41-3f9d2e7a6b15", api, "golang:1.27", []string{"go", "test", "./..."}, service.JobPassed, 0,
		2*time.Minute, 4700*time.Millisecond, map[string]int64{"copy": 210, "run": 4380, "cleanup": 110}, "go-test.log")
	add("019b1f39-7b02-7c3e-9d52-a1c4e8f05d73", web, "node:24", []string{"npm", "run", "lint"}, service.JobFailed, 1,
		9*time.Minute, 11200*time.Millisecond, map[string]int64{"copy": 640, "run": 10350, "cleanup": 210}, "npm-lint.log")
	add("019b1f33-5a90-7e14-8b63-c27d1f4a9e08", core, "rust:1.92", []string{"cargo", "build", "--release"}, service.JobPassed, 0,
		26*time.Minute, 94*time.Second, map[string]int64{"copy": 380, "run": 92800, "artifacts": 640, "cleanup": 180}, "cargo-build.log").Artifacts =
		[]service.Artifact{{Path: "target/release/core", Size: 8_912_384}}
	add("019b1f2e-3c77-7f05-a2e6-48b0d9c3f162", api, "golangci/golangci-lint:v2.7", []string{"golangci-lint", "run", "-v"}, service.JobPassed, 0,
		47*time.Minute, 2300*time.Millisecond, map[string]int64{"copy": 190, "run": 2010, "cleanup": 100}, "golangci-lint.log")
	timeout := add("019b1f21-9f40-7b88-b175-6e2a0c8d4f39", web, "mcr.microsoft.com/playwright:v1.57.0", []string{"npx", "playwright", "test"}, service.JobTimeout, 0,
		2*time.Hour+10*time.Minute, 10*time.Minute, map[string]int64{"copy": 720, "run": 599100, "cleanup": 180}, "playwright.log")
	timeout.ExitCode, timeout.Error = nil, "timed out after 10m0s"
	add("019b1f12-6d03-7a91-c8f4-93e5b17a0c26", core, "rust:1.92", []string{"cargo", "test"}, service.JobFailed, 101,
		5*time.Hour+20*time.Minute, 38*time.Second, map[string]int64{"copy": 350, "run": 37410, "cleanup": 240}, "cargo-test.log")
	return s
}

func mustUUID(s string) uuid.UUID {
	id, err := uuid.Parse(s)
	if err != nil {
		panic(err)
	}
	return id
}
