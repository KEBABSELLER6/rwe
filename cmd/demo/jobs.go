package main

import (
	"io/fs"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/KEBABSELLER6/rwe/internal/handler"
	"github.com/KEBABSELLER6/rwe/internal/service"
)

type jobService struct {
	handler.JobService
	jobs []service.Job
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

type scriptedJob struct {
	id, workspace         uuid.UUID
	image                 string
	command               []string
	log                   string
	submit, start, finish time.Duration
	status                service.JobStatus
	exit                  *int
	err                   string
	phases                map[string]int64
	artifacts             string
}

type timeline []scriptedJob

func (tl timeline) steps() []time.Duration {
	steps := []time.Duration{0}
	for _, job := range tl {
		for _, t := range []time.Duration{job.submit, job.start, job.finish} {
			if t > 0 && !slices.Contains(steps, t) {
				steps = append(steps, t)
			}
		}
	}
	slices.Sort(steps)
	return steps
}

func (tl timeline) at(t time.Duration, now time.Time) *jobService {
	s := &jobService{}
	for _, sj := range tl {
		if sj.submit > t {
			continue
		}
		job := service.Job{
			ID: sj.id, WorkspaceID: sj.workspace, Image: sj.image, Command: sj.command,
			Status: service.JobQueued, CreatedAt: now.Add(sj.submit),
		}
		if t >= sj.start {
			job.Status, job.StartedAt = service.JobRunning, now.Add(sj.start)
		}
		if t >= sj.finish {
			job.Status, job.FinishedAt, job.DurationMS = sj.status, now.Add(sj.finish), (sj.finish - sj.start).Milliseconds()
			job.ExitCode, job.Error, job.PhasesMS, job.Artifacts = sj.exit, sj.err, sj.phases, artifactList(sj.artifacts)
		}
		s.jobs = append(s.jobs, job)
	}
	slices.SortFunc(s.jobs, func(a, b service.Job) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return s
}

func scriptedJobs() timeline {
	ok, lint, cargo := 0, 1, 101
	sec := func(f float64) time.Duration { return time.Duration(f * float64(time.Second)) }
	job := func(id string, ws uuid.UUID, image string, command []string, log string, submit, wait, run time.Duration, status service.JobStatus, exit *int, phases map[string]int64) scriptedJob {
		return scriptedJob{
			id: mustUUID(id), workspace: ws, image: image, command: command, log: log,
			submit: submit, start: submit + wait, finish: submit + wait + run, status: status, exit: exit, phases: phases,
		}
	}

	tl := timeline{
		job("019b1f3d-2a40-7b11-8e02-6c1f5d3b9a27", api, "golang:1.27", []string{"go", "test", "-race", "./..."}, "go-test-race.log",
			sec(2), sec(0.4), sec(9.6), service.JobPassed, &ok, map[string]int64{"copy": 230, "run": 9250, "cleanup": 120}),
		job("019b1f3d-4c81-7e25-9a13-0b7e2c6d4f58", web, "node:24", []string{"npm", "run", "build"}, "npm-build.log",
			sec(4), sec(0.4), sec(11.6), service.JobPassed, &ok, map[string]int64{"copy": 610, "run": 10680, "artifacts": 120, "cleanup": 190}),
		job("019b1f3d-6e12-7a39-b524-9d3a8f1e0c64", core, "rust:1.92", []string{"cargo", "clippy", "--", "-D", "warnings"}, "cargo-clippy.log",
			sec(6), sec(6.2), sec(9.8), service.JobFailed, &cargo, map[string]int64{"copy": 340, "run": 9260, "cleanup": 200}),

		job("019b1f3c-0e11-7a20-8c41-3f9d2e7a6b15", api, "golang:1.27", []string{"go", "test", "./..."}, "go-test.log",
			-2*time.Minute, sec(0.3), sec(4.7), service.JobPassed, &ok, map[string]int64{"copy": 210, "run": 4380, "cleanup": 110}),
		job("019b1f39-7b02-7c3e-9d52-a1c4e8f05d73", web, "node:24", []string{"npm", "run", "lint"}, "npm-lint.log",
			-9*time.Minute, sec(0.3), sec(11.2), service.JobFailed, &lint, map[string]int64{"copy": 640, "run": 10350, "cleanup": 210}),
		job("019b1f33-5a90-7e14-8b63-c27d1f4a9e08", core, "rust:1.92", []string{"cargo", "build", "--release"}, "cargo-build.log",
			-26*time.Minute, sec(0.3), sec(94), service.JobPassed, &ok, map[string]int64{"copy": 380, "run": 93440, "cleanup": 180}),
		job("019b1f2e-3c77-7f05-a2e6-48b0d9c3f162", api, "golangci/golangci-lint:v2.7", []string{"golangci-lint", "run", "-v"}, "golangci-lint.log",
			-47*time.Minute, sec(0.3), sec(2.3), service.JobPassed, &ok, map[string]int64{"copy": 190, "run": 2010, "cleanup": 100}),
		job("019b1f21-9f40-7b88-b175-6e2a0c8d4f39", web, "mcr.microsoft.com/playwright:v1.57.0", []string{"npx", "playwright", "test"}, "playwright.log",
			-2*time.Hour-10*time.Minute, sec(0.3), 10*time.Minute, service.JobTimeout, nil, map[string]int64{"copy": 720, "run": 599100, "cleanup": 180}),
		job("019b1f12-6d03-7a91-c8f4-93e5b17a0c26", core, "rust:1.92", []string{"cargo", "test"}, "cargo-test.log",
			-5*time.Hour-20*time.Minute, sec(0.3), sec(38), service.JobFailed, &cargo, map[string]int64{"copy": 350, "run": 37410, "cleanup": 240}),
	}
	tl[1].artifacts = "npm-build"
	tl[7].err = "timed out after 10m0s"
	return tl
}

func artifactList(dir string) []service.Artifact {
	if dir == "" {
		return nil
	}
	var out []service.Artifact
	err := fs.WalkDir(artifactsFS, "artifacts/"+dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, service.Artifact{Path: strings.TrimPrefix(path, "artifacts/"+dir+"/"), Size: info.Size()})
		return nil
	})
	if err != nil {
		panic(err)
	}
	return out
}

func mustUUID(s string) uuid.UUID {
	id, err := uuid.Parse(s)
	if err != nil {
		panic(err)
	}
	return id
}
