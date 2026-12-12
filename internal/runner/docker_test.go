package runner

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/KEBABSELLER6/rwe/internal/service"
)

const (
	testImage = "docker.io/library/busybox:1.37"
	testOwner = "rwe-test"
)

var testEngine = cmp.Or(os.Getenv("RWE_TEST_ENGINE"), "docker")

func requireDocker(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("engine tests skipped in -short mode")
	}
	if err := exec.Command(testEngine, "info").Run(); err != nil {
		t.Skipf("%s not available: %v", testEngine, err)
	}
}

func runJob(t *testing.T, d *Docker, s service.RunSpec, logs io.Writer) (int, error) {
	t.Helper()
	defer d.Remove(s.Name)
	return d.Run(t.Context(), s, logs)
}

func spec(filesDir string, cmd ...string) service.RunSpec {
	return service.RunSpec{
		Name:     "rwe-test-" + uuid.NewV7().String(),
		Image:    testImage,
		Command:  cmd,
		FilesDir: filesDir,
		Timeout:  time.Minute,
	}
}

func TestDocker_RunsInWorkspace(t *testing.T) {
	requireDocker(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "in.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	var logs bytes.Buffer
	code, err := runJob(t, NewDocker(testEngine, testOwner), spec(dir, "sh", "-c", "cat in.txt; echo oops >&2; echo built > out.txt"), &logs)
	if err != nil {
		t.Fatalf("Run: %v\nlogs:\n%s", err, logs.String())
	}
	if code != 0 {
		t.Fatalf("exit code = %d\nlogs:\n%s", code, logs.String())
	}
	if !strings.Contains(logs.String(), "hello") || !strings.Contains(logs.String(), "oops") {
		t.Errorf("logs missing stdout or stderr:\n%s", logs.String())
	}

	out := filepath.Join(dir, "out.txt")
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("container output not visible on host: %v", err)
	}
	if err := os.Remove(out); err != nil {
		t.Errorf("server user cannot delete container output: %v", err)
	}
}

func TestDocker_ExitCode(t *testing.T) {
	requireDocker(t)

	code, err := runJob(t, NewDocker(testEngine, testOwner), spec(t.TempDir(), "sh", "-c", "exit 3"), &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if code != 3 {
		t.Errorf("exit code = %d, want 3", code)
	}
}

func TestDocker_TimeoutRemovesContainer(t *testing.T) {
	requireDocker(t)
	s := spec(t.TempDir(), "sleep", "300")
	s.Timeout = 3 * time.Second

	start := time.Now()
	_, err := runJob(t, NewDocker(testEngine, testOwner), s, &bytes.Buffer{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want DeadlineExceeded", err)
	}
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("timeout took %v", took)
	}

	out, _ := exec.Command(testEngine, "ps", "--all", "--quiet", "--filter", "name="+s.Name).Output()
	if len(bytes.TrimSpace(out)) != 0 {
		t.Errorf("container %s still exists", s.Name)
	}
}

func TestDocker_TimeoutLetsJobCleanUp(t *testing.T) {
	requireDocker(t)
	s := spec(t.TempDir(), "sh", "-c", `trap "echo cleaned up; exit 0" TERM; sleep 300 & wait`)
	s.Timeout = 2 * time.Second

	var logs bytes.Buffer
	_, err := runJob(t, NewDocker(testEngine, testOwner), s, &logs)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want DeadlineExceeded", err)
	}
	if !strings.Contains(logs.String(), "cleaned up") {
		t.Errorf("trap output missing from logs:\n%s", logs.String())
	}
}

func TestDocker_TimeoutKillsJobIgnoringStop(t *testing.T) {
	requireDocker(t)
	d := NewDocker(testEngine, testOwner)
	d.stopGrace = time.Second
	s := spec(t.TempDir(), "sh", "-c", `trap "" TERM; sleep 300`)
	s.Timeout = 2 * time.Second

	start := time.Now()
	_, err := runJob(t, d, s, &bytes.Buffer{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want DeadlineExceeded", err)
	}
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("stop took %v", took)
	}
}

func TestDocker_BadImageIsError(t *testing.T) {
	requireDocker(t)
	s := spec(t.TempDir(), "true")
	s.Image = "rwe-does-not-exist.invalid/nope:1"

	var logs bytes.Buffer
	_, err := runJob(t, NewDocker(testEngine, testOwner), s, &logs)
	if err == nil {
		t.Fatalf("expected error for missing image, logs:\n%s", logs.String())
	}
}

func TestDocker_CacheMountArgs(t *testing.T) {
	s := spec("files", "true")
	s.Caches = []service.CacheMount{{HostDir: "/data/caches/shared/abc", Path: "/tmp/.cache"}}
	args, err := NewDocker("docker", testOwner).runArgs(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(args, " "), "--volume /data/caches/shared/abc:/tmp/.cache") {
		t.Errorf("args = %v, want the cache volume", args)
	}
}

func TestDocker_UserFlag(t *testing.T) {
	for engine, want := range map[string]string{
		"docker": fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
		"podman": "0:0",
	} {
		args, err := NewDocker(engine, testOwner).runArgs(spec("files", "true"))
		if err != nil {
			t.Fatal(err)
		}
		if i := slices.Index(args, "--user"); i < 0 || args[i+1] != want {
			t.Errorf("%s: args = %v, want --user %s", engine, args, want)
		}
	}
}

func TestDocker_NetworkNone(t *testing.T) {
	requireDocker(t)
	s := spec(t.TempDir(), "sh", "-c", "ls /sys/class/net")
	s.Network = service.NetworkNone
	var logs strings.Builder
	code, err := runJob(t, NewDocker(testEngine, testOwner), s, &logs)
	if err != nil || code != 0 {
		t.Fatalf("code = %d, err = %v, logs:\n%s", code, err, logs.String())
	}
	if got := strings.Fields(logs.String()); !slices.Equal(got, []string{"lo"}) {
		t.Errorf("interfaces = %v, want only lo", got)
	}
}

func TestDocker_Workdir(t *testing.T) {
	requireDocker(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := spec(dir, "pwd")
	s.Workdir = "sub"
	var logs strings.Builder
	code, err := runJob(t, NewDocker(testEngine, testOwner), s, &logs)
	if err != nil || code != 0 {
		t.Fatalf("code = %d, err = %v, logs:\n%s", code, err, logs.String())
	}
	if got := strings.TrimSpace(logs.String()); got != "/workspace/sub" {
		t.Errorf("pwd = %q, want /workspace/sub", got)
	}
}

func TestDocker_CachesAreWritableAndKept(t *testing.T) {
	requireDocker(t)
	files, shared, inWorkspace := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(files, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := spec(files, "sh", "-c", "echo a > /tmp/.cache/x && echo b > node_modules/y")
	s.Caches = []service.CacheMount{
		{HostDir: shared, Path: "/tmp/.cache"},
		{HostDir: inWorkspace, Path: service.WorkspaceMount + "/node_modules"},
	}

	var logs bytes.Buffer
	if code, err := runJob(t, NewDocker(testEngine, testOwner), s, &logs); err != nil || code != 0 {
		t.Fatalf("Run = %d, %v\nlogs:\n%s", code, err, logs.String())
	}
	for _, p := range []string{filepath.Join(shared, "x"), filepath.Join(inWorkspace, "y")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("cache file not kept on host: %v", err)
		}
	}
}

func TestDocker_CommandExitCodesDockerAlsoUses(t *testing.T) {
	requireDocker(t)
	for _, want := range []int{125, 126, 127} {
		s := spec(t.TempDir(), "sh", "-c", fmt.Sprintf("exit %d", want))

		var logs bytes.Buffer
		code, err := runJob(t, NewDocker(testEngine, testOwner), s, &logs)
		if err != nil || code != want {
			t.Errorf("Run = %d, %v; want %d, nil\nlogs:\n%s", code, err, want, logs.String())
		}
		if exec.Command(testEngine, "inspect", s.Name).Run() == nil {
			t.Errorf("container %s still exists", s.Name)
		}
	}
}

func TestDocker_MissingCommandIsJobExit(t *testing.T) {
	requireDocker(t)
	s := spec(t.TempDir(), "/does-not-exist")
	want := map[string]int{"docker": 127, "podman": 1}[testEngine]

	var logs bytes.Buffer
	code, err := runJob(t, NewDocker(testEngine, testOwner), s, &logs)
	if err != nil || code != want {
		t.Fatalf("Run = %d, %v; want %d, nil from the engine's init\nlogs:\n%s", code, err, want, logs.String())
	}
}

func TestDocker_FailedStartIsError(t *testing.T) {
	requireDocker(t)
	s := spec(t.TempDir(), "true")
	s.Caches = []service.CacheMount{{HostDir: filepath.Join(t.TempDir(), "file"), Path: "/proc/nope"}}
	if err := os.WriteFile(s.Caches[0].HostDir, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	var logs bytes.Buffer
	code, err := runJob(t, NewDocker(testEngine, testOwner), s, &logs)
	if err == nil {
		t.Fatalf("Run = %d, nil; want an error for a container that cannot start\nlogs:\n%s", code, logs.String())
	}
	if exec.Command(testEngine, "inspect", s.Name).Run() == nil {
		t.Errorf("container %s still exists", s.Name)
	}
}

func TestDocker_RemoveStaleRemovesOnlyOwnContainers(t *testing.T) {
	requireDocker(t)
	owner, other := "rwe-test-"+uuid.NewV7().String(), "rwe-test-"+uuid.NewV7().String()
	start := func(owner string) string {
		t.Helper()
		out, err := exec.Command(testEngine, "run", "--detach", "--label", ownerLabel+"="+owner, testImage, "sleep", "60").Output()
		if err != nil {
			t.Fatalf("start container: %v", err)
		}
		id := strings.TrimSpace(string(out))
		t.Cleanup(func() { exec.Command(testEngine, "rm", "--force", id).Run() })
		return id
	}
	mine, theirs := start(owner), start(other)

	removed, err := NewDocker(testEngine, owner).RemoveStale(t.Context())
	if err != nil || removed != 1 {
		t.Fatalf("RemoveStale = %d, %v; want 1, nil", removed, err)
	}
	if exec.Command(testEngine, "inspect", mine).Run() == nil {
		t.Errorf("own container %s still exists", mine)
	}
	if err := exec.Command(testEngine, "inspect", theirs).Run(); err != nil {
		t.Errorf("other owner's container removed: %v", err)
	}
}

func TestDocker_CheckPassesWithDocker(t *testing.T) {
	requireDocker(t)
	if err := NewDocker(testEngine, testOwner).Check(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestDocker_CheckFailsWithoutEngine(t *testing.T) {
	err := NewDocker("rwe-no-such-engine", testOwner).Check(t.Context())
	if err == nil || !strings.Contains(err.Error(), "rwe-no-such-engine version") {
		t.Fatalf("Check = %v; want an error naming the engine", err)
	}
}

func TestDocker_ShareSocketArgs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "engine.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	for engine, wantGroup := range map[string]bool{"docker": true, "podman": false} {
		d := NewDocker(engine, testOwner)
		if err := d.ShareSocket(path); err != nil {
			t.Fatal(err)
		}
		args, err := d.runArgs(spec("files", "true"))
		if err != nil {
			t.Fatal(err)
		}
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "--volume "+path+":/var/run/docker.sock") {
			t.Errorf("%s: args = %v, want the socket volume", engine, args)
		}
		if got := strings.Contains(joined, fmt.Sprintf("--group-add %d", os.Getgid())); got != wantGroup {
			t.Errorf("%s: args = %v, group-add = %v, want %v", engine, args, got, wantGroup)
		}
	}
}

func TestDocker_ShareSocketRejectsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := NewDocker("docker", testOwner).ShareSocket(path); err == nil {
		t.Fatal("ShareSocket accepted a regular file")
	}
}

func TestDocker_JobCanUseSharedSocket(t *testing.T) {
	requireDocker(t)
	socket := cmp.Or(os.Getenv("RWE_TEST_ENGINE_SOCKET"), "/var/run/docker.sock")
	d := NewDocker(testEngine, testOwner)
	if err := d.ShareSocket(socket); err != nil {
		t.Skipf("no engine socket: %v", err)
	}

	var logs strings.Builder
	code, err := runJob(t, d, spec(t.TempDir(), "sh", "-c", "test -S /var/run/docker.sock && test -w /var/run/docker.sock"), &logs)
	if err != nil || code != 0 {
		t.Fatalf("code = %d, err = %v, logs:\n%s", code, err, logs.String())
	}
}

func TestDocker_RuntimeArgs(t *testing.T) {
	tests := []struct{ engine, runtime string }{
		{"podman", "runsc"},
		{"docker", "io.containerd.kata.v2"},
	}
	for _, tt := range tests {
		d := NewDocker(tt.engine, testOwner)
		if err := d.UseRuntime(t.Context(), tt.runtime); err != nil {
			t.Fatalf("%s UseRuntime(%q) = %v", tt.engine, tt.runtime, err)
		}
		args, err := d.runArgs(spec("files", "true"))
		if err != nil {
			t.Fatal(err)
		}
		if i := slices.Index(args, "--runtime"); i < 0 || args[i+1] != tt.runtime {
			t.Errorf("%s args = %v; want --runtime %s", tt.engine, args, tt.runtime)
		}
	}
}

func TestDocker_NoRuntimeArgByDefault(t *testing.T) {
	args, err := NewDocker("docker", testOwner).runArgs(spec("files", "true"))
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(args, "--runtime") {
		t.Errorf("args = %v; want no --runtime", args)
	}
}

func TestDocker_UseRuntimeChecksDockerRuntimes(t *testing.T) {
	requireDocker(t)
	if testEngine != "docker" {
		t.Skip("runtime list is checked with docker only")
	}
	if err := NewDocker(testEngine, testOwner).UseRuntime(t.Context(), "runc"); err != nil {
		t.Fatalf("UseRuntime(runc) = %v", err)
	}
	err := NewDocker(testEngine, testOwner).UseRuntime(t.Context(), "rwe-no-such-runtime")
	if err == nil || !strings.Contains(err.Error(), `no runtime "rwe-no-such-runtime"`) || !strings.Contains(err.Error(), "runc") {
		t.Fatalf("UseRuntime = %v; want an error listing the known runtimes", err)
	}
}
