package handler

import (
	"log/slog"
	"net/http"
)

func NewRouter(ws WorkspaceService, jobs JobService, logger *slog.Logger) http.Handler {
	eh := NewErrorHandler(logger)
	workspaceHandler := NewWorkspaceHandler(ws, eh)
	jobHandler := NewJobHandler(jobs, eh)
	uiHandler := NewUIHandler(jobs)

	mux := http.NewServeMux()

	mux.HandleFunc("POST /workspaces", workspaceHandler.HandleCreate)
	mux.HandleFunc("POST /workspaces/{id}/sync", workspaceHandler.HandleSync)
	mux.HandleFunc("PUT /workspaces/{id}/blobs/{sha256}", workspaceHandler.HandleUpload)
	mux.HandleFunc("POST /workspaces/{id}/jobs", jobHandler.HandleSubmit)
	mux.HandleFunc("GET /jobs", jobHandler.HandleList)
	mux.HandleFunc("GET /jobs/events", jobHandler.HandleEvents)
	mux.HandleFunc("GET /jobs/{id}", jobHandler.HandleGet)
	mux.HandleFunc("GET /jobs/{id}/logs", jobHandler.HandleLogs)
	mux.HandleFunc("GET /jobs/{id}/logs.txt", jobHandler.HandleRawLog)
	mux.HandleFunc("GET /jobs/{id}/artifacts", jobHandler.HandleArtifacts)
	mux.HandleFunc("DELETE /jobs/{id}", jobHandler.HandleCancel)

	mux.Handle("GET /{$}", http.RedirectHandler("/ui/", http.StatusFound))
	mux.Handle("GET /ui", http.RedirectHandler("/ui/", http.StatusFound))
	mux.HandleFunc("GET /ui/{$}", uiHandler.HandleJobs)
	mux.HandleFunc("GET /ui/jobs/{id}", uiHandler.HandleJob)
	mux.HandleFunc("GET /ui/static/{name}", uiHandler.HandleStatic)

	return mux
}
