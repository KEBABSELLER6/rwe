package handler

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"uuid"

	"github.com/KEBABSELLER6/rwe/internal/service"
)

const eventsPing = 30 * time.Second

type JobHandler struct {
	s  JobService
	eh *ErrorHandler
}

func NewJobHandler(s JobService, eh *ErrorHandler) *JobHandler {
	return &JobHandler{
		eh: eh,
		s:  s,
	}
}

type JobRequest struct {
	ExpectedHash   string   `json:"expected_hash"`
	Image          string   `json:"image"`
	Command        []string `json:"command"`
	TimeoutSeconds int      `json:"timeout_seconds"`
	MemoryBytes    int64    `json:"memory_bytes"`
	CPUs           float64  `json:"cpus"`
	Caches         []string `json:"caches"`
	Artifacts      []string `json:"artifacts"`
	Network        string   `json:"network"`
	Workdir        string   `json:"workdir"`
}

func (h *JobHandler) HandleSubmit(w http.ResponseWriter, r *http.Request) {
	var jr JobRequest
	if err := decodeJSON(w, r, 64<<10, &jr); err != nil {
		h.eh.HandleError(w, r, err)
		return
	}

	id, err := pathID(r, "workspace")
	if err != nil {
		h.eh.HandleError(w, r, err)
		return
	}

	req := service.JobRequest{
		WorkspaceID:  id,
		ExpectedHash: jr.ExpectedHash,
		Image:        jr.Image,
		Command:      jr.Command,
		Timeout:      time.Duration(jr.TimeoutSeconds) * time.Second,
		Memory:       jr.MemoryBytes,
		CPUs:         jr.CPUs,
		Caches:       jr.Caches,
		Artifacts:    jr.Artifacts,
		Network:      jr.Network,
		Workdir:      jr.Workdir,
	}

	j, err := h.s.Submit(req)
	if err != nil {
		h.eh.HandleError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, j)
}

func (h *JobHandler) HandleGet(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "job")
	if err != nil {
		h.eh.HandleError(w, r, err)
		return
	}

	res, err := h.s.Get(id)
	if err != nil {
		h.eh.HandleError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, res)
}

type JobList struct {
	Jobs []service.Job `json:"jobs"`
}

func (h *JobHandler) HandleList(w http.ResponseWriter, r *http.Request) {
	filter, err := parseJobFilter(r.URL.Query())
	if err != nil {
		h.eh.HandleError(w, r, err)
		return
	}

	jobs, err := h.s.List(filter)
	if err != nil {
		h.eh.HandleError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, JobList{Jobs: jobs})
}

func parseJobFilter(q url.Values) (service.JobFilter, error) {
	var filter service.JobFilter
	if raw := q.Get("workspace"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return filter, fmt.Errorf("%w: invalid workspace id %q", service.ErrInvalidInput, raw)
		}
		filter.WorkspaceID = id
	}
	for _, status := range q["status"] {
		filter.Statuses = append(filter.Statuses, service.JobStatus(status))
	}
	if raw := q.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil {
			return filter, fmt.Errorf("%w: invalid limit %q", service.ErrInvalidInput, raw)
		}
		filter.Limit = limit
	}
	return filter, nil
}

func (h *JobHandler) HandleCancel(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "job")
	if err != nil {
		h.eh.HandleError(w, r, err)
		return
	}

	res, err := h.s.Cancel(id)
	if err != nil {
		h.eh.HandleError(w, r, err)
		return
	}

	writeJSON(w, http.StatusAccepted, res)
}

func (h *JobHandler) HandleLogs(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "job")
	if err != nil {
		h.eh.HandleError(w, r, err)
		return
	}
	if _, err := h.s.Get(id); err != nil {
		h.eh.HandleError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)

	err = h.s.FollowLogs(r.Context(), id, func(line []byte) error {
		fmt.Fprintf(w, "data: %s\n\n", line)
		return rc.Flush()
	})
	if err != nil {
		return
	}

	job, _ := h.s.Get(id)
	fmt.Fprint(w, "event: done\ndata: ")
	json.MarshalWrite(w, job)
	fmt.Fprint(w, "\n\n")
	rc.Flush()
}

func (h *JobHandler) HandleEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	fmt.Fprint(w, ": connected\n\n")
	if rc.Flush() != nil {
		return
	}

	ping := time.NewTicker(eventsPing)
	defer ping.Stop()
	changed := h.s.Changed()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
		case <-changed:
			changed = h.s.Changed()
			fmt.Fprint(w, "event: changed\ndata:\n\n")
		}
		if rc.Flush() != nil {
			return
		}
	}
}

func (h *JobHandler) HandleRawLog(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "job")
	if err != nil {
		h.eh.HandleError(w, r, err)
		return
	}

	f, err := h.s.OpenLog(id)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		h.eh.HandleError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	if f == nil {
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		h.eh.HandleError(w, r, err)
		return
	}
	http.ServeContent(w, r, "", info.ModTime(), f)
}

func (h *JobHandler) HandleArtifacts(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "job")
	if err != nil {
		h.eh.HandleError(w, r, err)
		return
	}

	root, err := h.s.OpenArtifacts(id)
	if err != nil {
		h.eh.HandleError(w, r, err)
		return
	}
	defer root.Close()

	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", id.String()+"-artifacts.tar.gz"))
	if err := service.WriteTarGz(w, root.FS()); err != nil {
		h.eh.logger.ErrorContext(r.Context(), "stream artifacts", "job", id, "err", err)
	}
}
