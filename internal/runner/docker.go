package runner

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/KEBABSELLER6/rwe/internal/service"
)

const (
	pidsLimit     = "1024"
	removeTimeout = 30 * time.Second
	stopGrace     = 10 * time.Second
	clientExit    = 5 * time.Second
	checkTimeout  = 10 * time.Second
	ownerLabel    = "rwe.owner"
	jobSocket     = "/var/run/docker.sock"
)

var shimName = regexp.MustCompile(`^io\.containerd\.[a-z0-9_-]+\.v[0-9]+$`)

type Docker struct {
	binary    string
	owner     string
	socket    string
	socketGID uint32
	runtime   string
	stopGrace time.Duration
}

func NewDocker(binary, owner string) *Docker {
	return &Docker{binary: binary, owner: owner, stopGrace: stopGrace}
}

func (d *Docker) ShareSocket(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Mode().Type() != fs.ModeSocket {
		return fmt.Errorf("%s is not a socket", path)
	}
	if d.socket, err = filepath.Abs(path); err != nil {
		return err
	}
	d.socketGID = info.Sys().(*syscall.Stat_t).Gid
	return nil
}

func (d *Docker) UseRuntime(ctx context.Context, name string) error {
	if d.binary == "docker" && !shimName.MatchString(name) {
		ctx, cancel := context.WithTimeout(ctx, checkTimeout)
		defer cancel()
		out, err := exec.CommandContext(ctx, d.binary, "info", "--format", "{{json .Runtimes}}").Output()
		if err != nil {
			return fmt.Errorf("list runtimes: %w", err)
		}
		var runtimes map[string]any
		if err := json.Unmarshal(out, &runtimes); err != nil {
			return fmt.Errorf("list runtimes: %w", err)
		}
		if _, ok := runtimes[name]; !ok {
			return fmt.Errorf("docker has no runtime %q, it has: %s", name, strings.Join(slices.Sorted(maps.Keys(runtimes)), ", "))
		}
	}
	d.runtime = name
	return nil
}

func (d *Docker) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, d.binary, "version").CombinedOutput()
	if err == nil {
		return nil
	}
	if out = bytes.TrimSpace(out); len(out) > 0 {
		return fmt.Errorf("%s version: %w: %s", d.binary, err, out)
	}
	return fmt.Errorf("%s version: %w", d.binary, err)
}

func (d *Docker) RemoveStale(ctx context.Context) (int, error) {
	out, err := exec.CommandContext(ctx, d.binary, "ps", "--all", "--quiet", "--filter", "label="+ownerLabel+"="+d.owner).Output()
	if err != nil {
		return 0, fmt.Errorf("list stale containers: %w", err)
	}
	ids := strings.Fields(string(out))
	if len(ids) == 0 {
		return 0, nil
	}
	if out, err := exec.CommandContext(ctx, d.binary, append([]string{"rm", "--force"}, ids...)...).CombinedOutput(); err != nil {
		return 0, fmt.Errorf("remove stale containers: %w: %s", err, out)
	}
	return len(ids), nil
}

func (d *Docker) Run(ctx context.Context, spec service.RunSpec, logs io.Writer) (int, error) {
	args, err := d.runArgs(spec)
	if err != nil {
		return -1, err
	}

	if spec.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, spec.Timeout)
		defer cancel()
	}

	cmd := exec.Command(d.binary, args...)
	cmd.Stdout = logs
	cmd.Stderr = logs
	if err := cmd.Start(); err != nil {
		return -1, fmt.Errorf("start %s: %w", d.binary, err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		return d.exitCode(spec.Name, err)
	case <-ctx.Done():
		d.stop(spec.Name, cmd, done)
		return -1, fmt.Errorf("job %s stopped: %w", spec.Name, ctx.Err())
	}
}

func (d *Docker) stop(name string, client *exec.Cmd, done <-chan error) {
	ctx, cancel := context.WithTimeout(context.Background(), d.stopGrace+removeTimeout)
	defer cancel()
	grace := strconv.Itoa(int(d.stopGrace.Seconds()))
	if exec.CommandContext(ctx, d.binary, "stop", "--time", grace, name).Run() == nil {
		select {
		case <-done:
			return
		case <-time.After(clientExit):
		}
	}
	client.Process.Kill()
	<-done
}

func (d *Docker) runArgs(spec service.RunSpec) ([]string, error) {
	if spec.Name == "" || spec.Image == "" || len(spec.Command) == 0 {
		return nil, errors.New("run spec needs a name, image and command")
	}
	filesDir, err := filepath.Abs(spec.FilesDir)
	if err != nil {
		return nil, err
	}

	args := []string{
		"run",
		"--name", spec.Name,
		"--label", ownerLabel + "=" + d.owner,
		"--init",
		"--env", "HOME=/tmp",
		"--security-opt", "no-new-privileges",
		"--pids-limit", pidsLimit,
		"--volume", filesDir + ":" + service.WorkspaceMount,
		"--workdir", path.Join(service.WorkspaceMount, spec.Workdir),
	}
	if d.runtime != "" {
		args = append(args, "--runtime", d.runtime)
	}
	if d.binary == "podman" {
		args = append(args, "--user", "0:0")
	} else {
		args = append(args, "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()))
	}
	for _, c := range spec.Caches {
		hostDir, err := filepath.Abs(c.HostDir)
		if err != nil {
			return nil, err
		}
		args = append(args, "--volume", hostDir+":"+c.Path)
	}
	if spec.Memory > 0 {
		args = append(args, "--memory", strconv.FormatInt(spec.Memory, 10))
	}
	if spec.CPUs > 0 {
		args = append(args, "--cpus", strconv.FormatFloat(spec.CPUs, 'f', -1, 64))
	}
	if spec.Network != "" {
		args = append(args, "--network", spec.Network)
	}
	if d.socket != "" {
		args = append(args, "--volume", d.socket+":"+jobSocket)
		if d.binary != "podman" {
			args = append(args, "--group-add", strconv.FormatUint(uint64(d.socketGID), 10))
		}
	}
	args = append(args, spec.Image)
	return append(args, spec.Command...), nil
}

func (d *Docker) exitCode(name string, err error) (int, error) {
	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return -1, err
	}
	code := exitErr.ExitCode()
	if !dockerOwnCode(code) || d.ranToExit(name, code) {
		return code, nil
	}
	return -1, fmt.Errorf("%s failed to run the container (exit %d), see job log", d.binary, code)
}

func dockerOwnCode(code int) bool {
	return code == 125 || code == 126 || code == 127
}

func (d *Docker) ranToExit(name string, code int) bool {
	out, err := exec.Command(d.binary, "inspect", "--format", "{{json .State}}", name).Output()
	if err != nil {
		return false
	}
	var state struct {
		StartedAt string
		ExitCode  int
		Error     string
	}
	if json.Unmarshal(out, &state) != nil {
		return false
	}
	started := state.StartedAt != "" && !strings.HasPrefix(state.StartedAt, "0001-01-01")
	return started && state.Error == "" && state.ExitCode == code
}

func (d *Docker) Remove(name string) {
	ctx, cancel := context.WithTimeout(context.Background(), removeTimeout)
	defer cancel()
	start := time.Now()
	err := exec.CommandContext(ctx, d.binary, "rm", "--force", name).Run()
	took := time.Since(start).Round(time.Millisecond)
	if err != nil {
		slog.Warn("container not removed", "container", name, "took", took, "err", err)
		return
	}
	slog.Info("container removed", "container", name, "took", took)
}
