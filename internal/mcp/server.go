// Package mcp provides the Model Context Protocol (MCP) server for IDE & AI Agent integration.
// Deterministic offline tools: list_specs, run_spec, run_suite, get_run_report
// Optional LLM tools: run_tests, analyze_project, generate_test_plan, get_run_status
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/compare"
	"github.com/go-go-golems/gotest-agent/internal/report"
	"github.com/go-go-golems/gotest-agent/internal/runstore"
	"github.com/go-go-golems/gotest-agent/internal/spec"
	"github.com/google/uuid"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Server exposes GoTest Agent tools via MCP stdio.
type Server struct {
	mcpServer *server.MCPServer
	agent     *agent.Agent
	llm       agent.LLM
	specsDir  string
	runStore  *runstore.Store

	mu   sync.RWMutex
	runs map[string]*agent.TestRun
}

// NewServer creates an MCP server with optional Agent/LLM and default Lite spec support.
func NewServer(a *agent.Agent, llm agent.LLM) *Server {
	rs, _ := runstore.New("./data/runs")
	return NewLiteServer("./specs", rs, a, llm)
}

// NewLiteServer creates an MCP server configured with explicit specsDir and runstore.
func NewLiteServer(specsDir string, rs *runstore.Store, a *agent.Agent, llm agent.LLM) *Server {
	if specsDir == "" {
		specsDir = "./specs"
	}
	s := server.NewMCPServer("gotest-agent", "2.0.0-lite")
	srv := &Server{
		mcpServer: s,
		agent:     a,
		llm:       llm,
		specsDir:  specsDir,
		runStore:  rs,
		runs:      make(map[string]*agent.TestRun),
	}
	srv.registerTools()
	return srv
}

func (s *Server) registerTools() {
	// --- Deterministic Offline Tools (Zero LLM, Zero Docker) ---
	s.mcpServer.AddTool(
		mcp.NewTool("list_specs",
			mcp.WithDescription("List discovered test projects and scenarios (offline, deterministic)"),
			mcp.WithString("specs_dir", mcp.Description("Root specs directory (default ./specs)")),
			mcp.WithString("project", mcp.Description("Filter by project name")),
			mcp.WithString("module", mcp.Description("Filter by module")),
			mcp.WithString("tag", mcp.Description("Filter by tag")),
		),
		s.handleListSpecs,
	)

	s.mcpServer.AddTool(
		mcp.NewTool("run_spec",
			mcp.WithDescription("Execute a single deterministic UI or API test case offline using local Chrome or net/http"),
			mcp.WithString("spec_path", mcp.Description("Path to a specific YAML/JSON spec file")),
			mcp.WithString("project", mcp.Description("Project name or directory under specs_dir")),
			mcp.WithString("case_id", mcp.Description("Specific test case ID inside project")),
			mcp.WithString("specs_dir", mcp.Description("Root specs directory (default ./specs)")),
			mcp.WithString("base_url", mcp.Description("Optional base_url override")),
			mcp.WithBoolean("headed", mcp.Description("Show Chrome browser window")),
			mcp.WithBoolean("uat", mcp.Description("Enable UAT mode (headed + slow motion + HUD + screenshots)")),
			mcp.WithBoolean("video", mcp.Description("Record WebM video")),
		),
		s.handleRunSpec,
	)

	s.mcpServer.AddTool(
		mcp.NewTool("run_suite",
			mcp.WithDescription("Execute a project suite or filtered module/tag offline with 0 false-green guards"),
			mcp.WithString("project", mcp.Required(), mcp.Description("Project name or directory")),
			mcp.WithString("suite", mcp.Description("Optional named suite ID from suites/*.yaml (runs in exact order)")),
			mcp.WithString("specs_dir", mcp.Description("Root specs directory (default ./specs)")),
			mcp.WithString("module", mcp.Description("Filter by module")),
			mcp.WithString("tag", mcp.Description("Filter by tag")),
			mcp.WithString("base_url", mcp.Description("Optional base_url override")),
			mcp.WithBoolean("headed", mcp.Description("Show Chrome browser window")),
			mcp.WithBoolean("video", mcp.Description("Record WebM video")),
		),
		s.handleRunSuite,
	)

	s.mcpServer.AddTool(
		mcp.NewTool("compare_runs",
			mcp.WithDescription("Compare two stored runs to detect regressions, recovered scenarios, and latency slowdowns"),
			mcp.WithString("target_run_id", mcp.Required(), mcp.Description("Newer run ID to inspect")),
			mcp.WithString("base_run_id", mcp.Description("Baseline run ID (optional; defaults to latest prior run of same project)")),
		),
		s.handleCompareRuns,
	)

	s.mcpServer.AddTool(
		mcp.NewTool("get_run_report",
			mcp.WithDescription("Get structured run summary, guard violations, failures, and HTML report path"),
			mcp.WithString("run_id", mcp.Required(), mcp.Description("Run ID")),
		),
		s.handleGetRunReport,
	)

	// --- Optional LLM Pipeline Tools ---
	s.mcpServer.AddTool(
		mcp.NewTool("run_tests",
			mcp.WithDescription("Run LLM-driven tests on a project (requires LLM API key; prefer run_spec/run_suite for deterministic tests)"),
			mcp.WithString("project_path", mcp.Required(), mcp.Description("Path to project")),
			mcp.WithString("requirements", mcp.Description("Test requirements")),
		),
		s.handleRunTests,
	)

	s.mcpServer.AddTool(
		mcp.NewTool("analyze_project",
			mcp.WithDescription("Analyze a project codebase via LLM"),
			mcp.WithString("project_path", mcp.Required(), mcp.Description("Path to project")),
		),
		s.handleAnalyzeProject,
	)

	s.mcpServer.AddTool(
		mcp.NewTool("generate_test_plan",
			mcp.WithDescription("Generate a test plan for a project via LLM"),
			mcp.WithString("project_path", mcp.Required(), mcp.Description("Path to project")),
			mcp.WithString("requirements", mcp.Description("Test requirements")),
		),
		s.handleGenerateTestPlan,
	)

	s.mcpServer.AddTool(
		mcp.NewTool("get_run_status",
			mcp.WithDescription("Get status of a test run"),
			mcp.WithString("run_id", mcp.Required(), mcp.Description("Run ID")),
		),
		s.handleGetRunStatus,
	)
}

func (s *Server) handleListSpecs(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	specsDir := strArg(req.Params.Arguments, "specs_dir", s.specsDir)
	projFilter := strArg(req.Params.Arguments, "project", "")
	modFilter := strArg(req.Params.Arguments, "module", "")
	tagFilter := strArg(req.Params.Arguments, "tag", "")

	projects, err := spec.DiscoverProjects(specsDir)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("discover projects failed: %v", err)), nil
	}

	type projectEntry struct {
		Name    string               `json:"name"`
		BaseURL string               `json:"base_url"`
		Dir     string               `json:"dir"`
		Cases   []*spec.TestCaseSpec `json:"cases"`
	}
	var out []projectEntry
	for _, p := range projects {
		if projFilter != "" && !strings.EqualFold(p.Name, projFilter) && filepath.Base(p.Dir) != projFilter {
			continue
		}
		cases, err := spec.DiscoverCases(p.Dir)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("discover cases for %s: %v", p.Name, err)), nil
		}
		filtered := spec.FilterCases(cases, "", modFilter, tagFilter, "")
		out = append(out, projectEntry{
			Name:    p.Name,
			BaseURL: p.BaseURL,
			Dir:     p.Dir,
			Cases:   filtered,
		})
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return mcp.NewToolResultText(string(b)), nil
}

func (s *Server) handleRunSpec(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	specPath := strArg(req.Params.Arguments, "spec_path", "")
	projName := strArg(req.Params.Arguments, "project", "")
	caseID := strArg(req.Params.Arguments, "case_id", "")
	specsDir := strArg(req.Params.Arguments, "specs_dir", s.specsDir)
	baseURL := strArg(req.Params.Arguments, "base_url", "")
	headed := boolArg(req.Params.Arguments, "headed")
	uat := boolArg(req.Params.Arguments, "uat")
	video := boolArg(req.Params.Arguments, "video")

	var proj *spec.ProjectConfig
	var cases []*spec.TestCaseSpec
	var allCases []*spec.TestCaseSpec
	var err error

	if specPath != "" {
		cases, proj, err = spec.LoadCaseFile(specPath)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("load spec_path: %v", err)), nil
		}
		if proj != nil && proj.Dir != "" {
			allCases, _ = spec.DiscoverCases(proj.Dir)
		}
		if caseID != "" {
			cases = spec.FilterCases(cases, caseID, "", "", "")
		}
	} else if projName != "" {
		proj, err = resolveProject(specsDir, projName)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		allCases, err = spec.DiscoverCases(proj.Dir)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		cases = spec.FilterCases(allCases, caseID, "", "", "")
	} else {
		return mcp.NewToolResultError("provide either spec_path or project (+ optional case_id)"), nil
	}

	if len(cases) == 0 {
		return mcp.NewToolResultError("no matching test cases found"), nil
	}
	return s.executeDeterministic(ctx, proj, cases, allCases, "", "", baseURL, headed, uat, video)
}

func (s *Server) handleRunSuite(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	projName := strArg(req.Params.Arguments, "project", "")
	suiteID := strArg(req.Params.Arguments, "suite", "")
	specsDir := strArg(req.Params.Arguments, "specs_dir", s.specsDir)
	mod := strArg(req.Params.Arguments, "module", "")
	tag := strArg(req.Params.Arguments, "tag", "")
	baseURL := strArg(req.Params.Arguments, "base_url", "")
	headed := boolArg(req.Params.Arguments, "headed")
	video := boolArg(req.Params.Arguments, "video")

	proj, err := resolveProject(specsDir, projName)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	all, err := spec.DiscoverCases(proj.Dir)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	var cases []*spec.TestCaseSpec
	suiteName := ""
	if suiteID != "" {
		suites, sErr := spec.DiscoverSuites(proj.Dir)
		if sErr != nil {
			return mcp.NewToolResultError(sErr.Error()), nil
		}
		found := spec.FindSuiteByID(suites, suiteID)
		if found == nil {
			return mcp.NewToolResultError(fmt.Sprintf("suite %q not found in project %s", suiteID, proj.Name)), nil
		}
		suiteID = found.ID
		suiteName = found.Name
		cases = spec.SelectCasesInOrder(all, found.CaseIDs)
	} else {
		cases = spec.FilterCases(all, "", mod, tag, "")
	}
	if len(cases) == 0 {
		return mcp.NewToolResultError("no matching test cases found"), nil
	}
	return s.executeDeterministic(ctx, proj, cases, all, suiteID, suiteName, baseURL, headed, false, video)
}

func (s *Server) executeDeterministic(
	ctx context.Context,
	proj *spec.ProjectConfig,
	cases, allCases []*spec.TestCaseSpec,
	suiteID, suiteName string,
	baseURL string,
	headed, uat, video bool,
) (*mcp.CallToolResult, error) {
	runID := uuid.New().String()
	artDir := filepath.Join("./data/runs", runID, "artifacts")
	if s.runStore != nil {
		if d, err := s.runStore.ArtifactsDir(runID); err == nil {
			artDir = d
		}
	}

	combined, err := agent.ExecuteUnifiedSuite(ctx, proj, cases, agent.UnifiedSuiteOptions{
		AllCases: allCases,
		Playwright: agent.PlaywrightOptions{
			Headless:        !headed && !uat,
			UATMode:         uat,
			ScreenshotMode:  "evidence",
			RecordVideo:     video,
			ArtifactsDir:    artDir,
			BaseURLOverride: baseURL,
			StrictMode:      true,
		},
	})
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("suite execution failed: %v", err)), nil
	}

	state := agent.StateDone
	if combined.Failed > 0 || len(combined.GuardViolations) > 0 {
		state = agent.StateFailed
	}

	now := time.Now()
	targetBase := proj.BaseURL
	if baseURL != "" {
		targetBase = baseURL
	}
	tr := &agent.TestRun{
		ID:          runID,
		ProjectPath: targetBase,
		Mode:        "deterministic",
		State:       state,
		RunResult:   combined,
		CreatedAt:   now,
		UpdatedAt:   now,
		FinishedAt:  &now,
	}

	// Write UAT HTML report
	var repPath string
	if s.runStore != nil {
		if rd, err := s.runStore.RunDir(runID); err == nil {
			repPath = filepath.Join(rd, "report.html")
			if f, err := os.Create(repPath); err == nil {
				_ = report.GenerateUATReport(f, tr, report.UATReportMeta{
					ProjectName: proj.Name,
					SuiteName:   suiteName,
					Mode:        "MCP Deterministic",
				})
				_ = f.Close()
				combined.ReportPath = repPath
			}
			caseIDs := make([]string, 0, len(cases))
			for _, c := range cases {
				caseIDs = append(caseIDs, c.ID)
			}
			_ = s.runStore.Save(&runstore.RunRecord{
				ID:           runID,
				ProjectName:  proj.Name,
				ProjectDir:   proj.Dir,
				BaseURL:      targetBase,
				SuiteID:      suiteID,
				SuiteName:    suiteName,
				CaseIDs:      caseIDs,
				Mode:         "mcp",
				State:        state,
				Result:       combined,
				ReportPath:   repPath,
				ArtifactsDir: artDir,
				CreatedAt:    now,
				FinishedAt:   &now,
			})
		}
	}

	s.mu.Lock()
	s.runs[runID] = tr
	s.mu.Unlock()

	b, _ := json.MarshalIndent(tr, "", "  ")
	return mcp.NewToolResultText(string(b)), nil
}

func (s *Server) handleCompareRuns(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	targetID := strArg(req.Params.Arguments, "target_run_id", "")
	baseID := strArg(req.Params.Arguments, "base_run_id", "")
	if targetID == "" {
		return mcp.NewToolResultError("target_run_id is required"), nil
	}
	if s.runStore == nil {
		return mcp.NewToolResultError("runStore is unavailable"), nil
	}
	targetRec, err := s.runStore.Get(targetID)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("target run %s not found: %v", targetID, err)), nil
	}
	var baseRec *runstore.RunRecord
	if baseID != "" {
		baseRec, err = s.runStore.Get(baseID)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("base run %s not found: %v", baseID, err)), nil
		}
	} else {
		list, lErr := s.runStore.List(targetRec.ProjectName, 30)
		if lErr == nil {
			for _, cand := range list {
				if cand.ID != targetRec.ID && cand.State != agent.StateRunning {
					baseRec = cand
					break
				}
			}
		}
		if baseRec == nil {
			return mcp.NewToolResultError("no prior run available to compare against"), nil
		}
	}
	res := compare.Compare(baseRec.ToTestRun(), targetRec.ToTestRun())
	b, _ := json.MarshalIndent(res, "", "  ")
	return mcp.NewToolResultText(string(b)), nil
}

func (s *Server) handleGetRunReport(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	runID := strArg(req.Params.Arguments, "run_id", "")

	s.mu.RLock()
	tr, ok := s.runs[runID]
	s.mu.RUnlock()
	if ok {
		b, _ := json.MarshalIndent(tr, "", "  ")
		return mcp.NewToolResultText(string(b)), nil
	}

	if s.runStore != nil {
		if rec, err := s.runStore.Get(runID); err == nil {
			b, _ := json.MarshalIndent(rec, "", "  ")
			return mcp.NewToolResultText(string(b)), nil
		}
	}
	return mcp.NewToolResultError(fmt.Sprintf("run %s not found", runID)), nil
}

// --- Legacy LLM-based tools ---

func (s *Server) handleRunTests(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if s.agent == nil || s.llm == nil {
		return mcp.NewToolResultError("LLM not configured; use deterministic tools run_spec / run_suite instead, or set ANTHROPIC_API_KEY"), nil
	}
	path, _ := req.Params.Arguments["project_path"].(string)
	reqs, _ := req.Params.Arguments["requirements"].(string)

	run := &agent.TestRun{
		ID:           uuid.New().String(),
		ProjectPath:  path,
		Requirements: reqs,
		State:        agent.StateIdle,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	s.mu.Lock()
	s.runs[run.ID] = run
	s.mu.Unlock()

	if err := s.agent.Execute(ctx, run); err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("run failed: %v", err)), nil
	}

	result, _ := json.Marshal(run)
	return mcp.NewToolResultText(string(result)), nil
}

func (s *Server) handleAnalyzeProject(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if s.llm == nil {
		return mcp.NewToolResultError("LLM not configured; set ANTHROPIC_API_KEY to use analyze_project"), nil
	}
	path, _ := req.Params.Arguments["project_path"].(string)
	analysis, err := s.llm.AnalyzeCodebase(ctx, path)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("analysis failed: %v", err)), nil
	}
	return mcp.NewToolResultText(analysis), nil
}

func (s *Server) handleGenerateTestPlan(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if s.llm == nil {
		return mcp.NewToolResultError("LLM not configured; set ANTHROPIC_API_KEY to use generate_test_plan"), nil
	}
	path, _ := req.Params.Arguments["project_path"].(string)
	reqs, _ := req.Params.Arguments["requirements"].(string)

	analysis, err := s.llm.AnalyzeCodebase(ctx, path)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("analysis failed: %v", err)), nil
	}
	plan, err := s.llm.GenerateTestPlan(ctx, analysis, reqs)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("plan generation failed: %v", err)), nil
	}
	result, _ := json.Marshal(plan)
	return mcp.NewToolResultText(string(result)), nil
}

func (s *Server) handleGetRunStatus(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	runID, _ := req.Params.Arguments["run_id"].(string)
	s.mu.RLock()
	run, ok := s.runs[runID]
	s.mu.RUnlock()
	if !ok {
		return mcp.NewToolResultError(fmt.Sprintf("run %s not found", runID)), nil
	}
	result, _ := json.Marshal(run)
	return mcp.NewToolResultText(string(result)), nil
}

// Serve starts the MCP server via stdio.
func (s *Server) Serve() error {
	return server.ServeStdio(s.mcpServer)
}

func resolveProject(specsDir, name string) (*spec.ProjectConfig, error) {
	if info, err := os.Stat(name); err == nil && info.IsDir() {
		return spec.LoadProject(name)
	}
	projects, err := spec.DiscoverProjects(specsDir)
	if err != nil {
		return nil, err
	}
	for _, p := range projects {
		if strings.EqualFold(p.Name, name) || filepath.Base(p.Dir) == name {
			return p, nil
		}
	}
	return nil, fmt.Errorf("project %q not found in %s", name, specsDir)
}

func strArg(args map[string]any, key, def string) string {
	if v, ok := args[key].(string); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return def
}

func boolArg(args map[string]any, key string) bool {
	if v, ok := args[key].(bool); ok {
		return v
	}
	return false
}
