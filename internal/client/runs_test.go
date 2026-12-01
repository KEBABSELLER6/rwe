package client

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRunRecord(t *testing.T) {
	c := newTestClient(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.txt": "a", "sub/b.txt": "b"})
	spec := JobSpec{Image: "img", Command: []string{"ls"}}

	job, first, err := c.Run(t.Context(), dir, spec, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if first.JobID != job.ID || first.Hash == "" || first.Files != 2 || !first.Created {
		t.Errorf("first record = %+v, want job %s, a hash, 2 files in a new workspace", first, job.ID)
	}
	if first.Status != JobFailed || first.ExitCode == nil || *first.ExitCode != 3 {
		t.Errorf("first record status = %s, exit %v; want failed, 3", first.Status, first.ExitCode)
	}
	if _, ok := first.PhasesMS["run"]; !ok {
		t.Errorf("first record phases = %v, want a run phase", first.PhasesMS)
	}

	_, second, err := c.Run(t.Context(), dir, spec, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if second.Hash != first.Hash || second.Uploaded != 0 || second.Created {
		t.Errorf("second record = %+v, want hash %s, nothing uploaded, same workspace", second, first.Hash)
	}
}

func TestSaveRunKeepsLatest(t *testing.T) {
	dir := t.TempDir()
	for i := range keepRuns + 5 {
		if err := SaveRun(dir, RunRecord{JobID: fmt.Sprint(i)}); err != nil {
			t.Fatal(err)
		}
	}

	raw, err := os.ReadFile(runsFile(dir))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != keepRuns {
		t.Fatalf("%d records, want %d", len(lines), keepRuns)
	}
	for i, want := range map[int]string{0: "5", keepRuns - 1: fmt.Sprint(keepRuns + 4)} {
		var rec RunRecord
		if err := json.Unmarshal([]byte(lines[i]), &rec); err != nil {
			t.Fatal(err)
		}
		if rec.JobID != want {
			t.Errorf("record %d is job %s, want %s", i, rec.JobID, want)
		}
	}
}

func TestLoadRuns(t *testing.T) {
	dir := t.TempDir()
	if runs, err := LoadRuns(dir, 20); err != nil || runs != nil {
		t.Fatalf("without a file: %v, %v; want nothing", runs, err)
	}
	for i := range 5 {
		if err := SaveRun(dir, RunRecord{JobID: fmt.Sprint(i)}); err != nil {
			t.Fatal(err)
		}
	}

	runs, err := LoadRuns(dir, 3)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range runs {
		ids = append(ids, r.JobID)
	}
	if got := strings.Join(ids, ","); got != "2,3,4" {
		t.Errorf("loaded jobs %s, want 2,3,4", got)
	}
}

func TestLoadRunsSkipsBrokenLines(t *testing.T) {
	dir := t.TempDir()
	for i := range 3 {
		if err := SaveRun(dir, RunRecord{JobID: fmt.Sprint(i)}); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.OpenFile(runsFile(dir), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"job_id":"half-writ` + "\n")
	f.Close()

	runs, err := LoadRuns(dir, 2)
	if err != nil || len(runs) != 2 || runs[0].JobID != "1" || runs[1].JobID != "2" {
		t.Fatalf("runs = %+v, %v; want jobs 1 and 2", runs, err)
	}
}

func TestSaveRunConcurrently(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if err := SaveRun(dir, RunRecord{JobID: fmt.Sprint(i)}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	if runs, err := LoadRuns(dir, keepRuns); err != nil || len(runs) != 20 {
		t.Fatalf("%d runs, %v; want all 20", len(runs), err)
	}
	if tmps, _ := filepath.Glob(filepath.Join(dir, stateDir, "*.tmp")); len(tmps) > 0 {
		t.Errorf("left temp files %v", tmps)
	}
}
