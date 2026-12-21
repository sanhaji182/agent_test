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

func TestStore_PruneOlderThan(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	oldDoneTime := now.Add(-10 * 24 * time.Hour)
	oldDone := &RunRecord{
		ID:          "old-done",
		ProjectName: "demo",
		State:       agent.StateDone,
		CreatedAt:   oldDoneTime,
		FinishedAt:  &oldDoneTime,
	}
	recentDoneTime := now.Add(-2 * 24 * time.Hour)
	recentDone := &RunRecord{
		ID:          "recent-done",
		ProjectName: "demo",
		State:       agent.StateDone,
		CreatedAt:   recentDoneTime,
		FinishedAt:  &recentDoneTime,
	}
	oldRunning := &RunRecord{
		ID:          "old-running",
		ProjectName: "demo",
		State:       agent.StateRunning,
		CreatedAt:   oldDoneTime,
	}
	oldQueued := &RunRecord{
		ID:          "old-queued",
		ProjectName: "demo",
		State:       agent.StateQueued,
		CreatedAt:   oldDoneTime,
	}
	for _, rec := range []*RunRecord{oldDone, recentDone, oldRunning, oldQueued} {
		if err := st.Save(rec); err != nil {
			t.Fatal(err)
		}
	}

	// Create a stale orphan directory without run.json.
	orphanDir := filepath.Join(dir, "stale-orphan")
	if err := os.MkdirAll(orphanDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(orphanDir, oldDoneTime, oldDoneTime); err != nil {
		t.Fatal(err)
	}

	removed, err := st.PruneOlderThan(7 * 24 * time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 2 {
		t.Fatalf("expected 2 removed (old-done + stale-orphan), got %d", removed)
	}
	if _, err := st.Get("old-done"); !os.IsNotExist(err) {
		t.Fatalf("expected old-done deleted, got err=%v", err)
	}
	if _, err := os.Stat(orphanDir); !os.IsNotExist(err) {
		t.Fatalf("expected stale-orphan deleted, got err=%v", err)
	}
	for _, keep := range []string{"recent-done", "old-running", "old-queued"} {
		if _, err := st.Get(keep); err != nil {
			t.Fatalf("expected %s to be kept, got err=%v", keep, err)
		}
	}
}

func TestStore_PruneToMaxBytes(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	payload := make([]byte, 4096)
	for i := range payload {
		payload[i] = 'x'
	}
	makeRun := func(id string, age time.Duration, state agent.State) {
		ts := now.Add(-age)
		rec := &RunRecord{ID: id, ProjectName: "demo", State: state, CreatedAt: ts}
		if state == agent.StateDone {
			rec.FinishedAt = &ts
		}
		if err := st.Save(rec); err != nil {
			t.Fatal(err)
		}
		artDir, err := st.ArtifactsDir(id)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(artDir, "shot.jpg"), payload, 0644); err != nil {
			t.Fatal(err)
		}
	}

	makeRun("oldest-done", 3*time.Hour, agent.StateDone)
	makeRun("oldest-running", 4*time.Hour, agent.StateRunning)
	makeRun("mid-done", 2*time.Hour, agent.StateDone)
	makeRun("newest-done", 1*time.Hour, agent.StateDone)

	// Allow roughly 2 runs (~10 KB) so oldest-done and mid-done must be evicted, while oldest-running stays.
	capBytes := int64(10 * 1024)
	removed, err := st.PruneToMaxBytes(capBytes)
	if err != nil {
		t.Fatal(err)
	}
	if removed < 2 {
		t.Fatalf("expected at least 2 oldest completed runs evicted, got %d", removed)
	}
	if got := st.DiskUsageBytes(); got > capBytes {
		t.Fatalf("expected disk usage <= %d, got %d", capBytes, got)
	}
	if _, err := st.Get("oldest-done"); !os.IsNotExist(err) {
		t.Fatalf("expected oldest-done evicted, got err=%v", err)
	}
	if _, err := st.Get("mid-done"); !os.IsNotExist(err) {
		t.Fatalf("expected mid-done evicted, got err=%v", err)
	}
	if _, err := st.Get("newest-done"); err != nil {
		t.Fatalf("expected newest-done kept, got err=%v", err)
	}
	if _, err := st.Get("oldest-running"); err != nil {
		t.Fatalf("expected oldest-running protected, got err=%v", err)
	}
}

func TestStore_EnforceRetention(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	payload := make([]byte, 4096)

	oldTS := now.Add(-10 * 24 * time.Hour)
	for _, spec := range []struct {
		id string
		ts time.Time
	}{
		{"expired", oldTS},
		{"keep-old", now.Add(-3 * time.Hour)},
		{"keep-new", now.Add(-1 * time.Hour)},
	} {
		ts := spec.ts
		if err := st.Save(&RunRecord{ID: spec.id, ProjectName: "demo", State: agent.StateDone, CreatedAt: ts, FinishedAt: &ts}); err != nil {
			t.Fatal(err)
		}
		artDir, _ := st.ArtifactsDir(spec.id)
		_ = os.WriteFile(filepath.Join(artDir, "shot.jpg"), payload, 0644)
	}

	expired, quota, err := st.EnforceRetention(7*24*time.Hour, 6*1024)
	if err != nil {
		t.Fatal(err)
	}
	if expired != 1 {
		t.Fatalf("expected 1 expired run removed, got %d", expired)
	}
	if quota != 1 {
		t.Fatalf("expected 1 quota run removed, got %d", quota)
	}
	if _, err := st.Get("keep-new"); err != nil {
		t.Fatalf("expected keep-new retained, got err=%v", err)
	}
	if st.DiskUsageBytes() > 6*1024 {
		t.Fatalf("expected disk usage <= 6144, got %d", st.DiskUsageBytes())
	}
}
