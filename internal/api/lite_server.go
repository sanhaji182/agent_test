package api

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/config"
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
	opts := webui.Options{
		JWTAuth:        s.jwtAuth,
		UserStore:      s.userStore,
		KeyStore:       s.keyStore,
		LockChromePath: true,
		SandboxFiles:   true,
	}
	if s.cfg != nil {
		if s.cfg.ArtifactsDir != "" {
			artDir = s.cfg.ArtifactsDir
		}
		if s.cfg.SpecsDir != "" {
			specsDir = s.cfg.SpecsDir
		}
		opts.APIKey = s.cfg.APIKey
		opts.MultiUser = s.cfg.MultiUser
		opts.Workspace = s.wsStore
		opts.ProjectsDir = s.cfg.ProjectsDir
		opts.MaxRunsPerProject = s.cfg.MaxRunsPerProject
		opts.MaxArtifactsMB = s.cfg.MaxArtifactsMB
		opts.RunRetentionDays = s.cfg.RunRetentionDays
		opts.DisableVideo = s.cfg.DisableVideo
		opts.MaxQueuedRuns = s.cfg.MaxQueuedRuns
		opts.AdminEmail = s.cfg.AdminEmail
		opts.AdminPassword = s.cfg.AdminPassword
		opts.AdminPasswordHash = s.cfg.AdminPasswordHash
		opts.ChromePath = s.cfg.ChromePath
		opts.DisableRecorder = s.cfg.DisableRecorder
		opts.ForceHeadless = s.cfg.ForceHeadless
		opts.ReadOnly = s.cfg.ReadOnly
		opts.DisableLogCheck = s.cfg.DisableLogCheck
		opts.GlobalDenyHosts = config.SplitCSV(s.cfg.GlobalDenyHosts)
		opts.GlobalAllowedHosts = config.SplitCSV(s.cfg.GlobalAllowedHosts)
		opts.LogCheckAllowedDirs = config.SplitCSV(s.cfg.LogCheckDirs)
		opts.MaxConcurrentRuns = s.cfg.MaxConcurrentRuns
		if s.cfg.RunTimeoutSeconds > 0 {
			opts.RunTimeout = time.Duration(s.cfg.RunTimeoutSeconds) * time.Second
		}
	}
	rs, err := runstore.New(artDir)
	if err == nil {
		s.liteRunStore = rs
	}
	evStore := s.liteEvents
	if evStore == nil {
		evStore = s.events
	}
	h, err := webui.NewHandlerWithOptions(specsDir, s.liteRunStore, evStore, opts)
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

	specsDir := "./specs"
	if s.cfg != nil && strings.TrimSpace(s.cfg.SpecsDir) != "" {
		specsDir = s.cfg.SpecsDir
	}

	var proj *spec.ProjectConfig
	var cases []*spec.TestCaseSpec
	var err error
	requireAllowedHosts := false

	switch {
	case strings.TrimSpace(req.YAML) != "":
		if s.cfg != nil && s.cfg.ReadOnly {
			writeJSONError(w, http.StatusForbidden, "inline yaml execution disabled in read-only mode (GOTEST_READONLY=true)")
			return
		}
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
		if s.cfg != nil && (s.cfg.HasAuthCredentials() || s.cfg.AuthRequired || (strings.TrimSpace(s.cfg.AppEnv) != "" && !strings.EqualFold(s.cfg.AppEnv, "development"))) {
			requireAllowedHosts = true
		}
	case req.SpecPath != "":
		safeSpec, pathErr := spec.SafePathWithin(specsDir, req.SpecPath, spec.SafePathOptions{
			DenyDotfiles:  true,
			DenyLocalYAML: true,
			AllowedExts:   []string{".yaml", ".yml"},
		})
		if pathErr != nil {
			http.Error(w, pathErr.Error(), http.StatusBadRequest)
			return
		}
		cases, proj, err = spec.LoadCaseFile(safeSpec)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.CaseID != "" {
			cases = spec.FilterCases(cases, req.CaseID, "", "", "")
		}
	case req.Project != "":
		projDir, pathErr := spec.SafePathWithin(specsDir, req.Project, spec.SafePathOptions{
			DenyDotfiles: true,
		})
		if pathErr != nil {
			http.Error(w, pathErr.Error(), http.StatusBadRequest)
			return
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

	useSem := cap(s.runSem) > 0
	if useSem {
		select {
		case s.runSem <- struct{}{}:
		default:
			writeJSONError(w, http.StatusTooManyRequests, "server busy: max concurrent test runs reached")
			return
		}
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
		if useSem {
			<-s.runSem
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	artBase := "./data/runs"
	chromePath := ""
	runTimeout := 10 * time.Minute
	var globalDeny, globalAllow, logDirs []string
	var disableLogCheck, forceHeadless, disableVideo bool
	if s.cfg != nil {
		if s.cfg.ArtifactsDir != "" {
			artBase = s.cfg.ArtifactsDir
		}
		chromePath = s.cfg.ChromePath
		if s.cfg.RunTimeoutSeconds > 0 {
			runTimeout = time.Duration(s.cfg.RunTimeoutSeconds) * time.Second
		}
		globalDeny = config.SplitCSV(s.cfg.GlobalDenyHosts)
		globalAllow = config.SplitCSV(s.cfg.GlobalAllowedHosts)
		logDirs = config.SplitCSV(s.cfg.LogCheckDirs)
		disableLogCheck = s.cfg.DisableLogCheck
		forceHeadless = s.cfg.ForceHeadless
		disableVideo = s.cfg.DisableVideo
	}
	if s.wsStore != nil {
		if list, err := s.wsStore.ListBlockedHosts(r.Context()); err == nil {
			for _, item := range list {
				if p := strings.TrimSpace(item.Pattern); p != "" {
					globalDeny = append(globalDeny, p)
				}
			}
		}
	}
	isolatedEnv := s.cfg != nil && s.cfg.MultiUser

	go func() {
		if useSem {
			defer func() { <-s.runSem }()
		}
		ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
		defer cancel()

		execCtx := execution.NewContext(s.events, s.recordings, s.visuals)
		artDir := filepath.Join(artBase, run.ID, "artifacts")
		allCases, _ := spec.DiscoverCases(proj.Dir)
		uatMode := req.UATMode && !forceHeadless
		headless := (!req.Headed && !uatMode) || forceHeadless

		combined, runErr := agent.ExecuteUnifiedSuite(ctx, proj, cases, agent.UnifiedSuiteOptions{
			AllCases: allCases,
			ExecCtx:  execCtx,
			RunID:    run.ID,
			Playwright: agent.PlaywrightOptions{
				Headless:                headless,
				UATMode:                 uatMode,
				RecordVideo:             req.Video && !disableVideo,
				ChromePath:              chromePath,
				IgnoreProjectChromePath: true,
				SandboxFiles:            true,
				IsolatedEnv:             isolatedEnv,
				GlobalDenyHosts:         globalDeny,
				GlobalAllowedHosts:      globalAllow,
				RequireAllowedHosts:     requireAllowedHosts,
				DisableLogCheck:         disableLogCheck,
				LogCheckAllowedDirs:     logDirs,
				ArtifactsDir:            artDir,
				StrictMode:              true,
			},
		})
		if combined == nil {
			combined = &agent.RunResult{Failures: []agent.Failure{}}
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
		_ = s.store.UpdateRun(context.Background(), run)
	}()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{"run_id": run.ID, "state": string(run.State)})
}
