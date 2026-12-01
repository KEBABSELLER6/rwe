package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/KEBABSELLER6/rwe/internal/buildinfo"
	"github.com/KEBABSELLER6/rwe/internal/client"
)

var version = "dev"

func init() {
	version = buildinfo.Version(version)
}

const usage = `usage:
  rwe mcp                                     serve MCP over stdio
  rwe run [-i IMAGE] [-t SECONDS] [-a PATH]... [--network none] -- CMD...
                                              sync the current dir and run CMD remotely;
                                              -a brings PATH back to .rwe/artifacts/<job>/;
                                              --network none runs it without network access
  rwe login                                   log in with the device flow of oidc_issuer
  rwe logout                                  forget the stored login
  rwe stats [-n RUNS]                         show the last RUNS runs (default 20) from .rwe/runs.jsonl
  rwe version`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	code, err := dispatch(ctx, os.Args[1], os.Args[2:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "rwe:", err)
		code = 125
	}
	os.Exit(code)
}

func dispatch(ctx context.Context, cmd string, args []string) (int, error) {
	switch cmd {
	case "version":
		fmt.Println(version)
		return 0, nil
	case "mcp", "run", "stats", "login", "logout":
	default:
		fmt.Fprintln(os.Stderr, usage)
		return 2, nil
	}

	dir, err := os.Getwd()
	if err != nil {
		return 0, err
	}
	cfg, err := loadConfig(dir)
	if err != nil {
		return 0, err
	}

	switch cmd {
	case "mcp":
		return 0, serveMCP(ctx, cfg)
	case "stats":
		return statsCmd(cfg, args)
	case "login":
		return 0, loginCmd(ctx, cfg)
	case "logout":
		return 0, logoutCmd()
	}
	return runCmd(ctx, cfg, args)
}

func runCmd(ctx context.Context, cfg config, args []string) (int, error) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	image := fs.String("i", cfg.Image, "container image")
	timeout := fs.Int("t", 0, "timeout in seconds (0 = server default)")
	network := fs.String("network", "", `"none" runs the job without network access`)
	var artifacts []string
	fs.Func("a", "workspace path to bring back, repeatable; replaces artifacts in .rwe.json", func(p string) error {
		artifacts = append(artifacts, p)
		return nil
	})
	fs.Parse(args)
	if artifacts == nil {
		artifacts = cfg.Artifacts
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return 2, nil
	}

	tokens, err := tokenSource(ctx, cfg)
	if err != nil {
		return 0, err
	}
	c := client.New(cfg.Server, tokens)
	spec := client.JobSpec{Image: *image, Command: fs.Args(), TimeoutSeconds: *timeout, Caches: cfg.Caches, Artifacts: artifacts, Network: *network}
	job, rec, err := c.Run(ctx, cfg.dir, spec, func(line string) {
		fmt.Println(line)
	})
	if w := client.SymlinkWarning(rec.Symlinks); w != "" {
		fmt.Fprintf(os.Stderr, "==> warning: %s\n", w)
	}
	if err != nil {
		saveRun(cfg.dir, rec, err)
		return 0, err
	}

	fmt.Fprintf(os.Stderr, "==> %s\n", summary(job))
	start := time.Now()
	dst, err := c.FetchArtifacts(ctx, cfg.dir, job)
	rec.ArtifactsMS = time.Since(start).Milliseconds()
	saveRun(cfg.dir, rec, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "==> artifacts: %v\n", err)
	} else if dst != "" {
		fmt.Fprintf(os.Stderr, "==> artifacts in %s\n", dst)
	}
	return exitCode(job), nil
}

func saveRun(dir string, rec client.RunRecord, err error) {
	if err != nil {
		rec.Error = err.Error()
	}
	rec.TotalMS = time.Since(rec.At).Milliseconds()
	if err := client.SaveRun(dir, rec); err != nil {
		fmt.Fprintf(os.Stderr, "rwe: save run record: %v\n", err)
	}
}

func exitCode(job client.Job) int {
	switch job.Status {
	case client.JobPassed:
		return 0
	case client.JobFailed:
		if job.ExitCode == nil {
			return 125
		}
		return *job.ExitCode
	case client.JobTimeout:
		return 124
	default:
		return 125
	}
}

func summary(job client.Job) string {
	s := fmt.Sprintf("%s in %.1fs", job.Status, float64(job.DurationMS)/1000)
	if job.Status == client.JobFailed && job.ExitCode != nil {
		s = fmt.Sprintf("%s (exit %d) in %.1fs", job.Status, *job.ExitCode, float64(job.DurationMS)/1000)
	}
	if job.Error != "" {
		s += ": " + job.Error
	}
	return s
}
