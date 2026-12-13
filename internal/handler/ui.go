package handler

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/KEBABSELLER6/rwe/internal/service"
)

//go:embed ui
var uiFS embed.FS

var (
	uiStatic = map[string]staticFile{
		"app.css": readStatic("app.css", "text/css; charset=utf-8"),
		"app.js":  readStatic("app.js", "text/javascript; charset=utf-8"),
	}
	uiPages = map[string]*template.Template{
		"jobs":     parsePage("jobs"),
		"job":      parsePage("job"),
		"login":    parsePage("login"),
		"continue": parsePage("continue"),
	}
)

var uiStatuses = []service.JobStatus{
	service.JobQueued, service.JobRunning, service.JobPassed, service.JobFailed,
	service.JobTimeout, service.JobError, service.JobCancelled,
}

type UIHandler struct {
	jobs JobService
}

func NewUIHandler(jobs JobService) *UIHandler {
	return &UIHandler{jobs: jobs}
}

type jobsPage struct {
	Jobs      []service.Job
	Workspace uuid.UUID
	Status    service.JobStatus
	Statuses  []service.JobStatus
	Counts    map[service.JobStatus]int
	Total     int
}

func (h *UIHandler) HandleJobs(w http.ResponseWriter, r *http.Request) {
	filter, err := parseJobFilter(r.URL.Query())
	if err != nil {
		uiError(w, err)
		return
	}
	jobs, err := h.jobs.List(filter)
	if err != nil {
		uiError(w, err)
		return
	}

	page := jobsPage{Jobs: jobs, Workspace: filter.WorkspaceID, Statuses: uiStatuses, Counts: h.jobs.CountByStatus(filter.WorkspaceID)}
	for _, n := range page.Counts {
		page.Total += n
	}
	if len(filter.Statuses) == 1 {
		page.Status = filter.Statuses[0]
	}
	h.render(w, r, "jobs", page)
}

func (h *UIHandler) HandleJob(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "job")
	if err != nil {
		uiError(w, err)
		return
	}
	job, err := h.jobs.Get(id)
	if err != nil {
		uiError(w, err)
		return
	}
	h.render(w, r, "job", job)
}

func (h *UIHandler) HandleStatic(w http.ResponseWriter, r *http.Request) {
	f, ok := uiStatic[r.PathValue("name")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", f.contentType)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Write(f.body)
}

func uiError(w http.ResponseWriter, err error) {
	status := statusFor(err)
	msg := err.Error()
	if status >= http.StatusInternalServerError {
		msg = "internal error"
	}
	http.Error(w, msg, status)
}

type uiPage struct {
	Session bool
	Load    *workerLoad
	Data    any
}

type workerLoad struct {
	Workers, Running, Queued int
}

func (h *UIHandler) render(w http.ResponseWriter, r *http.Request, name string, data any) {
	counts := h.jobs.CountByStatus(uuid.Nil())
	load := &workerLoad{Workers: h.jobs.Workers(), Running: counts[service.JobRunning], Queued: counts[service.JobQueued]}
	renderLayout(w, r, http.StatusOK, name, uiPage{Load: load, Data: data})
}

func renderPage(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	renderLayout(w, r, status, name, uiPage{Data: data})
}

func renderLayout(w http.ResponseWriter, r *http.Request, status int, name string, page uiPage) {
	_, err := r.Cookie(sessionCookie)
	page.Session = err == nil

	var buf bytes.Buffer
	if err := uiPages[name].ExecuteTemplate(&buf, "layout", page); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

func parsePage(name string) *template.Template {
	return template.Must(template.New(name).Funcs(uiFuncs).ParseFS(uiFS, "ui/layout.html", "ui/"+name+".html"))
}

var uiFuncs = template.FuncMap{
	"static": staticURL,
	"short":  shortID,
	"join":   strings.Join,
	"ago":    ago,
	"took":   took,
	"size":   size,
	"phases": phases,
	"isNil":  func(id uuid.UUID) bool { return id == uuid.Nil() },
}

func shortID(id uuid.UUID) string {
	s := id.String()
	return s[len(s)-8:]
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

func took(ms int64) string {
	if ms == 0 {
		return "—"
	}
	d := time.Duration(ms) * time.Millisecond
	if d < time.Minute {
		return d.Round(100 * time.Millisecond).String()
	}
	return d.Round(time.Second).String()
}

var phaseOrder = []string{"copy", "run", "artifacts", "cleanup"}

type phase struct {
	Name string
	MS   int64
}

func phases(ms map[string]int64) []phase {
	rank := func(name string) int {
		if i := slices.Index(phaseOrder, name); i >= 0 {
			return i
		}
		return len(phaseOrder)
	}
	names := slices.SortedFunc(maps.Keys(ms), func(a, b string) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(a, b))
	})
	out := make([]phase, len(names))
	for i, name := range names {
		out[i] = phase{name, ms[name]}
	}
	return out
}

func size(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
}

type staticFile struct {
	body        []byte
	contentType string
	version     string
}

func readStatic(name, contentType string) staticFile {
	body, err := uiFS.ReadFile("ui/" + name)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(body)
	return staticFile{body: body, contentType: contentType, version: hex.EncodeToString(sum[:4])}
}

func staticURL(name string) string {
	return "/ui/static/" + name + "?v=" + uiStatic[name].version
}
