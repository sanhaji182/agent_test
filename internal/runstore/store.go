// Package runstore persists lightweight Lite run histories, artifacts, and reports on disk without Postgres.
package runstore

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/agent"
)

// RunRecord stores a complete Lite test run and its metadata.
type RunRecord struct {
	ID                string           `json:"id"`
	ProjectID         string           `json:"project_id,omitempty"`
	ProjectName       string           `json:"project_name"`
	ProjectDir        string           `json:"project_dir,omitempty"`
	TriggeredByUserID string           `json:"triggered_by_user_id,omitempty"`
	TriggeredByEmail  string           `json:"triggered_by_email,omitempty"`
	BaseURL           string           `json:"base_url,omitempty"`
	SuiteID       string           `json:"suite_id,omitempty"`
	SuiteName     string           `json:"suite_name,omitempty"`
	AppVersion    string           `json:"app_version,omitempty"`
	Tester        string           `json:"tester,omitempty"`
	Module        string           `json:"module,omitempty"`
	Tag           string           `json:"tag,omitempty"`
	CaseIDs       []string         `json:"case_ids,omitempty"`
	FailedCaseIDs []string         `json:"failed_case_ids,omitempty"`
	Mode          string           `json:"mode"` // headless | uat | api
	UATMode       bool             `json:"uat_mode,omitempty"`
	VideoEnabled  bool             `json:"video_enabled,omitempty"`
	State         agent.State      `json:"state"`
	Result        *agent.RunResult `json:"result,omitempty"`
	Error         string           `json:"error,omitempty"`
	ReportPath    string           `json:"report_path,omitempty"`
	ArtifactsDir  string           `json:"artifacts_dir,omitempty"`
	CreatedAt     time.Time        `json:"created_at"`
	FinishedAt    *time.Time       `json:"finished_at,omitempty"`
}

// ToTestRun converts a persisted RunRecord into an agent.TestRun for reporting, JUnit, and comparison.
func (r *RunRecord) ToTestRun() *agent.TestRun {
	if r == nil {
		return nil
	}
	tr := &agent.TestRun{
		ID:          r.ID,
		ProjectPath: r.BaseURL,
		Mode:        r.Mode,
		State:       r.State,
		RunResult:   r.Result,
		Error:       r.Error,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.CreatedAt,
		FinishedAt:  r.FinishedAt,
	}
	if r.Result != nil {
		tr.Screenshots = r.Result.Screenshots
	}
	return tr
}

// Store manages persisted run records under BaseDir (e.g. ./data/runs).
type Store struct {
	mu      sync.RWMutex
	pruneMu sync.Mutex // Acquired outside mu to serialize pruning without deadlocking on Delete.
	baseDir string
}

// New creates a file-backed RunStore in baseDir.
func New(baseDir string) (*Store, error) {
	if baseDir == "" {
		baseDir = "./data/runs"
	}
	abs, err := filepath.Abs(baseDir)
	if err != nil {
		abs = baseDir
	}
	if err := os.MkdirAll(abs, 0755); err != nil {
		return nil, fmt.Errorf("create runstore dir %s: %w", abs, err)
	}
	st := &Store{baseDir: abs}
	st.recoverOrphanedRuns()
	return st, nil
}

func (s *Store) recoverOrphanedRuns() {
	entries, err := os.ReadDir(s.baseDir)
	if err != nil {
		return
	}
	now := time.Now()
	for _, e := range entries {
		if !e.IsDir() || !isSafeID(e.Name()) {
			continue
		}
		p := filepath.Join(s.baseDir, e.Name(), "run.json")
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var rec RunRecord
		if err := json.Unmarshal(data, &rec); err != nil {
			continue
		}
		if rec.State != agent.StateRunning && rec.State != agent.StateIdle && rec.State != agent.StateQueued {
			continue
		}
		rec.State = agent.StateFailed
		if strings.TrimSpace(rec.Error) == "" {
			rec.Error = "Interrupted by server restart"
		}
		finished := now
		rec.FinishedAt = &finished
		if rec.Result == nil {
			durMs := int64(1)
			if !rec.CreatedAt.IsZero() {
				if d := now.Sub(rec.CreatedAt).Milliseconds(); d > durMs {
					durMs = d
				}
			}
			rec.Result = &agent.RunResult{
				DurationMs: durMs,
			}
		} else if rec.Result.DurationMs <= 0 && !rec.CreatedAt.IsZero() {
			if d := now.Sub(rec.CreatedAt).Milliseconds(); d > 0 {
				rec.Result.DurationMs = d
			} else {
				rec.Result.DurationMs = 1
			}
		}
		_ = s.Save(&rec)
	}
}

// BaseDir returns the root directory of the run store.
func (s *Store) BaseDir() string {
	return s.baseDir
}

// RunDir returns the dedicated directory for a specific run ID.
func (s *Store) RunDir(runID string) (string, error) {
	if !isSafeID(runID) {
		return "", fmt.Errorf("invalid run id %q", runID)
	}
	return filepath.Join(s.baseDir, runID), nil
}

// ArtifactsDir returns (and creates) the artifacts folder for runID.
func (s *Store) ArtifactsDir(runID string) (string, error) {
	rd, err := s.RunDir(runID)
	if err != nil {
		return "", err
	}
	art := filepath.Join(rd, "artifacts")
	if err := os.MkdirAll(art, 0755); err != nil {
		return "", err
	}
	return art, nil
}

// Save writes/updates a RunRecord to <baseDir>/<id>/run.json and refreshes FailedCaseIDs.
func (s *Store) Save(rec *RunRecord) error {
	if rec == nil || !isSafeID(rec.ID) {
		return fmt.Errorf("invalid run record or ID")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rd := filepath.Join(s.baseDir, rec.ID)
	if err := os.MkdirAll(rd, 0755); err != nil {
		return err
	}

	if rec.Result != nil {
		var failedIDs []string
		for _, c := range rec.Result.Cases {
			if c.Status != "passed" && c.ID != "" {
				failedIDs = append(failedIDs, c.ID)
			}
		}
		rec.FailedCaseIDs = failedIDs
	}

	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(rd, "run.json"), data, 0644)
}

// Delete permanently removes a stored run directory and its artifacts by ID.
func (s *Store) Delete(runID string) error {
	if !isSafeID(runID) {
		return fmt.Errorf("invalid run id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rd := filepath.Join(s.baseDir, runID)
	if _, err := os.Stat(filepath.Join(rd, "run.json")); err != nil {
		if os.IsNotExist(err) {
			return os.ErrNotExist
		}
		return err
	}
	return os.RemoveAll(rd)
}

// Get loads a RunRecord by ID.
func (s *Store) Get(runID string) (*RunRecord, error) {
	if !isSafeID(runID) {
		return nil, fmt.Errorf("invalid run id")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	data, err := os.ReadFile(filepath.Join(s.baseDir, runID, "run.json"))
	if err != nil {
		return nil, err
	}
	var rec RunRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, err
	}
	return &rec, nil
}

// List returns run records sorted newest-first, optionally filtered by projectName.
func (s *Store) List(projectName string, limit int) ([]*RunRecord, error) {
	all, err := s.loadAllLocked()
	if err != nil {
		return nil, err
	}
	var out []*RunRecord
	for _, rec := range all {
		if projectName != "" && !strings.EqualFold(rec.ProjectName, projectName) {
			continue
		}
		out = append(out, rec)
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []*RunRecord{}
	}
	return out, nil
}

// ListByProjectIDs returns run records scoped to allowedProjectIDs (and optional filterProjectID).
func (s *Store) ListByProjectIDs(allowedProjectIDs map[string]bool, filterProjectID string, limit int) ([]*RunRecord, error) {
	all, err := s.loadAllLocked()
	if err != nil {
		return nil, err
	}
	filterProjectID = strings.TrimSpace(filterProjectID)
	var out []*RunRecord
	for _, rec := range all {
		if rec.ProjectID == "" || !allowedProjectIDs[rec.ProjectID] {
			continue
		}
		if filterProjectID != "" && rec.ProjectID != filterProjectID {
			continue
		}
		out = append(out, rec)
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []*RunRecord{}
	}
	return out, nil
}

// PruneProject deletes oldest completed runs beyond keepCompleted for the given project.
func (s *Store) PruneProject(projectID, projectName string, keepCompleted int) (int, error) {
	if keepCompleted <= 0 {
		return 0, nil
	}
	s.pruneMu.Lock()
	defer s.pruneMu.Unlock()

	all, err := s.loadAllLocked()
	if err != nil {
		return 0, err
	}
	var matching []*RunRecord
	for _, rec := range all {
		if projectID != "" {
			if rec.ProjectID != projectID {
				continue
			}
		} else if projectName != "" && !strings.EqualFold(rec.ProjectName, projectName) {
			continue
		}
		if isActiveRunState(rec.State) {
			continue
		}
		matching = append(matching, rec)
	}
	if len(matching) <= keepCompleted {
		return 0, nil
	}
	removed := 0
	for _, rec := range matching[keepCompleted:] {
		if err := s.Delete(rec.ID); err == nil {
			removed++
		}
	}
	return removed, nil
}

// DiskUsageBytes returns the total size in bytes of regular files under the run store directory.
func (s *Store) DiskUsageBytes() int64 {
	return dirSizeBytes(s.baseDir)
}

// PruneOlderThan deletes completed runs older than maxAge as well as stale orphan directories lacking run.json.
func (s *Store) PruneOlderThan(maxAge time.Duration) (int, error) {
	if maxAge <= 0 {
		return 0, nil
	}
	s.pruneMu.Lock()
	defer s.pruneMu.Unlock()

	now := time.Now()
	cutoff := now.Add(-maxAge)
	orphanMaxAge := maxAge
	if orphanMaxAge < time.Hour {
		orphanMaxAge = time.Hour
	}
	orphanCutoff := now.Add(-orphanMaxAge)

	all, err := s.loadAllLocked()
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, rec := range all {
		if isActiveRunState(rec.State) {
			continue
		}
		ref := rec.CreatedAt
		if rec.FinishedAt != nil && !rec.FinishedAt.IsZero() {
			ref = *rec.FinishedAt
		}
		if !ref.IsZero() && ref.Before(cutoff) {
			if err := s.Delete(rec.ID); err == nil {
				removed++
			}
		}
	}

	entries, err := os.ReadDir(s.baseDir)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() || !isSafeID(e.Name()) {
				continue
			}
			rd := filepath.Join(s.baseDir, e.Name())
			if _, statErr := os.Stat(filepath.Join(rd, "run.json")); !os.IsNotExist(statErr) {
				continue
			}
			info, infoErr := e.Info()
			if infoErr != nil {
				continue
			}
			if info.ModTime().Before(orphanCutoff) {
				s.mu.Lock()
				rmErr := os.RemoveAll(rd)
				s.mu.Unlock()
				if rmErr == nil {
					removed++
				}
			}
		}
	}
	return removed, nil
}

// PruneToMaxBytes deletes oldest completed runs across all projects until total disk usage is at or below maxBytes.
func (s *Store) PruneToMaxBytes(maxBytes int64) (int, error) {
	if maxBytes <= 0 {
		return 0, nil
	}
	s.pruneMu.Lock()
	defer s.pruneMu.Unlock()

	all, err := s.loadAllLocked()
	if err != nil {
		return 0, err
	}
	totalBytes := dirSizeBytes(s.baseDir)
	if totalBytes <= maxBytes {
		return 0, nil
	}
	sizes := make(map[string]int64, len(all))
	for _, rec := range all {
		sizes[rec.ID] = dirSizeBytes(filepath.Join(s.baseDir, rec.ID))
	}

	removed := 0
	// all is sorted newest-first; iterate backwards to evict oldest completed runs first.
	for i := len(all) - 1; i >= 0 && totalBytes > maxBytes; i-- {
		rec := all[i]
		if isActiveRunState(rec.State) {
			continue
		}
		if err := s.Delete(rec.ID); err == nil {
			totalBytes -= sizes[rec.ID]
			removed++
		}
	}
	return removed, nil
}

// EnforceRetention runs age-based TTL pruning followed by global byte quota pruning.
func (s *Store) EnforceRetention(maxAge time.Duration, maxBytes int64) (expiredRemoved int, quotaRemoved int, err error) {
	if maxAge > 0 {
		expiredRemoved, err = s.PruneOlderThan(maxAge)
		if err != nil {
			return expiredRemoved, 0, err
		}
	}
	if maxBytes > 0 {
		quotaRemoved, err = s.PruneToMaxBytes(maxBytes)
		if err != nil {
			return expiredRemoved, quotaRemoved, err
		}
	}
	return expiredRemoved, quotaRemoved, nil
}

func isActiveRunState(st agent.State) bool {
	return st == agent.StateRunning || st == agent.StateQueued || st == agent.StateIdle
}

func dirSizeBytes(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		info, iErr := d.Info()
		if iErr != nil {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total
}

// DeleteByProjectID removes all persisted runs belonging to projectID.
func (s *Store) DeleteByProjectID(projectID string) (int, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return 0, nil
	}
	all, err := s.loadAllLocked()
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, rec := range all {
		if rec.ProjectID == projectID {
			if err := s.Delete(rec.ID); err == nil {
				removed++
			}
		}
	}
	return removed, nil
}

func (s *Store) loadAllLocked() ([]*RunRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries, err := os.ReadDir(s.baseDir)
	if err != nil {
		return nil, err
	}
	var out []*RunRecord
	for _, e := range entries {
		if !e.IsDir() || !isSafeID(e.Name()) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.baseDir, e.Name(), "run.json"))
		if err != nil {
			continue
		}
		var rec RunRecord
		if err := json.Unmarshal(data, &rec); err != nil {
			continue
		}
		out = append(out, &rec)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// Latest returns the most recent RunRecord (optionally filtered by projectName).
func (s *Store) Latest(projectName string) (*RunRecord, error) {
	list, err := s.List(projectName, 1)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, os.ErrNotExist
	}
	return list[0], nil
}

// LatestFailedCaseIDs returns the most recent run (that has failed cases or matching project) and its failed case IDs.
func (s *Store) LatestFailedCaseIDs(projectName string) (*RunRecord, []string, error) {
	list, err := s.List(projectName, 20)
	if err != nil {
		return nil, nil, err
	}
	for _, rec := range list {
		if len(rec.FailedCaseIDs) > 0 {
			return rec, append([]string(nil), rec.FailedCaseIDs...), nil
		}
	}
	return nil, nil, fmt.Errorf("no recent failed run found")
}

// ResolveArtifactPath safely resolves a filename inside runID/artifacts (blocking path traversal).
func (s *Store) ResolveArtifactPath(runID, filename string) (string, error) {
	if !isSafeID(runID) {
		return "", fmt.Errorf("invalid run id")
	}
	cleanName := filepath.Base(filename)
	if cleanName == "." || cleanName == ".." || cleanName != filename || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		return "", fmt.Errorf("invalid artifact filename")
	}
	artDir := filepath.Join(s.baseDir, runID, "artifacts")
	target := filepath.Join(artDir, cleanName)
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	absArt, _ := filepath.Abs(artDir)
	if !strings.HasPrefix(absTarget, absArt+string(filepath.Separator)) {
		return "", fmt.Errorf("path traversal blocked")
	}
	if _, err := os.Stat(absTarget); err != nil {
		return "", err
	}
	realArt, err := filepath.EvalSymlinks(absArt)
	if err != nil {
		return "", err
	}
	realTarget, err := filepath.EvalSymlinks(absTarget)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(realTarget, realArt+string(filepath.Separator)) {
		return "", fmt.Errorf("symlink traversal blocked")
	}
	return absTarget, nil
}

func isSafeID(id string) bool {
	if len(id) < 1 || len(id) > 80 {
		return false
	}
	for _, c := range id {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}
