package service

import (
	"context"
	"io"
	"testing"
	"time"
)

func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func TestJobEvents_SubmitAndFinishSignal(t *testing.T) {
	running := make(chan (<-chan struct{}))
	release := make(chan struct{})
	var env *jobEnv
	env = newJobEnv(t, func(context.Context, RunSpec, io.Writer) (int, error) {
		running <- env.jobs.Changed()
		<-release
		return 0, nil
	})

	beforeSubmit := env.jobs.Changed()
	if _, err := env.jobs.Submit(env.request()); err != nil {
		t.Fatal(err)
	}
	if !isClosed(beforeSubmit) {
		t.Error("submit did not signal a change")
	}

	whileRunning := <-running
	if isClosed(whileRunning) {
		t.Fatal("changed already closed while the job runs")
	}
	close(release)
	select {
	case <-whileRunning:
	case <-time.After(5 * time.Second):
		t.Error("finishing the job did not signal a change")
	}
}
