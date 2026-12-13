package handler

import (
	"context"
	"io"
	"os"
	"uuid"

	"github.com/KEBABSELLER6/rwe/internal/manifest"
	"github.com/KEBABSELLER6/rwe/internal/service"
)

type WorkspaceService interface {
	Create(ctx context.Context, body io.Reader) (service.Workspace, error)
	Sync(ctx context.Context, id uuid.UUID, files manifest.Manifest, sizes map[string]int64, executable []string) ([]string, error)
	PutBlob(ctx context.Context, id uuid.UUID, sum string, body io.Reader) (int, error)
}

type JobService interface {
	Submit(req service.JobRequest) (service.Job, error)
	FollowLogs(ctx context.Context, id uuid.UUID, emitLine func(line []byte) error) error
	OpenLog(id uuid.UUID) (*os.File, error)
	Get(id uuid.UUID) (service.Job, error)
	List(filter service.JobFilter) ([]service.Job, error)
	CountByStatus(workspaceID uuid.UUID) map[service.JobStatus]int
	Changed() <-chan struct{}
	Workers() int
	Cancel(id uuid.UUID) (service.Job, error)
	OpenArtifacts(id uuid.UUID) (*os.Root, error)
}
