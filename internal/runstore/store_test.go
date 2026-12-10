package runstore

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/agent"
)

func TestRunStore_SaveListLatestFailedAndArtifactSafety(t *testing.T) {
	st, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	rec1 := &RunRecord{
		ID:          "run-001",
		ProjectName: "elang",
		State:       agent.StateFailed,
		CreatedAt:   time.Now().Add(-time.Minute),
		Result: &agent.RunResult{
			Passed: 1, Failed: 1, Total: 2,
			Cases: []agent.CaseResult{
				{ID: "tc_1", Status: "passed"},
				{ID: "tc_2", Status: "failed"},
			},
		},
	}
	if err := st.Save(rec1); err != nil {
		t.Fatal(err)
	}

	rec2 := &RunRecord{
		ID:          "run-002",
		ProjectName: "elang",
		State:       agent.StateDone,
		CreatedAt:   time.Now(),
		Result: &agent.RunResult{
			Passed: 2, Failed: 0, Total: 2,
			Cases: []agent.CaseResult{
				{ID: "tc_1", Status: "passed"},
				{ID: "tc_2", Status: "passed"},
			},
		},
	}
	if err := st.Save(rec2); err != nil {
		t.Fatal(err)
	}

	got, err := st.Get("run-001")
	if err != nil || len(got.FailedCaseIDs) != 1 || got.FailedCaseIDs[0] != "tc_2" {
		t.Fatalf("unexpected Get(run-001): %+v err=%v", got, err)
	}

	latest, err := st.Latest("elang")
	if err != nil || latest.ID != "run-002" {
		t.Fatalf("expected run-002 as latest, got %+v err=%v", latest, err)
	}

	failedRec, failedIDs, err := st.LatestFailedCaseIDs("elang")
	if err != nil || failedRec.ID != "run-001" || len(failedIDs) != 1 || failedIDs[0] != "tc_2" {
		t.Fatalf("expected run-001 failed IDs [tc_2], got %+v %v %v", failedRec, failedIDs, err)
	}

	artDir, err := st.ArtifactsDir("run-001")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(artDir, "shot.png"), []byte("png"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ResolveArtifactPath("run-001", "shot.png"); err != nil {
		t.Fatalf("expected valid artifact path, got %v", err)
	}
	if _, err := st.ResolveArtifactPath("run-001", "../run.json"); err == nil {
		t.Fatal("expected path traversal rejection")
	}
}

func TestRunStore_RecoverOrphanedRuns(t *testing.T) {
	dir := t.TempDir()
	st1, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	orphan := &RunRecord{
		ID:          "run-orphan",
		ProjectName: "elang",
		State:       agent.StateRunning,
		CreatedAt:   time.Now().Add(-5 * time.Second),
	}
	if err := st1.Save(orphan); err != nil {
		t.Fatal(err)
	}

	// Reopening store simulates a server restart
	st2, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st2.Get("run-orphan")
	if err != nil {
		t.Fatal(err)
	}
	if got.State != agent.StateFailed {
		t.Fatalf("expected StateFailed, got %q", got.State)
	}
	if got.Error != "Interrupted by server restart" {
		t.Fatalf("unexpected error message: %q", got.Error)
	}
	if got.FinishedAt == nil {
		t.Fatal("expected FinishedAt to be set")
	}
	if got.Result == nil || got.Result.DurationMs <= 0 {
		t.Fatalf("expected non-zero DurationMs, got %+v", got.Result)
	}
}
