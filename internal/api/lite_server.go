package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/execution"
	"github.com/go-go-golems/gotest-agent/internal/runstore"
	"github.com/go-go-golems/gotest-agent/internal/spec"
	"github.com/go-go-golems/gotest-agent/internal/webui"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

func (s *Server) initLiteSupport() {
	artDir := "./data/runs"
	specsDir := "./specs"
	if s.cfg != nil {
		if s.cfg.ArtifactsDir != "" {
			artDir = s.cfg.ArtifactsDir
		}
		if s.cfg.SpecsDir != "" {
			specsDir = s.cfg.SpecsDir
		}
	}
	rs, err := runstore.New(artDir)
	if err == nil {
		s.liteRunStore = rs
	}
	h, err := webui.NewHandler(specsDir, s.liteRunStore, s.events)
	if err == nil {
		s.webuiHandler = h
	}
}

func (s *Server) handleGetAPILogs(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !isValidID(id) {
		http.Error(w, "invalid run id", http.StatusBadRequest)
		return
	}
	run, err := s.store.GetRun(r.Context(), id)
	if err != nil {
		http.Error(w, "run not found", http.StatusNotFound)
		return
	}

	var logs interface{} = []interface{}{}
	if run.RunResult != nil && len(run.RunResult.APILogs) > 0 {
		logs = run.RunResult.APILogs
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"run_id": run.ID,
		"logs":   logs,
	})
}

func (s *Server) handleRunDeterministicSpec(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SpecPath string `json:"spec_path"`
		Project  string `json:"project"`
		CaseID   string `json:"case_id"`
		Module   string `json:"module"`
		Tag      string `json:"tag"`
		YAML     string `json:"yaml"`
		BaseURL  string `json:"base_url"`
		Headed   bool   `json:"headed"`
		UATMode  bool   `json:"uat_mode"`
		Video    bool   `json:"video"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}

	var proj *spec.ProjectConfig
	var cases []*spec.TestCaseSpec
	var err error

	switch {
	case strings.TrimSpace(req.YAML) != "":
		var tc spec.TestCaseSpec
		if err := yaml.Unmarshal([]byte(req.YAML), &tc); err != nil {
			http.Error(w, "invalid yaml: "+err.Error(), http.StatusBadRequest)
			return
		}
		if tc.Type == "" {
			if len(tc.Requests) > 0 {
				tc.Type = "api"
			} else {
				tc.Type = "ui"
			}
		}
		proj = spec.DefaultProjectConfig("inline", req.BaseURL)
		cases = []*spec.TestCaseSpec{&tc}
	case req.SpecPath != "":
		cases, proj, err = spec.LoadCaseFile(req.SpecPath)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.CaseID != "" {
			cases = spec.FilterCases(cases, req.CaseID, "", "", "")
		}
	case req.Project != "":
		projDir := req.Project
		if _, stErr := os.Stat(projDir); stErr != nil && s.cfg != nil && s.cfg.SpecsDir != "" {
			projDir = filepath.Join(s.cfg.SpecsDir, req.Project)
		}
		proj, err = spec.LoadProject(projDir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		all, err := spec.DiscoverCases(proj.Dir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		cases = spec.FilterCases(all, req.CaseID, req.Module, req.Tag, "")
	default:
		http.Error(w, "provide spec_path, project, or yaml", http.StatusBadRequest)
		return
	}

	if len(cases) == 0 {
		http.Error(w, "no matching cases found", http.StatusBadRequest)
		return
	}
	if req.BaseURL != "" {
		proj.BaseURL = req.BaseURL
	}

	run := &agent.TestRun{
		ID:          uuid.New().String(),
		ProjectPath: proj.BaseURL,
		Mode:        "deterministic",
		State:       agent.StateRunning,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	if err := s.store.CreateRun(r.Context(), run); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	artBase := "./data/runs"
	chromePath := ""
	if s.cfg != nil {
		if s.cfg.ArtifactsDir != "" {
			artBase = s.cfg.ArtifactsDir
		}
		chromePath = s.cfg.ChromePath
	}

	go func() {
		ctx := context.Background()
		execCtx := execution.NewContext(s.events, s.recordings, s.visuals)
		artDir := filepath.Join(artBase, run.ID, "artifacts")
		combined := &agent.RunResult{Failures: []agent.Failure{}}

		var uiCases, apiCases []*spec.TestCaseSpec
		for _, c := range cases {
			if strings.EqualFold(c.Type, "api") {
				apiCases = append(apiCases, c)
			} else {
				uiCases = append(uiCases, c)
			}
		}

		var runErr error
		if len(uiCases) > 0 {
			pw := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
				Headless:     !req.Headed && !req.UATMode,
				UATMode:      req.UATMode,
				RecordVideo:  req.Video,
				ChromePath:   chromePath,
				ArtifactsDir: artDir,
				StrictMode:   true,
			})
			pw.SetExecContext(execCtx, run.ID)
			res, err := pw.RunSpecSuite(ctx, proj, uiCases)
			if err != nil {
				runErr = err
			} else {
				combined.Passed += res.Passed
				combined.Failed += res.Failed
				combined.Total += res.Total
				combined.Failures = append(combined.Failures, res.Failures...)
				combined.Cases = append(combined.Cases, res.Cases...)
				combined.GuardViolations = append(combined.GuardViolations, res.GuardViolations...)
				combined.Screenshots = append(combined.Screenshots, res.Screenshots...)
			}
		}
		if len(apiCases) > 0 && runErr == nil {
			ar := agent.NewNativeAPIRunner(agent.APIOptions{})
			res, err := ar.RunSpecSuite(ctx, proj, apiCases)
			if err != nil {
				runErr = err
			} else {
				combined.Passed += res.Passed
				combined.Failed += res.Failed
				combined.Total += res.Total
				combined.Failures = append(combined.Failures, res.Failures...)
				combined.Cases = append(combined.Cases, res.Cases...)
				combined.APILogs = append(combined.APILogs, res.APILogs...)
				combined.GuardViolations = append(combined.GuardViolations, res.GuardViolations...)
			}
		}

		now := time.Now()
		run.FinishedAt = &now
		run.UpdatedAt = now
		run.RunResult = combined
		if runErr != nil {
			run.State = agent.StateFailed
			run.Error = runErr.Error()
			s.events.Emit(run.ID, "run_failed", "failed", run.Error, nil)
		} else if combined.Failed > 0 || len(combined.GuardViolations) > 0 {
			run.State = agent.StateFailed
			if len(combined.Failures) > 0 {
				run.Error = combined.Failures[0].Message
			}
			s.events.Emit(run.ID, "run_failed", "failed", "Deterministic run failed", nil)
		} else {
			run.State = agent.StateDone
			s.events.Emit(run.ID, "run_completed", "done", "Deterministic run completed", nil)
		}
		_ = s.store.UpdateRun(ctx, run)
	}()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{"run_id": run.ID, "state": string(run.State)})
}
