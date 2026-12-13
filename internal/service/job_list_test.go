package service

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"
	"uuid"
)

func newListService(t *testing.T, jobs ...Job) *JobService {
	t.Helper()
	s, err := NewJobService(t.TempDir(), t.TempDir(), nil, nil, DefaultJobLimits)
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range jobs {
		s.jobs[job.ID] = &job
	}
	return s
}

func listIDs(t *testing.T, s *JobService, filter JobFilter) []uuid.UUID {
	t.Helper()
	jobs, err := s.List(filter)
	if err != nil {
		t.Fatal(err)
	}
	ids := []uuid.UUID{}
	for _, job := range jobs {
		ids = append(ids, job.ID)
	}
	return ids
}

func TestJobList_FiltersAndOrders(t *testing.T) {
	wsA, wsB := uuid.New(), uuid.New()
	start := time.Now()
	oldest := Job{ID: uuid.New(), WorkspaceID: wsA, Status: JobPassed, CreatedAt: start}
	middle := Job{ID: uuid.New(), WorkspaceID: wsB, Status: JobRunning, CreatedAt: start.Add(time.Second)}
	newest := Job{ID: uuid.New(), WorkspaceID: wsA, Status: JobQueued, CreatedAt: start.Add(2 * time.Second)}
	s := newListService(t, middle, oldest, newest)

	cases := []struct {
		name   string
		filter JobFilter
		want   []uuid.UUID
	}{
		{"all newest first", JobFilter{}, []uuid.UUID{newest.ID, middle.ID, oldest.ID}},
		{"workspace", JobFilter{WorkspaceID: wsA}, []uuid.UUID{newest.ID, oldest.ID}},
		{"statuses", JobFilter{Statuses: []JobStatus{JobQueued, JobRunning}}, []uuid.UUID{newest.ID, middle.ID}},
		{"workspace and status", JobFilter{WorkspaceID: wsA, Statuses: []JobStatus{JobRunning}}, []uuid.UUID{}},
		{"limit", JobFilter{Limit: 2}, []uuid.UUID{newest.ID, middle.ID}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := listIDs(t, s, tc.filter); !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestJobList_DefaultLimit(t *testing.T) {
	var jobs []Job
	for range DefaultListLimit + 1 {
		jobs = append(jobs, Job{ID: uuid.New(), Status: JobPassed, CreatedAt: time.Now()})
	}
	s := newListService(t, jobs...)

	if got := len(listIDs(t, s, JobFilter{})); got != DefaultListLimit {
		t.Errorf("got %d jobs, want %d", got, DefaultListLimit)
	}
}

func TestJobList_RejectsBadFilter(t *testing.T) {
	s := newListService(t)
	for _, filter := range []JobFilter{
		{Statuses: []JobStatus{"done"}},
		{Limit: -1},
		{Limit: MaxListLimit + 1},
	} {
		if _, err := s.List(filter); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("List(%+v) err = %v, want ErrInvalidInput", filter, err)
		}
	}
}

func TestJobList_CountByStatus(t *testing.T) {
	wsA, wsB := uuid.New(), uuid.New()
	s := newListService(t,
		Job{ID: uuid.New(), WorkspaceID: wsA, Status: JobPassed},
		Job{ID: uuid.New(), WorkspaceID: wsA, Status: JobPassed},
		Job{ID: uuid.New(), WorkspaceID: wsA, Status: JobFailed},
		Job{ID: uuid.New(), WorkspaceID: wsB, Status: JobPassed},
	)

	if got, want := s.CountByStatus(uuid.Nil()), map[JobStatus]int{JobPassed: 3, JobFailed: 1}; !maps.Equal(got, want) {
		t.Errorf("all = %v, want %v", got, want)
	}
	if got, want := s.CountByStatus(wsB), map[JobStatus]int{JobPassed: 1}; !maps.Equal(got, want) {
		t.Errorf("workspace = %v, want %v", got, want)
	}
}
