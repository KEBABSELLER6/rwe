package service

import (
	"fmt"
	"slices"
	"strings"
	"uuid"
)

const (
	DefaultListLimit = 50
	MaxListLimit     = 500
)

var jobStatuses = []JobStatus{JobQueued, JobRunning, JobPassed, JobFailed, JobTimeout, JobError, JobCancelled}

type JobFilter struct {
	WorkspaceID uuid.UUID
	Statuses    []JobStatus
	Limit       int
}

func (f *JobFilter) validate() error {
	for _, status := range f.Statuses {
		if !slices.Contains(jobStatuses, status) {
			return fmt.Errorf("%w: unknown status %q", ErrInvalidInput, status)
		}
	}
	switch {
	case f.Limit == 0:
		f.Limit = DefaultListLimit
	case f.Limit < 0 || f.Limit > MaxListLimit:
		return fmt.Errorf("%w: limit must be between 1 and %d", ErrInvalidInput, MaxListLimit)
	}
	return nil
}

func (f *JobFilter) matches(job *Job) bool {
	if f.WorkspaceID != uuid.Nil() && job.WorkspaceID != f.WorkspaceID {
		return false
	}
	return len(f.Statuses) == 0 || slices.Contains(f.Statuses, job.Status)
}

func (s *JobService) List(filter JobFilter) ([]Job, error) {
	if err := filter.validate(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	jobs := []Job{}
	for _, job := range s.jobs {
		if filter.matches(job) {
			jobs = append(jobs, *job)
		}
	}
	s.mu.Unlock()

	slices.SortFunc(jobs, func(a, b Job) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(b.ID.String(), a.ID.String())
	})
	return jobs[:min(len(jobs), filter.Limit)], nil
}

func (s *JobService) CountByStatus(workspaceID uuid.UUID) map[JobStatus]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	counts := map[JobStatus]int{}
	for _, job := range s.jobs {
		if workspaceID == uuid.Nil() || job.WorkspaceID == workspaceID {
			counts[job.Status]++
		}
	}
	return counts
}

func (s *JobService) Workers() int {
	return max(s.limits.Workers, 1)
}
