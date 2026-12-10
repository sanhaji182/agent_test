// Package webui provides the modern embedded QA Studio UI and Lite HTTP API without Docker or Node runtime.
package webui

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/events"
	"github.com/go-go-golems/gotest-agent/internal/execution"
	"github.com/go-go-golems/gotest-agent/internal/recordings"
	"github.com/go-go-golems/gotest-agent/internal/report"
	"github.com/go-go-golems/gotest-agent/internal/runstore"
	"github.com/go-go-golems/gotest-agent/internal/spec"
	"github.com/go-go-golems/gotest-agent/internal/visual"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

//go:embed assets/*
var assetsFS embed.FS

var nonSlugRe = regexp.MustCompile(`[^a-z0-9_-]+`)

type activeRecSession struct {
	session     *agent.RecorderSession
	outPath     string
	caseID      string
	caseName    string
	module      string
	authProfile string
	insertOnly  bool
}

// Handler serves the embedded QA Studio SPA and Lite API endpoints.
type Handler struct {
	router   *chi.Mux
	specsDir string
	runStore *runstore.Store
	events   *events.Store
	recs     *recordings.Store
	visuals  *visual.Store

	recMu         sync.Mutex
	recordings    map[string]*activeRecSession
	activeMu      sync.Mutex
	activeCancels map[string]context.CancelFunc
}

// NewHandler creates a Lite Web UI handler rooted at specsDir and runStore.
func NewHandler(specsDir string, rs *runstore.Store, ev *events.Store) (*Handler, error) {
	if specsDir == "" {
		specsDir = "./specs"
	}
	absSpecs, err := filepath.Abs(specsDir)
	if err != nil {
		absSpecs = specsDir
	}
	if rs == nil {
		var err error
		rs, err = runstore.New("./data/runs")
		if err != nil {
			return nil, err
		}
	}
	if ev == nil {
		ev = events.NewStore()
	}

	h := &Handler{
		router:        chi.NewRouter(),
		specsDir:      absSpecs,
		runStore:      rs,
		events:        ev,
		recs:          recordings.NewStore(),
		visuals:       visual.NewStore(),
		recordings:    make(map[string]*activeRecSession),
		activeCancels: make(map[string]context.CancelFunc),
	}
	h.routes()
	return h, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.router.ServeHTTP(w, r)
}

func (h *Handler) routes() {
	subAssets, _ := fs.Sub(assetsFS, "assets")
	fileSrv := http.FileServer(http.FS(subAssets))

	h.router.Get("/", func(w http.ResponseWriter, r *http.Request) {
		data, err := assetsFS.ReadFile("assets/index.html")
		if err != nil {
			http.Error(w, "ui not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(data)
	})
	h.router.Handle("/assets/*", http.StripPrefix("/assets/", fileSrv))

	h.router.Route("/api/lite", func(r chi.Router) {
		r.Get("/doctor", h.handleDoctor)
		r.Get("/stream", h.handleGlobalStream)
		r.Get("/projects", h.handleProjects)
		r.Post("/projects", h.handleCreateProject)
		r.Get("/projects/{name}/cases", h.handleProjectCases)
		r.Post("/projects/{name}/cases", h.handleCreateProjectCase)
		r.Put("/projects/{name}/cases/{id}", h.handleUpdateProjectCase)
		r.Post("/projects/{name}/cases/{id}/duplicate", h.handleDuplicateProjectCase)
		r.Delete("/projects/{name}/cases/{id}", h.handleDeleteProjectCase)
		r.Get("/projects/{name}/suites", h.handleProjectSuites)
		r.Post("/projects/{name}/suites", h.handleCreateProjectSuite)
		r.Put("/projects/{name}/suites/{id}", h.handleUpdateProjectSuite)
		r.Delete("/projects/{name}/suites/{id}", h.handleDeleteProjectSuite)
		r.Get("/specs/file", h.handleGetSpecFile)
		r.Put("/specs/file", h.handleSaveSpecFile)
		r.Post("/specs/case", h.handleCreateCaseFile)
		r.Post("/auth/login", h.handleAuthLogin)
		r.Post("/run", h.handleRun)
		r.Post("/rerun/{id}", h.handleRerun)
		r.Post("/runs/{id}/cancel", h.handleCancelRun)
		r.Delete("/runs/{id}", h.handleDeleteRun)
		r.Get("/runs", h.handleListRuns)
		r.Get("/runs/{id}", h.handleGetRun)
		r.Get("/runs/{id}/events", h.handleGetRunEvents)
		r.Get("/runs/{id}/stream", h.handleStream)
		r.Get("/runs/{id}/report", h.handleReport)
		r.Get("/artifacts/{runId}/{filename}", h.handleArtifact)
		r.Post("/record/start", h.handleRecordStart)
		r.Post("/record/stop", h.handleRecordStop)
		r.Get("/record/status/{id}", h.handleRecordStatus)
	})
}

func (h *Handler) handleDoctor(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	rep := agent.CheckDoctor(ctx, "")
	writeJSON(w, http.StatusOK, rep)
}

func (h *Handler) handleGlobalStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, unsub := h.events.SubscribeAll()
	defer unsub()

	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			_, _ = fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		case evt, ok := <-ch:
			if !ok {
				return
			}
			b, _ := json.Marshal(evt)
			_, _ = fmt.Fprintf(w, "event: update\ndata: %s\n\n", b)
			flusher.Flush()
		}
	}
}

func (h *Handler) handleProjects(w http.ResponseWriter, _ *http.Request) {
	projects, err := spec.DiscoverProjects(h.specsDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, projects)
}

func (h *Handler) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name             string   `json:"name"`
		BaseURL          string   `json:"base_url"`
		AllowedHosts     []string `json:"allowed_hosts"`
		DenyHosts        []string `json:"deny_hosts"`
		LoadingSelectors []string `json:"loading_selectors"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	rawName := strings.TrimSpace(req.Name)
	if rawName == "" {
		writeErr(w, http.StatusBadRequest, "project name is required")
		return
	}
	slug := sanitizeSlug(rawName)
	if slug == "" {
		writeErr(w, http.StatusBadRequest, "invalid project name")
		return
	}

	projDir := filepath.Join(h.specsDir, slug)
	absProjDir, err := filepath.Abs(projDir)
	if err != nil || !strings.HasPrefix(absProjDir, h.specsDir+string(filepath.Separator)) {
		writeErr(w, http.StatusBadRequest, "invalid project directory")
		return
	}
	if _, err := os.Stat(filepath.Join(absProjDir, "project.yaml")); err == nil {
		writeErr(w, http.StatusConflict, fmt.Sprintf("project %q already exists", slug))
		return
	}

	if len(req.AllowedHosts) == 0 {
		req.AllowedHosts = []string{"localhost", "127.0.0.1"}
	}
	cfg := spec.DefaultProjectConfig(rawName, strings.TrimSpace(req.BaseURL))
	cfg.Safety = spec.SafetyConfig{
		AllowedHosts: cleanSlice(req.AllowedHosts),
		DenyHosts:    cleanSlice(req.DenyHosts),
	}
	cfg.Browser.LoadingSelectors = cleanSlice(req.LoadingSelectors)

	if err := os.MkdirAll(filepath.Join(absProjDir, "cases"), 0755); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	projBytes, err := yaml.Marshal(cfg)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.WriteFile(filepath.Join(absProjDir, "project.yaml"), projBytes, 0644); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Create starter smoke test case
	starter := spec.TestCaseSpec{
		ID:             slug + "_smoke",
		Name:           rawName + ": Initial Smoke Check",
		Module:         "smoke",
		Type:           "ui",
		Tags:           []string{"smoke"},
		ExpectedResult: "Home page loads cleanly with 0 passive guard violations.",
		Steps: []spec.Step{
			{Name: "Open home page", Action: "goto", URL: "/", Capture: true},
			{Name: "Verify body visible", Action: "assert_visible", Selector: "body"},
		},
	}
	if caseBytes, err := yaml.Marshal(&starter); err == nil {
		_ = os.WriteFile(filepath.Join(absProjDir, "cases", "01_smoke.yaml"), caseBytes, 0644)
	}

	loaded, err := spec.LoadProject(absProjDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, loaded)
}

func (h *Handler) handleProjectCases(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	proj, err := h.findProject(name)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	cases, err := spec.DiscoverCases(proj.Dir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cases)
}

func (h *Handler) writeSpecErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, spec.ErrCaseNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, spec.ErrCaseConflict):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeErr(w, http.StatusBadRequest, err.Error())
	}
}

func (h *Handler) handleCreateProjectCase(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	proj, err := h.findProject(name)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct {
		Filename string            `json:"filename"`
		Case     spec.TestCaseSpec `json:"case"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	path, err := spec.CreateCaseInProject(proj.Dir, req.Filename, &req.Case)
	if err != nil {
		h.writeSpecErr(w, err)
		return
	}
	req.Case.FilePath = path
	writeJSON(w, http.StatusCreated, req.Case)
}

func (h *Handler) handleUpdateProjectCase(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	caseID := chi.URLParam(r, "id")
	proj, err := h.findProject(name)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	var updated spec.TestCaseSpec
	if err := json.NewDecoder(r.Body).Decode(&updated); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	path, err := spec.SaveCaseToFile(proj.Dir, caseID, &updated)
	if err != nil {
		h.writeSpecErr(w, err)
		return
	}
	updated.FilePath = path
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleDuplicateProjectCase(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	caseID := chi.URLParam(r, "id")
	proj, err := h.findProject(name)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	cloned, err := spec.DuplicateCaseInProject(proj.Dir, caseID, req.ID, req.Name)
	if err != nil {
		h.writeSpecErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, cloned)
}

func (h *Handler) handleDeleteProjectCase(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	caseID := chi.URLParam(r, "id")
	proj, err := h.findProject(name)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	path, fileDeleted, err := spec.DeleteCaseInProject(proj.Dir, caseID)
	if err != nil {
		h.writeSpecErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":       "deleted",
		"id":           caseID,
		"path":         path,
		"file_deleted": fileDeleted,
	})
}

func (h *Handler) writeSuiteErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, spec.ErrSuiteNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, spec.ErrSuiteConflict):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeErr(w, http.StatusBadRequest, err.Error())
	}
}

func (h *Handler) handleProjectSuites(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	proj, err := h.findProject(name)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	suites, err := spec.DiscoverSuites(proj.Dir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, suites)
}

func (h *Handler) handleCreateProjectSuite(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	proj, err := h.findProject(name)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	var s spec.TestSuiteSpec
	if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	path, err := spec.CreateSuiteInProject(proj.Dir, &s)
	if err != nil {
		h.writeSuiteErr(w, err)
		return
	}
	s.FilePath = path
	writeJSON(w, http.StatusCreated, s)
}

func (h *Handler) handleUpdateProjectSuite(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	suiteID := chi.URLParam(r, "id")
	proj, err := h.findProject(name)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	var updated spec.TestSuiteSpec
	if err := json.NewDecoder(r.Body).Decode(&updated); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	path, err := spec.SaveSuiteToFile(proj.Dir, suiteID, &updated)
	if err != nil {
		h.writeSuiteErr(w, err)
		return
	}
	updated.FilePath = path
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleDeleteProjectSuite(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	suiteID := chi.URLParam(r, "id")
	proj, err := h.findProject(name)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	path, err := spec.DeleteSuiteInProject(proj.Dir, suiteID)
	if err != nil {
		h.writeSuiteErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "deleted",
		"id":     suiteID,
		"path":   path,
	})
}

func (h *Handler) handleGetSpecFile(w http.ResponseWriter, r *http.Request) {
	target, err := h.safeSpecPath(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	data, err := os.ReadFile(target)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"path":    target,
		"content": string(data),
	})
}

func (h *Handler) handleSaveSpecFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	target, err := h.safeSpecPath(req.Path)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var tmp any
	if err := yaml.Unmarshal([]byte(req.Content), &tmp); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid YAML: "+err.Error())
		return
	}
	if err := os.WriteFile(target, []byte(req.Content), 0644); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved", "path": target})
}

func (h *Handler) handleCreateCaseFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project  string `json:"project"`
		Filename string `json:"filename"`
		Content  string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	proj, err := h.findProject(req.Project)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	base := filepath.Base(strings.TrimSpace(req.Filename))
	if base == "" || base == "." || base == ".." || strings.ContainsAny(base, `/\`) {
		writeErr(w, http.StatusBadRequest, "invalid filename")
		return
	}
	if !strings.HasSuffix(base, ".yaml") && !strings.HasSuffix(base, ".yml") {
		base += ".yaml"
	}

	casesDir := filepath.Join(proj.Dir, "cases")
	_ = os.MkdirAll(casesDir, 0755)
	target, err := h.safeSpecPath(filepath.Join(casesDir, base))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	var parsed spec.TestCaseSpec
	if err := yaml.Unmarshal([]byte(req.Content), &parsed); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid YAML: "+err.Error())
		return
	}
	if strings.TrimSpace(parsed.ID) == "" && strings.TrimSpace(parsed.Name) == "" {
		writeErr(w, http.StatusBadRequest, "spec must define id or name")
		return
	}

	if err := os.WriteFile(target, []byte(req.Content), 0644); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"status": "created",
		"path":   target,
	})
}

func (h *Handler) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project string `json:"project"`
		Profile string `json:"profile"`
		All     bool   `json:"all"`
		Headed  bool   `json:"headed"`
		BaseURL string `json:"base_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	proj, err := h.findProject(req.Project)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if req.BaseURL != "" {
		proj.BaseURL = req.BaseURL
	}

	runner := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
		Headless:   !req.Headed,
		UATMode:    req.Headed,
		StrictMode: true,
	})

	if req.All || strings.EqualFold(strings.TrimSpace(req.Profile), "all") {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
		defer cancel()

		resMap := runner.RunAllAuthProfiles(ctx, proj)
		type profileResult struct {
			OK           bool   `json:"ok"`
			StorageState string `json:"storage_state,omitempty"`
			Error        string `json:"error,omitempty"`
		}
		out := make(map[string]profileResult, len(resMap))
		failed := 0
		for name, pErr := range resMap {
			if pErr != nil {
				failed++
				out[name] = profileResult{OK: false, Error: pErr.Error()}
			} else {
				out[name] = profileResult{OK: true, StorageState: proj.AuthProfiles[name].StorageState}
			}
		}
		status := "saved"
		code := http.StatusOK
		if failed > 0 {
			status = "partial_failure"
		}
		writeJSON(w, code, map[string]any{
			"status":  status,
			"total":   len(out),
			"failed":  failed,
			"results": out,
		})
		return
	}

	prof, ok := proj.AuthProfiles[req.Profile]
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Sprintf("auth_profile %q not found", req.Profile))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()

	if err := runner.RunAuthProfile(ctx, proj, req.Profile); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":        "saved",
		"profile":       req.Profile,
		"storage_state": prof.StorageState,
	})
}

type runRequest struct {
	Project        string   `json:"project"`
	SuiteID        string   `json:"suite_id,omitempty"`
	SuiteName      string   `json:"suite_name,omitempty"`
	CaseID         string   `json:"case_id,omitempty"`
	CaseIDs        []string `json:"case_ids,omitempty"`
	Module         string   `json:"module,omitempty"`
	Tag            string   `json:"tag,omitempty"`
	UATMode        bool     `json:"uat_mode,omitempty"`
	FailFast       bool     `json:"fail_fast,omitempty"`
	ScreenshotMode string   `json:"screenshot_mode,omitempty"`
	Video          bool     `json:"video,omitempty"`
	Trace          bool     `json:"trace,omitempty"`
	PauseOnFail    bool     `json:"pause_on_fail,omitempty"`
	BaseURL        string   `json:"base_url,omitempty"`
}

func selectCasesInOrder(allCases []*spec.TestCaseSpec, ids []string) []*spec.TestCaseSpec {
	byID := make(map[string]*spec.TestCaseSpec, len(allCases)*2)
	for _, c := range allCases {
		byID[c.ID] = c
		byID[strings.ToLower(c.ID)] = c
	}
	selected := make([]*spec.TestCaseSpec, 0, len(ids))
	for _, cid := range ids {
		trimmed := strings.TrimSpace(cid)
		if c, ok := byID[trimmed]; ok {
			selected = append(selected, c)
		} else if c, ok := byID[strings.ToLower(trimmed)]; ok {
			selected = append(selected, c)
		}
	}
	return selected
}

func (h *Handler) handleRun(w http.ResponseWriter, r *http.Request) {
	var req runRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	proj, err := h.findProject(req.Project)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if strings.TrimSpace(req.SuiteID) != "" {
		suites, err := spec.DiscoverSuites(proj.Dir)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		var found *spec.TestSuiteSpec
		for _, s := range suites {
			if strings.EqualFold(s.ID, strings.TrimSpace(req.SuiteID)) {
				found = s
				break
			}
		}
		if found == nil {
			writeErr(w, http.StatusNotFound, fmt.Sprintf("suite %q not found", req.SuiteID))
			return
		}
		req.SuiteID = found.ID
		if req.SuiteName == "" {
			req.SuiteName = found.Name
		}
		if len(req.CaseIDs) == 0 {
			req.CaseIDs = found.CaseIDs
		}
		if found.FailFast {
			req.FailFast = true
		}
	}
	allCases, err := spec.DiscoverCases(proj.Dir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	var selected []*spec.TestCaseSpec
	if len(req.CaseIDs) > 0 {
		selected = selectCasesInOrder(allCases, req.CaseIDs)
	} else {
		selected = spec.FilterCases(allCases, req.CaseID, req.Module, req.Tag, "")
	}
	if len(selected) == 0 {
		writeErr(w, http.StatusBadRequest, "no matching test cases found")
		return
	}

	rec := h.startAsyncRun(proj, selected, req)
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": rec.ID, "state": string(rec.State)})
}

func (h *Handler) handleRerun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	prev, err := h.runStore.Get(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "run not found")
		return
	}
	var req struct {
		FailedOnly     bool   `json:"failed_only"`
		UATMode        bool   `json:"uat_mode"`
		ScreenshotMode string `json:"screenshot_mode"`
		Video          bool   `json:"video"`
		PauseOnFail    bool   `json:"pause_on_fail"`
		BaseURL        string `json:"base_url"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	proj, err := h.findProject(prev.ProjectName)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	allCases, err := spec.DiscoverCases(proj.Dir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	ids := prev.CaseIDs
	if req.FailedOnly {
		ids = prev.FailedCaseIDs
	}
	if len(ids) == 0 {
		writeErr(w, http.StatusBadRequest, "no cases to rerun")
		return
	}

	runReq := runRequest{
		Project:        prev.ProjectName,
		SuiteID:        prev.SuiteID,
		SuiteName:      prev.SuiteName,
		CaseIDs:        ids,
		UATMode:        req.UATMode,
		ScreenshotMode: req.ScreenshotMode,
		Video:          req.Video,
		PauseOnFail:    req.PauseOnFail,
		BaseURL:        req.BaseURL,
	}
	if runReq.BaseURL == "" {
		runReq.BaseURL = prev.BaseURL
	}
	selected := selectCasesInOrder(allCases, ids)
	if len(selected) == 0 {
		writeErr(w, http.StatusBadRequest, "no matching cases found on disk")
		return
	}

	rec := h.startAsyncRun(proj, selected, runReq)
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": rec.ID, "state": string(rec.State)})
}

func (h *Handler) startAsyncRun(proj *spec.ProjectConfig, cases []*spec.TestCaseSpec, req runRequest) *runstore.RunRecord {
	runID := uuid.New().String()
	artDir, _ := h.runStore.ArtifactsDir(runID)
	caseIDs := make([]string, 0, len(cases))
	for _, c := range cases {
		caseIDs = append(caseIDs, c.ID)
	}
	mode := "headless"
	if req.UATMode {
		mode = "uat"
	}
	baseURL := proj.BaseURL
	if req.BaseURL != "" {
		baseURL = req.BaseURL
	}

	rec := &runstore.RunRecord{
		ID:           runID,
		ProjectName:  proj.Name,
		ProjectDir:   proj.Dir,
		BaseURL:      baseURL,
		SuiteID:      req.SuiteID,
		SuiteName:    req.SuiteName,
		Module:       req.Module,
		Tag:          req.Tag,
		CaseIDs:      caseIDs,
		Mode:         mode,
		UATMode:      req.UATMode,
		VideoEnabled: req.Video,
		State:        agent.StateRunning,
		ArtifactsDir: artDir,
		CreatedAt:    time.Now(),
	}
	_ = h.runStore.Save(rec)
	h.events.Emit(runID, events.RunStarted, "running", fmt.Sprintf("Started %d case(s) for %s", len(cases), proj.Name), map[string]string{"project": proj.Name})

	go h.executeRun(rec, proj, cases, req)
	return rec
}

func (h *Handler) executeRun(rec *runstore.RunRecord, proj *spec.ProjectConfig, cases []*spec.TestCaseSpec, req runRequest) {
	ctx, cancel := context.WithCancel(context.Background())
	h.activeMu.Lock()
	h.activeCancels[rec.ID] = cancel
	h.activeMu.Unlock()
	defer func() {
		h.activeMu.Lock()
		delete(h.activeCancels, rec.ID)
		h.activeMu.Unlock()
		cancel()
	}()

	execCtx := execution.NewContext(h.events, h.recs, h.visuals)

	type caseChunk struct {
		isAPI bool
		cases []*spec.TestCaseSpec
	}
	var chunks []caseChunk
	for _, c := range cases {
		isAPI := strings.EqualFold(c.Type, "api")
		if len(chunks) == 0 || chunks[len(chunks)-1].isAPI != isAPI {
			chunks = append(chunks, caseChunk{isAPI: isAPI, cases: []*spec.TestCaseSpec{c}})
		} else {
			chunks[len(chunks)-1].cases = append(chunks[len(chunks)-1].cases, c)
		}
	}

	combined := &agent.RunResult{Failures: []agent.Failure{}}
	var execErr error

	screenshotMode := strings.TrimSpace(req.ScreenshotMode)
	if screenshotMode == "" {
		screenshotMode = "evidence"
	}

	for _, ch := range chunks {
		if execErr != nil || ctx.Err() != nil {
			break
		}
		if req.FailFast && (combined.Failed > 0 || len(combined.GuardViolations) > 0) {
			break
		}
		if !ch.isAPI {
			pwRunner := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
				Headless:        !req.UATMode,
				UATMode:         req.UATMode,
				ScreenshotMode:  screenshotMode,
				LiveStream:      true,
				RecordVideo:     req.Video,
				RecordTrace:     req.Trace,
				PauseOnFail:     req.PauseOnFail,
				FailFast:        req.FailFast,
				ArtifactsDir:    rec.ArtifactsDir,
				BaseURLOverride: req.BaseURL,
				StrictMode:      true,
			})
			pwRunner.SetExecContext(execCtx, rec.ID)
			res, err := pwRunner.RunSpecSuite(ctx, proj, ch.cases)
			if err != nil {
				execErr = err
			} else {
				mergeRunResult(combined, res)
			}
		} else {
			apiRunner := agent.NewNativeAPIRunner(agent.APIOptions{
				BaseURLOverride: req.BaseURL,
				FailFast:        req.FailFast,
				OnStepEvent: func(evt agent.StepEvent) {
					h.events.Emit(rec.ID, events.StepCompleted, "running", fmt.Sprintf("[%s] %s (%s)", evt.CaseName, evt.StepName, evt.Status), map[string]string{
						"status": evt.Status,
						"index":  fmt.Sprintf("%d", evt.StepIndex),
						"total":  fmt.Sprintf("%d", evt.TotalSteps),
					})
				},
			})
			res, err := apiRunner.RunSpecSuite(ctx, proj, ch.cases)
			if err != nil {
				execErr = err
			} else {
				mergeRunResult(combined, res)
			}
		}
	}

	now := time.Now()
	rec.FinishedAt = &now
	if combined.DurationMs <= 0 && !rec.CreatedAt.IsZero() {
		if d := now.Sub(rec.CreatedAt).Milliseconds(); d > 0 {
			combined.DurationMs = d
		}
	}
	rec.Result = combined

	if ctx.Err() == context.Canceled {
		rec.State = agent.StateFailed
		rec.Error = "Cancelled by user"
	} else if execErr != nil {
		rec.State = agent.StateFailed
		rec.Error = execErr.Error()
	} else if combined.Failed > 0 || len(combined.GuardViolations) > 0 {
		rec.State = agent.StateFailed
	} else {
		rec.State = agent.StateDone
	}

	if rd, err := h.runStore.RunDir(rec.ID); err == nil {
		repPath := filepath.Join(rd, "report.html")
		testRun := &agent.TestRun{
			ID:          rec.ID,
			ProjectPath: rec.BaseURL,
			Mode:        rec.Mode,
			State:       rec.State,
			RunResult:   rec.Result,
			Error:       rec.Error,
		}
		if f, err := os.Create(repPath); err == nil {
			_ = report.GenerateUATReport(f, testRun, report.UATReportMeta{
				ProjectName: proj.Name,
				SuiteName:   rec.SuiteName,
				Mode:        rec.Mode,
			})
			_ = f.Close()
			rec.ReportPath = repPath
			rec.Result.ReportPath = repPath
		}
	}
	_ = h.runStore.Save(rec)

	if rec.State == agent.StateDone {
		h.events.Emit(rec.ID, events.RunCompleted, "done", fmt.Sprintf("Completed: %d/%d passed", combined.Passed, combined.Total), nil)
	} else {
		msg := rec.Error
		if msg == "" {
			msg = fmt.Sprintf("Failed: %d/%d failed", combined.Failed, combined.Total)
		}
		h.events.Emit(rec.ID, events.RunFailed, "failed", msg, nil)
	}
}

func mergeRunResult(dst, src *agent.RunResult) {
	if src == nil {
		return
	}
	dst.Passed += src.Passed
	dst.Failed += src.Failed
	dst.Total += src.Total
	dst.DurationMs += src.DurationMs
	dst.Failures = append(dst.Failures, src.Failures...)
	dst.Cases = append(dst.Cases, src.Cases...)
	dst.GuardViolations = append(dst.GuardViolations, src.GuardViolations...)
	dst.APILogs = append(dst.APILogs, src.APILogs...)
	dst.Screenshots = append(dst.Screenshots, src.Screenshots...)
	if dst.VideoPath == "" {
		dst.VideoPath = src.VideoPath
	}
	if dst.TracePath == "" {
		dst.TracePath = src.TracePath
	}
}

func (h *Handler) handleListRuns(w http.ResponseWriter, r *http.Request) {
	proj := r.URL.Query().Get("project")
	runs, err := h.runStore.List(proj, 100)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, runs)
}

func (h *Handler) handleGetRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rec, err := h.runStore.Get(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "run not found")
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (h *Handler) handleGetRunEvents(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	evts := h.events.GetEvents(id)
	if evts == nil {
		evts = []events.Event{}
	}
	writeJSON(w, http.StatusOK, evts)
}

func (h *Handler) handleStream(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, unsub := h.events.Subscribe(id)
	defer unsub()

	for _, evt := range h.events.GetEvents(id) {
		b, _ := json.Marshal(evt)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		flusher.Flush()
		if evt.Type == events.RunCompleted || evt.Type == events.RunFailed {
			return
		}
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case evt, ok := <-ch:
			if !ok {
				return
			}
			b, _ := json.Marshal(evt)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
			if evt.Type == events.RunCompleted || evt.Type == events.RunFailed {
				return
			}
		}
	}
}

func (h *Handler) handleReport(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rec, err := h.runStore.Get(id)
	if err != nil || rec.ReportPath == "" {
		writeErr(w, http.StatusNotFound, "report not found")
		return
	}
	http.ServeFile(w, r, rec.ReportPath)
}

func (h *Handler) handleArtifact(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "runId")
	filename := chi.URLParam(r, "filename")
	p, err := h.runStore.ResolveArtifactPath(runID, filename)
	if err != nil {
		writeErr(w, http.StatusNotFound, "artifact not found")
		return
	}
	if filename == "_live.jpg" {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	}
	http.ServeFile(w, r, p)
}

func (h *Handler) handleCancelRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	h.activeMu.Lock()
	cancel, ok := h.activeCancels[id]
	h.activeMu.Unlock()
	if ok && cancel != nil {
		cancel()
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "cancelling",
			"run_id": id,
		})
		return
	}
	if _, err := h.runStore.Get(id); err != nil {
		writeErr(w, http.StatusNotFound, "run not found")
		return
	}
	writeErr(w, http.StatusConflict, "run is not currently active")
}

func (h *Handler) handleDeleteRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	h.activeMu.Lock()
	_, active := h.activeCancels[id]
	h.activeMu.Unlock()
	if active {
		writeErr(w, http.StatusConflict, "run is currently active; stop it before deleting")
		return
	}
	if err := h.runStore.Delete(id); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeErr(w, http.StatusNotFound, "run not found")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "deleted",
		"id":     id,
	})
}

func (h *Handler) handleRecordStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project         string `json:"project"`
		URL             string `json:"url"`
		CaseID          string `json:"case_id"`
		CaseName        string `json:"case_name"`
		Module          string `json:"module"`
		OutFile         string `json:"out_file"`
		AuthProfile     string `json:"auth_profile"`
		InsertOnly      bool   `json:"insert_only"`
		SkipInitialGoto bool   `json:"skip_initial_goto"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	proj, err := h.findProject(req.Project)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	targetURL := strings.TrimSpace(req.URL)
	if targetURL == "" {
		targetURL = proj.BaseURL
	} else if !strings.HasPrefix(targetURL, "http://") && !strings.HasPrefix(targetURL, "https://") && proj.BaseURL != "" {
		targetURL = strings.TrimRight(proj.BaseURL, "/") + "/" + strings.TrimLeft(targetURL, "/")
	}

	var storageState string
	if profName := strings.TrimSpace(req.AuthProfile); profName != "" && proj.AuthProfiles != nil {
		if prof, ok := proj.AuthProfiles[profName]; ok && strings.TrimSpace(prof.StorageState) != "" {
			if info, statErr := os.Stat(prof.StorageState); statErr == nil && !info.IsDir() {
				storageState = prof.StorageState
			}
		}
	}

	caseName := strings.TrimSpace(req.CaseName)
	caseID := strings.TrimSpace(req.CaseID)
	if caseID == "" && caseName != "" {
		caseID = sanitizeSlug(caseName)
		caseID = strings.ReplaceAll(caseID, "-", "_")
	}
	if caseID == "" {
		caseID = "recorded_uat_flow"
	}
	if caseName == "" {
		caseName = caseID
	}

	var outPath string
	if !req.InsertOnly {
		rawOut := strings.TrimSpace(req.OutFile)
		if rawOut == "" {
			rawOut = caseID + ".yaml"
		}
		outFile := filepath.Base(rawOut)
		if outFile == "" || outFile == "." {
			outFile = caseID + ".yaml"
		}
		if !strings.HasSuffix(outFile, ".yaml") && !strings.HasSuffix(outFile, ".yml") {
			outFile += ".yaml"
		}
		casesDir := filepath.Join(proj.Dir, "cases")
		_ = os.MkdirAll(casesDir, 0755)
		outPath = filepath.Join(casesDir, outFile)
	}

	sess, err := agent.StartRecorder(context.Background(), agent.RecordOptions{
		TargetURL:       targetURL,
		CaseID:          caseID,
		CaseName:        caseName,
		Module:          req.Module,
		StorageState:    storageState,
		BaseURL:         proj.BaseURL,
		SkipInitialGoto: req.SkipInitialGoto || req.InsertOnly,
		Safety:          proj.Safety,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	sid := uuid.New().String()
	h.recMu.Lock()
	h.recordings[sid] = &activeRecSession{
		session:     sess,
		outPath:     outPath,
		caseID:      caseID,
		caseName:    caseName,
		module:      req.Module,
		authProfile: strings.TrimSpace(req.AuthProfile),
		insertOnly:  req.InsertOnly,
	}
	h.recMu.Unlock()

	writeJSON(w, http.StatusOK, map[string]string{"session_id": sid, "out_path": outPath, "case_id": caseID})
}

func (h *Handler) handleRecordStop(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	h.recMu.Lock()
	recSess, ok := h.recordings[req.SessionID]
	if ok {
		delete(h.recordings, req.SessionID)
	}
	h.recMu.Unlock()
	if !ok {
		writeErr(w, http.StatusNotFound, "recording session not found")
		return
	}

	steps, err := recSess.session.Stop()
	if err != nil && len(steps) == 0 {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if recSess.insertOnly {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "captured",
			"steps":  steps,
			"count":  len(steps),
		})
		return
	}
	yamlBytes, err := agent.BuildRecordedCaseYAMLWithAuth(recSess.caseID, recSess.caseName, recSess.module, recSess.authProfile, steps)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.WriteFile(recSess.outPath, yamlBytes, 0644); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "saved",
		"path":    recSess.outPath,
		"case_id": recSess.caseID,
		"steps":   len(steps),
	})
}

func (h *Handler) handleRecordStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	h.recMu.Lock()
	recSess, ok := h.recordings[id]
	h.recMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"active": false,
			"steps":  []spec.Step{},
			"count":  0,
		})
		return
	}
	active := true
	select {
	case <-recSess.session.Done():
		active = false
	default:
	}
	steps := recSess.session.Steps()
	writeJSON(w, http.StatusOK, map[string]any{
		"active":   active,
		"steps":    steps,
		"count":    len(steps),
		"out_path": recSess.outPath,
	})
}

func (h *Handler) findProject(name string) (*spec.ProjectConfig, error) {
	projects, err := spec.DiscoverProjects(h.specsDir)
	if err != nil {
		return nil, err
	}
	for _, p := range projects {
		if strings.EqualFold(p.Name, name) || filepath.Base(p.Dir) == name {
			return p, nil
		}
	}
	return nil, fmt.Errorf("project %q not found", name)
}

func (h *Handler) safeSpecPath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("empty spec path")
	}
	var candidate string
	if filepath.IsAbs(trimmed) {
		candidate = filepath.Clean(trimmed)
	} else {
		candidate = filepath.Join(h.specsDir, trimmed)
	}
	absTarget, err := filepath.Abs(candidate)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(absTarget, h.specsDir+string(filepath.Separator)) {
		return "", fmt.Errorf("path must be inside specs directory")
	}
	return absTarget, nil
}

func sanitizeSlug(s string) string {
	low := strings.ToLower(strings.TrimSpace(s))
	slug := nonSlugRe.ReplaceAllString(low, "-")
	return strings.Trim(slug, "-_")
}

func cleanSlice(in []string) []string {
	var out []string
	for _, s := range in {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
