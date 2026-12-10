// Package runstore persists lightweight Lite run histories, artifacts, and reports on disk without Postgres.
package runstore

import (
	"encoding/json"
	"fmt"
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
	ID            string           `json:"id"`
	ProjectName   string           `json:"project_name"`
	ProjectDir    string           `json:"project_dir,omitempty"`
	BaseURL       string           `json:"base_url,omitempty"`
	SuiteID       string           `json:"suite_id,omitempty"`
	SuiteName     string           `json:"suite_name,omitempty"`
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

// Store manages persisted run records under BaseDir (e.g. ./data/runs).
type Store struct {
	mu      sync.RWMutex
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
		if rec.State != agent.StateRunning && rec.State != agent.StateIdle {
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
		if projectName != "" && !strings.EqualFold(rec.ProjectName, projectName) {
			continue
		}
		out = append(out, &rec)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []*RunRecord{}
	}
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
