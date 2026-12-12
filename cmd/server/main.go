package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/KEBABSELLER6/rwe/internal/buildinfo"
	"github.com/KEBABSELLER6/rwe/internal/handler"
	"github.com/KEBABSELLER6/rwe/internal/oidc"
	"github.com/KEBABSELLER6/rwe/internal/runner"
	"github.com/KEBABSELLER6/rwe/internal/service"
)

const shutdownTimeout = 30 * time.Second

var version = "dev"

func init() {
	version = buildinfo.Version(version)
}

func main() {
	addr := flag.String("addr", envOr("RWE_ADDR", ":8999"), "listen address (env RWE_ADDR)")
	engine := flag.String("engine", envOr("RWE_ENGINE", "docker"), "container engine that runs jobs: docker or podman (env RWE_ENGINE)")
	dataDir := flag.String("data", envOr("RWE_DATA", "local_data"), "directory for workspaces and job logs (env RWE_DATA)")
	jobMemory := flag.String("job-memory", envOr("RWE_JOB_MEMORY", ""), "memory cap per job, e.g. 2g; also the default when a job sets none (env RWE_JOB_MEMORY)")
	logRetention := flag.String("log-retention", envOr("RWE_LOG_RETENTION", service.DefaultJobLimits.LogRetention.String()), "delete job logs this long after the job finished, e.g. 72h; 0 keeps them (env RWE_LOG_RETENTION)")
	jobRetention := flag.String("job-retention", envOr("RWE_JOB_RETENTION", service.DefaultJobLimits.JobRetention.String()), "delete finished jobs with their logs and artifacts this long after they finished, e.g. 168h; 0 keeps them (env RWE_JOB_RETENTION)")
	workspaceRetention := flag.String("workspace-retention", envOr("RWE_WORKSPACE_RETENTION", service.DefaultWorkspaceLimits.Retention.String()), "delete workspaces this long after their last sync or job, e.g. 168h; 0 keeps them (env RWE_WORKSPACE_RETENTION)")
	cacheRetention := flag.String("cache-retention", envOr("RWE_CACHE_RETENTION", service.DefaultJobLimits.CacheRetention.String()), "delete shared caches this long after the last job that used them, e.g. 168h; 0 keeps them (env RWE_CACHE_RETENTION)")
	artifactRetention := flag.String("artifact-retention", envOr("RWE_ARTIFACT_RETENTION", service.DefaultJobLimits.ArtifactRetention.String()), "delete job artifacts this long after the job finished, e.g. 72h; 0 keeps them (env RWE_ARTIFACT_RETENTION)")
	token := flag.String("token", "", "require Authorization: Bearer <token> on every request; empty means no auth (env RWE_TOKEN)")
	oidcIssuer := flag.String("oidc-issuer", os.Getenv("RWE_OIDC_ISSUER"), "also accept OIDC access tokens from this issuer, checked at its userinfo endpoint (env RWE_OIDC_ISSUER)")
	oidcClientID := flag.String("oidc-client-id", os.Getenv("RWE_OIDC_CLIENT_ID"), "client ID that OIDC access tokens must be issued to, required with -oidc-issuer (env RWE_OIDC_CLIENT_ID)")
	oidcGroup := flag.String("oidc-group", os.Getenv("RWE_OIDC_GROUP"), "group an OIDC user needs, required with -oidc-issuer (env RWE_OIDC_GROUP)")
	runtime := flag.String("runtime", os.Getenv("RWE_RUNTIME"), "container runtime for jobs, e.g. runsc or io.containerd.kata.v2; empty uses the engine's default (env RWE_RUNTIME)")
	engineSocket := flag.String("engine-socket", os.Getenv("RWE_ENGINE_SOCKET"), "mount this container engine socket into every job, e.g. /var/run/docker.sock; gives jobs control of the engine (env RWE_ENGINE_SOCKET)")
	artifactMaxSize := flag.String("artifact-max-size", envOr("RWE_ARTIFACT_MAX_SIZE", "256m"), "drop a job's artifacts when together they are larger, e.g. 1g; 0 means no limit (env RWE_ARTIFACT_MAX_SIZE)")
	workers := flag.Int("workers", envInt("RWE_WORKERS", service.DefaultJobLimits.Workers), "jobs that may run at the same time, each from a different workspace (env RWE_WORKERS)")
	maxCaches := flag.Int("max-caches", envInt("RWE_MAX_CACHES", service.DefaultJobLimits.MaxCaches), "most caches one job may list (env RWE_MAX_CACHES)")
	flag.Parse()
	if *token == "" {
		*token = os.Getenv("RWE_TOKEN")
	}

	if *oidcIssuer != "" && (*oidcClientID == "" || *oidcGroup == "") {
		slog.Error("RWE_OIDC_CLIENT_ID and RWE_OIDC_GROUP are required with RWE_OIDC_ISSUER")
		os.Exit(2)
	}

	if *engine != "docker" && *engine != "podman" {
		slog.Error("invalid engine, want docker or podman", "value", *engine)
		os.Exit(2)
	}

	limits := service.DefaultJobLimits
	var err error
	if limits.MaxMemory, err = parseBytes(*jobMemory); err != nil {
		slog.Error("invalid job memory", "value", *jobMemory, "err", err)
		os.Exit(2)
	}
	if limits.LogRetention, err = time.ParseDuration(*logRetention); err != nil {
		slog.Error("invalid log retention", "value", *logRetention, "err", err)
		os.Exit(2)
	}
	if limits.JobRetention, err = time.ParseDuration(*jobRetention); err != nil {
		slog.Error("invalid job retention", "value", *jobRetention, "err", err)
		os.Exit(2)
	}
	if limits.CacheRetention, err = time.ParseDuration(*cacheRetention); err != nil {
		slog.Error("invalid cache retention", "value", *cacheRetention, "err", err)
		os.Exit(2)
	}

	if limits.ArtifactRetention, err = time.ParseDuration(*artifactRetention); err != nil {
		slog.Error("invalid artifact retention", "value", *artifactRetention, "err", err)
		os.Exit(2)
	}
	if limits.ArtifactMaxSize, err = parseBytes(*artifactMaxSize); err != nil {
		slog.Error("invalid artifact max size", "value", *artifactMaxSize, "err", err)
		os.Exit(2)
	}

	if *workers < 1 {
		slog.Error("invalid workers, want at least 1", "value", *workers)
		os.Exit(2)
	}
	limits.Workers = *workers

	if *maxCaches < 1 {
		slog.Error("invalid max caches, want at least 1", "value", *maxCaches)
		os.Exit(2)
	}
	limits.MaxCaches = *maxCaches

	retention, err := time.ParseDuration(*workspaceRetention)
	if err != nil {
		slog.Error("invalid workspace retention", "value", *workspaceRetention, "err", err)
		os.Exit(2)
	}

	if err := run(*addr, *engine, *runtime, *engineSocket, *dataDir, *token, *oidcIssuer, *oidcClientID, *oidcGroup, limits, retention); err != nil {
		slog.Error("application stopped", "err", err)
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		slog.Error("invalid integer", "env", key, "value", v)
		os.Exit(2)
	}
	return n
}

func run(addr, engine, runtime, engineSocket, dataDir, token, oidcIssuer, oidcClientID, oidcGroup string, limits service.JobLimits, workspaceRetention time.Duration) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := slog.Default()

	var checker handler.TokenChecker
	if oidcIssuer != "" {
		groups, err := oidc.NewGroupChecker(ctx, oidcIssuer, oidcClientID, oidcGroup)
		if err != nil {
			return err
		}
		checker = groups
	}

	ws, err := service.NewWorkspaceService(filepath.Join(dataDir, "workspaces"), workspaceRetention)
	if err != nil {
		return fmt.Errorf("init workspace service: %w", err)
	}
	owner, err := filepath.Abs(dataDir)
	if err != nil {
		return fmt.Errorf("resolve data dir: %w", err)
	}
	docker := runner.NewDocker(engine, owner)
	if err := docker.Check(ctx); err != nil {
		return fmt.Errorf("check container engine: %w", err)
	}
	if runtime != "" {
		if err := docker.UseRuntime(ctx, runtime); err != nil {
			return fmt.Errorf("use runtime: %w", err)
		}
	}
	if engineSocket != "" {
		if err := docker.ShareSocket(engineSocket); err != nil {
			return fmt.Errorf("share engine socket: %w", err)
		}
		logger.Warn("jobs get the container engine socket: any job can start containers and mount host paths, which with rootful Docker means root on this host", "socket", engineSocket)
	}
	if removed, err := docker.RemoveStale(ctx); err != nil {
		logger.Warn("remove containers left by a previous run", "err", err)
	} else if removed > 0 {
		logger.Info("removed containers left by a previous run", "count", removed)
	}

	jobs, err := service.NewJobService(filepath.Join(dataDir, "jobs"), filepath.Join(dataDir, "caches"), ws, docker, limits)
	if err != nil {
		return fmt.Errorf("init job service: %w", err)
	}

	go ws.StartPruning(ctx)

	workerDone := make(chan struct{})
	go func() {
		jobs.Start(ctx)
		close(workerDone)
	}()

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		stop()
		<-workerDone
		return err
	}

	srv := &http.Server{
		Handler:           handler.RequireAuth(token, checker, handler.NewRouter(ws, jobs, logger)),
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()
	logger.Info("server started", "version", version, "addr", ln.Addr().String(), "engine", engine, "runtime", runtime, "engine_socket", engineSocket, "data", dataDir, "token_auth", token != "", "oidc_issuer", oidcIssuer, "oidc_client_id", oidcClientID, "oidc_group", oidcGroup, "workers", limits.Workers, "job_memory", limits.MaxMemory, "log_retention", limits.LogRetention, "job_retention", limits.JobRetention, "workspace_retention", workspaceRetention, "cache_retention", limits.CacheRetention, "artifact_retention", limits.ArtifactRetention, "artifact_max_size", limits.ArtifactMaxSize)

	var runErr error
	select {
	case err := <-serveErr:
		runErr = fmt.Errorf("server: %w", err)
	case <-ctx.Done():
		logger.Info("shutting down")
	}
	stop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	shutdownErr := srv.Shutdown(shutdownCtx)
	select {
	case <-workerDone:
	case <-shutdownCtx.Done():
		shutdownErr = errors.Join(shutdownErr, errors.New("job worker did not stop in time"))
	}

	logger.Info("server stopped")
	return errors.Join(runErr, shutdownErr)
}
