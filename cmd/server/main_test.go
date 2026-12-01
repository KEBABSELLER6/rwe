package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("RWE_TEST_RUN_MAIN") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

func TestUsageHidesToken(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-h")
	cmd.Env = append(os.Environ(), "RWE_TEST_RUN_MAIN=1", "RWE_TOKEN=s3cret")
	out, _ := cmd.CombinedOutput()
	if !strings.Contains(string(out), "-token") {
		t.Fatalf("usage has no -token flag:\n%s", out)
	}
	if strings.Contains(string(out), "s3cret") {
		t.Fatalf("usage shows the token:\n%s", out)
	}
}
