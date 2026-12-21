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
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/auth"
	"github.com/go-go-golems/gotest-agent/internal/compare"
	"github.com/go-go-golems/gotest-agent/internal/events"
	"github.com/go-go-golems/gotest-agent/internal/execution"
	"github.com/go-go-golems/gotest-agent/internal/junit"
	"github.com/go-go-golems/gotest-agent/internal/recordings"
	"github.com/go-go-golems/gotest-agent/internal/report"
	"github.com/go-go-golems/gotest-agent/internal/runstore"
	"github.com/go-go-golems/gotest-agent/internal/spec"
	"github.com/go-go-golems/gotest-agent/internal/visual"
	"github.com/go-go-golems/gotest-agent/internal/workspace"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

//go:embed assets/*
var assetsFS embed.FS

var nonSlugRe = regexp.MustCompile(`[^a-z0-9_-]+`)

type activeRecSession struct {
	session         *agent.RecorderSession
	userID          string
	projectDir      string
	outPath         string
	caseID          string
	caseName        string
	module          string
	authProfile     string
	insertOnly      bool
	recordPasswords bool
}

// Options configures security, authentication, and execution guardrails for the Lite Web UI handler.
type Options struct {
	APIKey              string
	JWTAuth             *auth.Auth
	UserStore           *auth.UserStore
	KeyStore            *auth.KeyStore
	MultiUser           bool
	Workspace           workspace.Store
	ProjectsDir         string
	AdminEmail          string
	AdminPassword       string
	AdminPasswordHash   string
	ChromePath          string
	LockChromePath      bool
	SandboxFiles        bool
	DisableRecorder     bool
	ForceHeadless       bool
	ReadOnly            bool
	DisableLogCheck     bool
	DisableVideo        bool
	GlobalDenyHosts     []string
	GlobalAllowedHosts  []string
	LogCheckAllowedDirs []string
	MaxConcurrentRuns   int
	MaxRunsPerProject   int
	MaxArtifactsMB      int
	RunRetentionDays    int
	MaxQueuedRuns       int
	RunTimeout          time.Duration
}

// Handler serves the embedded QA Studio SPA and Lite API endpoints.
type Handler struct {
	router   *chi.Mux
	specsDir string
	runStore *runstore.Store
	events   *events.Store
	recs     *recordings.Store
	visuals  *visual.Store
	opts     Options

	multiUser         bool
	wsStore           workspace.Store
	projectsDir       string
	authEnabled       bool
	jwtAuth           *auth.Auth
	userStore         *auth.UserStore
	keyStore          *auth.KeyStore
	loginLimiter      *auth.RateLimiter
	queueMu           sync.Mutex
	activeRuns        int
	maxConcurrent     int
	maxQueued         int
	maxRunsPerProject int
	maxArtifactsBytes int64
	runRetention      time.Duration
	stopCleanup       context.CancelFunc
	pendingRuns       []*queuedRun
	runTimeout        time.Duration

	runProjMu     sync.RWMutex
	runProjects   map[string]string
	recMu         sync.Mutex
	recordings    map[string]*activeRecSession
	activeMu      sync.Mutex
	activeCancels map[string]context.CancelFunc
}

// NewHandler creates a Lite Web UI handler rooted at specsDir and runStore with safe sandbox defaults.
func NewHandler(specsDir string, rs *runstore.Store, ev *events.Store) (*Handler, error) {
	return NewHandlerWithOptions(specsDir, rs, ev, Options{
		LockChromePath: true,
		SandboxFiles:   true,
	})
}

// NewHandlerWithOptions creates a Lite Web UI handler with explicit auth and security policy options.
func NewHandlerWithOptions(specsDir string, rs *runstore.Store, ev *events.Store, opts Options) (*Handler, error) {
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

	if opts.MaxConcurrentRuns <= 0 {
		opts.MaxConcurrentRuns = 2
	}
	maxQueued := opts.MaxQueuedRuns
	if maxQueued == 0 {
		maxQueued = 10
	} else if maxQueued < 0 {
		maxQueued = 0
	}
	maxRunsPerProject := opts.MaxRunsPerProject
	if maxRunsPerProject <= 0 {
		maxRunsPerProject = 50
	}
	var maxArtifactsBytes int64
	if opts.MaxArtifactsMB > 0 {
		maxArtifactsBytes = int64(opts.MaxArtifactsMB) * 1024 * 1024
	}
	var runRetention time.Duration
	if opts.RunRetentionDays > 0 {
		runRetention = time.Duration(opts.RunRetentionDays) * 24 * time.Hour
	}
	if opts.RunTimeout <= 0 {
		opts.RunTimeout = 10 * time.Minute
	}

	var projectsDir string
	if opts.MultiUser {
		if opts.Workspace == nil {
			return nil, errors.New("workspace store is required in multi-user mode")
		}
		rawPDir := strings.TrimSpace(opts.ProjectsDir)
		if rawPDir == "" {
			rawPDir = "./data/projects"
		}
		absPDir, pErr := filepath.Abs(rawPDir)
		if pErr != nil {
			return nil, pErr
		}
		if mErr := os.MkdirAll(absPDir, 0755); mErr != nil {
			return nil, mErr
		}
		projectsDir = absPDir
	}

	userStore := opts.UserStore
	if userStore == nil && (opts.MultiUser || strings.TrimSpace(opts.AdminPassword) != "" || strings.TrimSpace(opts.AdminPasswordHash) != "") {
		userStore = auth.NewUserStore()
	}
	if userStore != nil {
		email := strings.TrimSpace(opts.AdminEmail)
		if email == "" {
			email = "admin@gotest.local"
		}
		if strings.TrimSpace(opts.AdminPasswordHash) != "" {
			userStore.SeedDefaultAdminHash(email, opts.AdminPasswordHash, "Administrator")
		} else if strings.TrimSpace(opts.AdminPassword) != "" {
			userStore.SeedDefaultAdmin(email, opts.AdminPassword, "Administrator")
		}
	}

	keyStore := opts.KeyStore
	if opts.MultiUser && keyStore == nil {
		keyStore = auth.NewKeyStore()
	}

	authEnabled := opts.MultiUser ||
		strings.TrimSpace(opts.APIKey) != "" ||
		strings.TrimSpace(opts.AdminPassword) != "" ||
		strings.TrimSpace(opts.AdminPasswordHash) != "" ||
		(userStore != nil && userStore.Count() > 0)

	jwtAuth := opts.JWTAuth
	if authEnabled && jwtAuth == nil {
		jwtAuth = auth.New(auth.GenerateJWTSecret())
	}

	h := &Handler{
		router:            chi.NewRouter(),
		specsDir:          absSpecs,
		runStore:          rs,
		events:            ev,
		recs:              recordings.NewStore(),
		visuals:           visual.NewStore(),
		opts:              opts,
		multiUser:         opts.MultiUser,
		wsStore:           opts.Workspace,
		projectsDir:       projectsDir,
		authEnabled:       authEnabled,
		jwtAuth:           jwtAuth,
		userStore:         userStore,
		keyStore:          keyStore,
		loginLimiter:      auth.NewRateLimiter(10, time.Minute),
		maxConcurrent:     opts.MaxConcurrentRuns,
		maxQueued:         maxQueued,
		maxRunsPerProject: maxRunsPerProject,
		maxArtifactsBytes: maxArtifactsBytes,
		runRetention:      runRetention,
		runTimeout:        opts.RunTimeout,
		runProjects:       make(map[string]string),
		recordings:        make(map[string]*activeRecSession),
		activeCancels:     make(map[string]context.CancelFunc),
	}
	if h.maxArtifactsBytes > 0 || h.runRetention > 0 {
		h.enforceDiskRetention()
		cleanupCtx, cancel := context.WithCancel(context.Background())
		h.stopCleanup = cancel
		go func() {
			ticker := time.NewTicker(time.Hour)
			defer ticker.Stop()
			for {
				select {
				case <-cleanupCtx.Done():
					return
				case <-ticker.C:
					h.enforceDiskRetention()
				}
			}
		}()
	}
	h.routes()
	return h, nil
}

func (h *Handler) enforceDiskRetention() {
	if h.runStore == nil || (h.maxArtifactsBytes <= 0 && h.runRetention <= 0) {
		return
	}
	_, _, _ = h.runStore.EnforceRetention(h.runRetention, h.maxArtifactsBytes)
}

// Shutdown cancels active test runs and closes open recorder sessions cleanly.
func (h *Handler) Shutdown() {
	if h.stopCleanup != nil {
		h.stopCleanup()
	}
	h.drainQueueOnShutdown()
	h.activeMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(h.activeCancels))
	for _, c := range h.activeCancels {
		if c != nil {
			cancels = append(cancels, c)
		}
	}
	h.activeMu.Unlock()
	for _, c := range cancels {
		c()
	}

	h.recMu.Lock()
	recs := make([]*activeRecSession, 0, len(h.recordings))
	for k, r := range h.recordings {
		recs = append(recs, r)
		delete(h.recordings, k)
	}
	h.recMu.Unlock()
	for _, r := range recs {
		if r != nil && r.session != nil {
			_, _ = r.session.Stop()
		}
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.router.ServeHTTP(w, r)
}

func (h *Handler) routes() {
	subAssets, _ := fs.Sub(assetsFS, "assets")
	fileSrv := http.FileServer(http.FS(subAssets))

	h.router.Use(securityHeadersMiddleware)
	h.router.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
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
		r.Use(bodyLimitMiddleware(2 << 20))

		// Public session discovery, login, and logout endpoints
		r.Get("/session", h.handleSessionStatus)
		r.With(h.loginRateLimitMiddleware).Post("/session/login", h.handleSessionLogin)
		r.Post("/session/logout", h.handleSessionLogout)

		// Protected API endpoints
		r.Group(func(pr chi.Router) {
			pr.Use(h.authMiddleware)

			pr.Get("/doctor", h.handleDoctor)
			pr.Get("/stream", h.handleGlobalStream)
			pr.Get("/projects", h.handleProjects)
			pr.With(h.requireWritable).Post("/projects", h.handleCreateProject)
			pr.With(h.requireMultiUser, h.requireWritable).Delete("/projects/{name}", h.handleDeleteProject)
			pr.With(h.requireMultiUser).Get("/projects/{name}/members", h.handleProjectMembers)
			pr.With(h.requireMultiUser, h.requireWritable).Post("/projects/{name}/members", h.handleUpsertProjectMember)
			pr.With(h.requireMultiUser, h.requireWritable).Delete("/projects/{name}/members/{userId}", h.handleRemoveProjectMember)
			pr.With(h.requireMultiUser, h.requireWritable).Post("/projects/{name}/transfer", h.handleTransferProjectOwnership)
			pr.Get("/projects/{name}/secrets", h.handleListProjectSecrets)
			pr.With(h.requireWritable).Put("/projects/{name}/secrets", h.handleSetProjectSecret)
			pr.With(h.requireWritable).Delete("/projects/{name}/secrets/{key}", h.handleDeleteProjectSecret)
			pr.With(h.requireWritable).Post("/projects/{name}/import", h.handleImportProjectYAML)
			pr.Get("/projects/{name}/export", h.handleExportProjectYAML)
			pr.With(h.requireMultiUser).Get("/users/search", h.handleSearchUsers)
			pr.Get("/account", h.handleGetAccount)
			pr.Post("/account/password", h.handleChangeMyPassword)
			pr.Get("/account/keys", h.handleListMyKeys)
			pr.Post("/account/keys", h.handleCreateMyKey)
			pr.Delete("/account/keys/{id}", h.handleDeleteMyKey)
			pr.Route("/admin", func(ar chi.Router) {
				ar.Use(h.requireSystemAdmin)
				ar.Get("/users", h.handleAdminListUsers)
				ar.Post("/users", h.handleAdminCreateUser)
				ar.Patch("/users/{id}", h.handleAdminUpdateUser)
				ar.Post("/users/{id}/reset-password", h.handleAdminResetPassword)
				ar.Delete("/users/{id}", h.handleAdminDeleteUser)
				ar.Get("/blocked-hosts", h.handleAdminListBlockedHosts)
				ar.Post("/blocked-hosts", h.handleAdminAddBlockedHost)
				ar.Delete("/blocked-hosts", h.handleAdminRemoveBlockedHost)
			})
			pr.Get("/projects/{name}/cases", h.handleProjectCases)
			pr.With(h.requireWritable).Post("/projects/{name}/cases", h.handleCreateProjectCase)
			pr.With(h.requireWritable).Put("/projects/{name}/cases/{id}", h.handleUpdateProjectCase)
			pr.With(h.requireWritable).Post("/projects/{name}/cases/{id}/duplicate", h.handleDuplicateProjectCase)
			pr.With(h.requireWritable).Delete("/projects/{name}/cases/{id}", h.handleDeleteProjectCase)
			pr.Get("/projects/{name}/suites", h.handleProjectSuites)
			pr.With(h.requireWritable).Post("/projects/{name}/suites", h.handleCreateProjectSuite)
			pr.With(h.requireWritable).Put("/projects/{name}/suites/{id}", h.handleUpdateProjectSuite)
			pr.With(h.requireWritable).Delete("/projects/{name}/suites/{id}", h.handleDeleteProjectSuite)
			pr.Get("/specs/file", h.handleGetSpecFile)
			pr.With(h.requireWritable).Put("/specs/file", h.handleSaveSpecFile)
			pr.With(h.requireWritable).Post("/specs/case", h.handleCreateCaseFile)
			pr.Post("/auth/login", h.handleAuthLogin)
			pr.Post("/run", h.handleRun)
			pr.Post("/rerun/{id}", h.handleRerun)
			pr.Post("/runs/{id}/cancel", h.handleCancelRun)
			pr.With(h.requireWritable).Delete("/runs/{id}", h.handleDeleteRun)
			pr.Get("/runs", h.handleListRuns)
			pr.Get("/runs/compare", h.handleCompareRuns)
			pr.Get("/runs/{id}", h.handleGetRun)
			pr.Get("/runs/{id}/events", h.handleGetRunEvents)
			pr.Get("/runs/{id}/stream", h.handleStream)
			pr.Get("/runs/{id}/report", h.handleReport)
			pr.Get("/runs/{id}/junit", h.handleRunJUnit)
			pr.Get("/artifacts/{runId}/{filename}", h.handleArtifact)
			pr.With(h.requireRecorderEnabled, h.requireWritable).Post("/record/start", h.handleRecordStart)
			pr.With(h.requireRecorderEnabled, h.requireWritable).Post("/record/stop", h.handleRecordStop)
			pr.With(h.requireRecorderEnabled).Get("/record/status/{id}", h.handleRecordStatus)
		})
	})
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func bodyLimitMiddleware(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (h *Handler) requireWritable(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.opts.ReadOnly {
			writeErr(w, http.StatusForbidden, "server is running in read-only mode (GOTEST_READONLY=true)")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) requireRecorderEnabled(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.opts.DisableRecorder {
			writeErr(w, http.StatusForbidden, "interactive browser recorder is disabled on server (GOTEST_DISABLE_RECORDER=true)")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) loginRateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.loginLimiter.Allow(auth.ClientIP(r)) {
			w.Header().Set("Retry-After", "60")
			writeErr(w, http.StatusTooManyRequests, "too many login attempts; please wait 60s")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) authenticateRequest(r *http.Request) (claims *auth.Claims, viaCookie bool, ok bool) {
	if !h.authEnabled {
		return nil, false, true
	}
	validateJWTClaims := func(raw string) (*auth.Claims, bool) {
		if h.jwtAuth == nil {
			return nil, false
		}
		cl, err := h.jwtAuth.ValidateToken(raw)
		if err != nil {
			return nil, false
		}
		if h.userStore != nil && cl.UserID != "" && cl.UserID != "api-key" && cl.UserID != "dashboard" {
			u, exists := h.userStore.Get(cl.UserID)
			if !exists || !u.IsActive {
				return nil, false
			}
			clTV := cl.TokenVersion
			if clTV <= 0 {
				clTV = 1
			}
			uTV := u.TokenVersion
			if uTV <= 0 {
				uTV = 1
			}
			if clTV != uTV {
				return nil, false
			}
			cl.Role = string(u.Role)
			cl.Email = u.Email
			cl.MustChangePassword = u.MustChangePassword
		}
		return cl, true
	}

	if c, err := r.Cookie(auth.CookieName); err == nil && c.Value != "" {
		if cl, valid := validateJWTClaims(c.Value); valid {
			return cl, true, true
		}
	}
	if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
		tok := strings.TrimPrefix(authHeader, "Bearer ")
		if cl, valid := validateJWTClaims(tok); valid {
			return cl, false, true
		}
	}
	if key := r.Header.Get("X-Api-Key"); key != "" {
		if auth.ConstantTimeEqual(key, h.opts.APIKey) {
			return &auth.Claims{UserID: "api-key", Email: "api-key", Role: string(auth.RoleAdmin)}, false, true
		}
		if h.keyStore != nil {
			if entry, valid := h.keyStore.ValidateFull(key); valid {
				if entry.OwnerUserID != "" && h.userStore != nil {
					u, exists := h.userStore.Get(entry.OwnerUserID)
					if !exists || !u.IsActive {
						return nil, false, false
					}
					return &auth.Claims{
						UserID:             u.ID,
						Email:              u.Email,
						Role:               string(u.Role),
						MustChangePassword: u.MustChangePassword,
					}, false, true
				}
				return &auth.Claims{UserID: entry.ID, Email: entry.Label, Role: string(entry.Role)}, false, true
			}
		}
	}
	return nil, false, false
}

func (h *Handler) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.authEnabled {
			next.ServeHTTP(w, r)
			return
		}
		claims, viaCookie, ok := h.authenticateRequest(r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if viaCookie && isUnsafeHTTPMethod(r.Method) {
			if sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); sfs != "" && sfs != "same-origin" && sfs != "none" {
				writeErr(w, http.StatusForbidden, "cross-site state-changing request blocked")
				return
			}
			if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || !strings.EqualFold(u.Host, r.Host) {
					writeErr(w, http.StatusForbidden, "cross-origin state-changing request blocked")
					return
				}
			}
		}
		if h.multiUser && claims != nil && claims.MustChangePassword {
			p := strings.TrimSuffix(r.URL.Path, "/")
			allowed := (r.Method == http.MethodGet && p == "/api/lite/account") ||
				(r.Method == http.MethodPost && p == "/api/lite/account/password")
			if !allowed {
				writeErr(w, http.StatusForbidden, "password_change_required")
				return
			}
		}
		if claims != nil {
			r = r.WithContext(auth.WithClaims(r.Context(), claims))
		}
		next.ServeHTTP(w, r)
	})
}

func isUnsafeHTTPMethod(method string) bool {
	switch strings.ToUpper(method) {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func (h *Handler) handleSessionStatus(w http.ResponseWriter, r *http.Request) {
	claims, _, authenticated := h.authenticateRequest(r)
	var userPayload any
	if h.authEnabled && authenticated && claims != nil {
		name := ""
		if h.userStore != nil && claims.UserID != "" && claims.UserID != "api-key" && claims.UserID != "dashboard" {
			if u, ok := h.userStore.Get(claims.UserID); ok {
				name = u.Name
			}
		}
		userPayload = map[string]any{
			"id":                   claims.UserID,
			"email":                claims.Email,
			"name":                 name,
			"role":                 claims.Role,
			"must_change_password": claims.MustChangePassword,
		}
	}
	emailEnabled := h.userStore != nil && h.userStore.Count() > 0
	apiKeyEnabled := strings.TrimSpace(h.opts.APIKey) != "" || (h.keyStore != nil && h.keyStore.Count() > 0)
	writeJSON(w, http.StatusOK, map[string]any{
		"auth_enabled":  h.authEnabled,
		"authenticated": authenticated,
		"user":          userPayload,
		"capabilities": map[string]any{
			"recorder_enabled": !h.opts.DisableRecorder,
			"read_only":        h.opts.ReadOnly,
			"force_headless":     h.opts.ForceHeadless,
			"video_enabled":      !h.opts.DisableVideo,
			"max_artifacts_mb":   h.opts.MaxArtifactsMB,
			"run_retention_days": h.opts.RunRetentionDays,
			"email_login":        emailEnabled,
			"api_key_login":      apiKeyEnabled,
			"multi_user":         h.multiUser,
			"queue_capacity":     h.maxQueued,
		},
	})
}

func (h *Handler) handleSessionLogin(w http.ResponseWriter, r *http.Request) {
	if !h.authEnabled {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":       "ok",
			"auth_enabled": false,
		})
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		APIKey   string `json:"api_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	userID := "api-key"
	email := "api-key"
	role := string(auth.RoleAdmin)
	tokenVersion := 1
	mustChangePassword := false

	switch {
	case strings.TrimSpace(req.Email) != "" && req.Password != "":
		if h.userStore == nil {
			writeErr(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		user, err := h.userStore.Authenticate(req.Email, req.Password)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "invalid email or password")
			return
		}
		userID = user.ID
		email = user.Email
		role = string(user.Role)
		tokenVersion = user.TokenVersion
		mustChangePassword = user.MustChangePassword
	case req.APIKey != "":
		matched := false
		if h.keyStore != nil {
			if entry, ok := h.keyStore.ValidateFull(req.APIKey); ok {
				if entry.OwnerUserID != "" && h.userStore != nil {
					u, exists := h.userStore.Get(entry.OwnerUserID)
					if !exists || !u.IsActive {
						writeErr(w, http.StatusUnauthorized, "invalid api key")
						return
					}
					userID = u.ID
					email = u.Email
					role = string(u.Role)
					tokenVersion = u.TokenVersion
					mustChangePassword = u.MustChangePassword
				} else {
					userID = entry.ID
					email = entry.Label
					role = string(entry.Role)
				}
				matched = true
			}
		}
		if !matched && auth.ConstantTimeEqual(req.APIKey, h.opts.APIKey) {
			matched = true
		}
		if !matched {
			writeErr(w, http.StatusUnauthorized, "invalid api key")
			return
		}
	default:
		writeErr(w, http.StatusBadRequest, "provide email+password or api_key")
		return
	}

	tok, err := h.jwtAuth.GenerateTokenWithMeta(userID, email, role, tokenVersion, mustChangePassword)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "token generation failed")
		return
	}
	auth.SetTokenCookieForRequest(w, r, tok)
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"user": map[string]any{
			"id":                   userID,
			"email":                email,
			"role":                 role,
			"must_change_password": mustChangePassword,
		},
	})
}

func (h *Handler) handleSessionLogout(w http.ResponseWriter, r *http.Request) {
	auth.ClearTokenCookieForRequest(w, r)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) basePlaywrightOptions(ctx context.Context, uatMode bool, artifactsDir string) agent.PlaywrightOptions {
	if h.opts.ForceHeadless {
		uatMode = false
	}
	return agent.PlaywrightOptions{
		Headless:                !uatMode,
		UATMode:                 uatMode,
		ChromePath:              h.opts.ChromePath,
		IgnoreProjectChromePath: h.opts.LockChromePath,
		SandboxFiles:            h.opts.SandboxFiles,
		IsolatedEnv:             h.multiUser,
		DisableLogCheck:         h.opts.DisableLogCheck,
		GlobalDenyHosts:         h.allBlockedHosts(ctx),
		GlobalAllowedHosts:      h.opts.GlobalAllowedHosts,
		LogCheckAllowedDirs:     h.opts.LogCheckAllowedDirs,
		ArtifactsDir:            artifactsDir,
		StrictMode:              true,
	}
}

func (h *Handler) handleDoctor(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	rep := agent.CheckDoctor(ctx, h.opts.ChromePath)
	var artifactsBytes int64
	if h.runStore != nil {
		artifactsBytes = h.runStore.DiskUsageBytes()
	}
	payload := struct {
		*agent.DoctorReport
		Storage map[string]any `json:"storage"`
	}{
		DoctorReport: rep,
		Storage: map[string]any{
			"artifacts_bytes":      artifactsBytes,
			"max_artifacts_mb":     h.opts.MaxArtifactsMB,
			"run_retention_days":   h.opts.RunRetentionDays,
			"max_runs_per_project": h.maxRunsPerProject,
			"video_enabled":        !h.opts.DisableVideo,
		},
	}
	writeJSON(w, http.StatusOK, payload)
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

	userID := h.actingUserID(r)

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
			if h.multiUser {
				pid := ""
				if evt.Metadata != nil {
					pid = evt.Metadata["project_id"]
				}
				if pid == "" {
					pid = h.getRunProjectID(evt.RunID)
				}
				if pid == "" || userID == "" {
					continue
				}
				if _, allowed, err := h.wsStore.GetMemberRole(r.Context(), pid, userID); err != nil || !allowed {
					continue
				}
			}
			b, _ := json.Marshal(evt)
			_, _ = fmt.Fprintf(w, "event: update\ndata: %s\n\n", b)
			flusher.Flush()
		}
	}
}

func (h *Handler) handleProjects(w http.ResponseWriter, r *http.Request) {
	if !h.multiUser {
		projects, err := spec.DiscoverProjects(h.specsDir)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, projects)
		return
	}

	userID := h.actingUserID(r)
	if userID == "" {
		writeJSON(w, http.StatusOK, []projectView{})
		return
	}
	records, err := h.wsStore.ListProjectsForUser(r.Context(), userID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]projectView, 0, len(records))
	for i := range records {
		rec := records[i]
		dir, dErr := workspace.ResolveProjectDir(h.projectsDir, rec.DirRel)
		if dErr != nil {
			continue
		}
		cfg, lErr := spec.LoadProject(dir)
		if lErr != nil {
			continue
		}
		cfg.Safety = h.applySafety(r.Context(), cfg.Safety)
		out = append(out, h.toProjectView(&resolvedProject{
			Record: &rec,
			Config: cfg,
			Dir:    dir,
			Role:   rec.MyRole,
			Slug:   rec.Slug,
		}))
	}
	writeJSON(w, http.StatusOK, out)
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

	var absProjDir string
	var createdRec *workspace.ProjectRecord
	var slug string

	if h.multiUser {
		userID := h.actingUserID(r)
		if userID == "" {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		slug = workspace.SanitizeSlug(rawName)
		rec, err := h.wsStore.CreateProject(r.Context(), rawName, slug, userID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		dir, dErr := workspace.ResolveProjectDir(h.projectsDir, rec.DirRel)
		if dErr != nil {
			_ = h.wsStore.DeleteProject(r.Context(), rec.ID)
			writeErr(w, http.StatusInternalServerError, dErr.Error())
			return
		}
		createdRec = rec
		absProjDir = dir
	} else {
		slug = sanitizeSlug(rawName)
		if slug == "" {
			writeErr(w, http.StatusBadRequest, "invalid project name")
			return
		}
		projDir := filepath.Join(h.specsDir, slug)
		absDir, err := filepath.Abs(projDir)
		if err != nil || !strings.HasPrefix(absDir, h.specsDir+string(filepath.Separator)) {
			writeErr(w, http.StatusBadRequest, "invalid project directory")
			return
		}
		if _, err := os.Stat(filepath.Join(absDir, "project.yaml")); err == nil {
			writeErr(w, http.StatusConflict, fmt.Sprintf("project %q already exists", slug))
			return
		}
		absProjDir = absDir
		if len(req.AllowedHosts) == 0 {
			if parsed, pErr := url.Parse(strings.TrimSpace(req.BaseURL)); pErr == nil && parsed.Hostname() != "" {
				req.AllowedHosts = []string{parsed.Hostname()}
			} else {
				req.AllowedHosts = []string{"localhost", "127.0.0.1"}
			}
		}
	}

	cfg := spec.DefaultProjectConfig(rawName, strings.TrimSpace(req.BaseURL))
	cfg.Safety = spec.SafetyConfig{
		AllowedHosts: cleanSlice(req.AllowedHosts),
		DenyHosts:    cleanSlice(req.DenyHosts),
	}
	cfg.Browser.LoadingSelectors = cleanSlice(req.LoadingSelectors)

	rollback := func(errMsg string) {
		if createdRec != nil {
			_ = h.wsStore.DeleteProject(r.Context(), createdRec.ID)
			_ = os.RemoveAll(absProjDir)
		}
		writeErr(w, http.StatusInternalServerError, errMsg)
	}

	if err := os.MkdirAll(filepath.Join(absProjDir, "cases"), 0755); err != nil {
		rollback(err.Error())
		return
	}
	if h.multiUser {
		envPath := filepath.Join(absProjDir, ".env.local")
		if f, err := os.OpenFile(envPath, os.O_CREATE|os.O_WRONLY, 0600); err == nil {
			_ = f.Close()
		}
	}
	projBytes, err := yaml.Marshal(cfg)
	if err != nil {
		rollback(err.Error())
		return
	}
	if err := os.WriteFile(filepath.Join(absProjDir, "project.yaml"), projBytes, 0644); err != nil {
		rollback(err.Error())
		return
	}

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
		rollback(err.Error())
		return
	}
	if h.multiUser {
		loaded.Safety = h.applySafety(r.Context(), loaded.Safety)
		writeJSON(w, http.StatusCreated, h.toProjectView(&resolvedProject{
			Record: createdRec,
			Config: loaded,
			Dir:    absProjDir,
			Role:   workspace.RoleOwner,
			Slug:   createdRec.Slug,
		}))
		return
	}
	writeJSON(w, http.StatusCreated, loaded)
}

func (h *Handler) handleProjectCases(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleViewer)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	cases, err := spec.DiscoverCases(rp.Dir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, c := range cases {
		h.scrubCasePath(rp, c)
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
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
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
	path, err := spec.CreateCaseInProject(rp.Dir, req.Filename, &req.Case)
	if err != nil {
		h.writeSpecErr(w, err)
		return
	}
	req.Case.FilePath = path
	spec.AnnotateCaseSpec(&req.Case)
	h.scrubCasePath(rp, &req.Case)
	writeJSON(w, http.StatusCreated, req.Case)
}

func (h *Handler) handleUpdateProjectCase(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	caseID := chi.URLParam(r, "id")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	var updated spec.TestCaseSpec
	if err := json.NewDecoder(r.Body).Decode(&updated); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	path, err := spec.SaveCaseToFile(rp.Dir, caseID, &updated)
	if err != nil {
		h.writeSpecErr(w, err)
		return
	}
	updated.FilePath = path
	spec.AnnotateCaseSpec(&updated)
	h.scrubCasePath(rp, &updated)
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleDuplicateProjectCase(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	caseID := chi.URLParam(r, "id")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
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
	cloned, err := spec.DuplicateCaseInProject(rp.Dir, caseID, req.ID, req.Name)
	if err != nil {
		h.writeSpecErr(w, err)
		return
	}
	h.scrubCasePath(rp, cloned)
	writeJSON(w, http.StatusCreated, cloned)
}

func (h *Handler) handleDeleteProjectCase(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	caseID := chi.URLParam(r, "id")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	path, fileDeleted, err := spec.DeleteCaseInProject(rp.Dir, caseID)
	if err != nil {
		h.writeSpecErr(w, err)
		return
	}
	if h.multiUser {
		if rel, rErr := filepath.Rel(rp.Dir, path); rErr == nil {
			path = filepath.ToSlash(rel)
		}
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
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleViewer)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	suites, err := spec.DiscoverSuites(rp.Dir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, s := range suites {
		h.scrubSuitePath(rp, s)
	}
	writeJSON(w, http.StatusOK, suites)
}

func (h *Handler) handleCreateProjectSuite(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	var s spec.TestSuiteSpec
	if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	path, err := spec.CreateSuiteInProject(rp.Dir, &s)
	if err != nil {
		h.writeSuiteErr(w, err)
		return
	}
	s.FilePath = path
	h.scrubSuitePath(rp, &s)
	writeJSON(w, http.StatusCreated, s)
}

func (h *Handler) handleUpdateProjectSuite(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	suiteID := chi.URLParam(r, "id")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	var updated spec.TestSuiteSpec
	if err := json.NewDecoder(r.Body).Decode(&updated); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	path, err := spec.SaveSuiteToFile(rp.Dir, suiteID, &updated)
	if err != nil {
		h.writeSuiteErr(w, err)
		return
	}
	updated.FilePath = path
	h.scrubSuitePath(rp, &updated)
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleDeleteProjectSuite(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	suiteID := chi.URLParam(r, "id")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	path, err := spec.DeleteSuiteInProject(rp.Dir, suiteID)
	if err != nil {
		h.writeSuiteErr(w, err)
		return
	}
	if h.multiUser {
		if rel, rErr := filepath.Rel(rp.Dir, path); rErr == nil {
			path = filepath.ToSlash(rel)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "deleted",
		"id":     suiteID,
		"path":   path,
	})
}

func (h *Handler) handleGetSpecFile(w http.ResponseWriter, r *http.Request) {
	rawPath := r.URL.Query().Get("path")
	if !h.multiUser {
		target, err := h.safeSpecPath(rawPath)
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
		return
	}

	projKey := strings.TrimSpace(r.URL.Query().Get("project_id"))
	if projKey == "" {
		projKey = strings.TrimSpace(r.URL.Query().Get("project"))
	}
	rp, status, err := h.resolveProjectForUser(r, projKey, workspace.RoleViewer)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	target, err := spec.SafePathWithin(rp.Dir, rawPath, spec.SafePathOptions{
		DenyDotfiles:  true,
		DenyLocalYAML: true,
		AllowedExts:   []string{".yaml", ".yml"},
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	data, err := os.ReadFile(target)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	rel, _ := filepath.Rel(rp.Dir, target)
	writeJSON(w, http.StatusOK, map[string]string{
		"path":    filepath.ToSlash(rel),
		"content": string(data),
	})
}

func (h *Handler) handleSaveSpecFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProjectID string `json:"project_id"`
		Project   string `json:"project"`
		Path      string `json:"path"`
		Content   string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	var target string
	var rp *resolvedProject
	if !h.multiUser {
		t, err := h.safeSpecPath(req.Path)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		target = t
	} else {
		projKey := strings.TrimSpace(req.ProjectID)
		if projKey == "" {
			projKey = strings.TrimSpace(req.Project)
		}
		var status int
		var err error
		rp, status, err = h.resolveProjectForUser(r, projKey, workspace.RoleEditor)
		if err != nil {
			writeErr(w, status, err.Error())
			return
		}
		t, err := spec.SafePathWithin(rp.Dir, req.Path, spec.SafePathOptions{
			DenyDotfiles:  true,
			DenyLocalYAML: true,
			AllowedExts:   []string{".yaml", ".yml"},
		})
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		target = t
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
	respPath := target
	if h.multiUser && rp != nil {
		rel, _ := filepath.Rel(rp.Dir, target)
		respPath = filepath.ToSlash(rel)
		if filepath.Base(target) == "project.yaml" && rp.Record != nil {
			var pc struct {
				Name string `yaml:"name"`
			}
			if yaml.Unmarshal([]byte(req.Content), &pc) == nil && strings.TrimSpace(pc.Name) != "" {
				_ = h.wsStore.UpdateProjectName(r.Context(), rp.Record.ID, strings.TrimSpace(pc.Name))
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved", "path": respPath})
}

func (h *Handler) handleCreateCaseFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProjectID string `json:"project_id"`
		Project   string `json:"project"`
		Filename  string `json:"filename"`
		Content   string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	projKey := strings.TrimSpace(req.ProjectID)
	if projKey == "" {
		projKey = strings.TrimSpace(req.Project)
	}
	rp, status, err := h.resolveProjectForUser(r, projKey, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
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

	casesDir := filepath.Join(rp.Dir, "cases")
	_ = os.MkdirAll(casesDir, 0755)
	target, err := spec.SafePathWithin(rp.Dir, filepath.Join("cases", base), spec.SafePathOptions{
		DenyDotfiles:  true,
		DenyLocalYAML: true,
		AllowedExts:   []string{".yaml", ".yml"},
	})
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
	respPath := target
	if h.multiUser {
		rel, _ := filepath.Rel(rp.Dir, target)
		respPath = filepath.ToSlash(rel)
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"status": "created",
		"path":   respPath,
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
	rp, status, err := h.resolveProjectForUser(r, req.Project, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	proj := rp.Config
	if req.BaseURL != "" {
		if vErr := spec.ValidateTargetURL(req.BaseURL, proj.Safety); vErr != nil {
			writeErr(w, http.StatusBadRequest, vErr.Error())
			return
		}
		proj.BaseURL = req.BaseURL
	}

	if !h.tryAcquireRunSlot() {
		writeErr(w, http.StatusTooManyRequests, "server busy: max concurrent test runs reached")
		return
	}
	defer h.releaseRunSlot()

	headed := req.Headed && !h.opts.ForceHeadless
	runner := agent.NewNativePlaywrightRunner(h.basePlaywrightOptions(r.Context(), headed, ""))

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
				ss := proj.AuthProfiles[name].StorageState
				if h.multiUser && ss != "" {
					ss = filepath.Base(ss)
				}
				out[name] = profileResult{OK: true, StorageState: ss}
			}
		}
		statusLabel := "saved"
		code := http.StatusOK
		if failed > 0 {
			statusLabel = "partial_failure"
		}
		writeJSON(w, code, map[string]any{
			"status":  statusLabel,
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
	ss := prof.StorageState
	if h.multiUser && ss != "" {
		ss = filepath.Base(ss)
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":        "saved",
		"profile":       req.Profile,
		"storage_state": ss,
	})
}

type runRequest struct {
	Project        string   `json:"project"`
	SuiteID        string   `json:"suite_id,omitempty"`
	SuiteName      string   `json:"suite_name,omitempty"`
	AppVersion     string   `json:"app_version,omitempty"`
	Tester         string   `json:"tester,omitempty"`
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

func sameBaseURL(a, b string) bool {
	return strings.EqualFold(
		strings.TrimRight(strings.TrimSpace(a), "/"),
		strings.TrimRight(strings.TrimSpace(b), "/"),
	)
}

func (h *Handler) handleRun(w http.ResponseWriter, r *http.Request) {
	var req runRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	rp, status, err := h.resolveProjectForUser(r, req.Project, workspace.RoleViewer)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	if rp.Role == workspace.RoleViewer && strings.TrimSpace(req.BaseURL) != "" && !sameBaseURL(req.BaseURL, rp.Config.BaseURL) {
		writeErr(w, http.StatusForbidden, "viewers cannot override base_url")
		return
	}
	proj := rp.Config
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
		selected = spec.SelectCasesInOrder(allCases, req.CaseIDs)
	} else {
		selected = spec.FilterCases(allCases, req.CaseID, req.Module, req.Tag, "")
	}
	if len(selected) == 0 {
		writeErr(w, http.StatusBadRequest, "no matching test cases found")
		return
	}

	rec := h.buildRunRecord(r, rp, selected, req)
	state, ok := h.enqueueOrStartRun(rec, proj, selected, req)
	if !ok {
		writeErr(w, http.StatusTooManyRequests, "server busy: run queue is full")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": rec.ID, "state": string(state)})
}

func (h *Handler) handleRerun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	prev, _, status, err := h.canAccessRun(r, id)
	if err != nil {
		writeErr(w, status, err.Error())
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

	projIdent := prev.ProjectID
	if projIdent == "" {
		projIdent = prev.ProjectName
	}
	rp, pStatus, err := h.resolveProjectForUser(r, projIdent, workspace.RoleViewer)
	if err != nil {
		writeErr(w, pStatus, err.Error())
		return
	}
	if rp.Role == workspace.RoleViewer && strings.TrimSpace(req.BaseURL) != "" && !sameBaseURL(req.BaseURL, rp.Config.BaseURL) {
		writeErr(w, http.StatusForbidden, "viewers cannot override base_url")
		return
	}
	proj := rp.Config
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

	effectiveBaseURL := req.BaseURL
	if strings.TrimSpace(effectiveBaseURL) == "" {
		if rp.Role == workspace.RoleViewer {
			effectiveBaseURL = proj.BaseURL
		} else {
			effectiveBaseURL = prev.BaseURL
		}
	}

	runReq := runRequest{
		Project:        proj.Name,
		SuiteID:        prev.SuiteID,
		SuiteName:      prev.SuiteName,
		CaseIDs:        ids,
		UATMode:        req.UATMode,
		ScreenshotMode: req.ScreenshotMode,
		Video:          req.Video && !h.opts.DisableVideo,
		PauseOnFail:    req.PauseOnFail,
		BaseURL:        effectiveBaseURL,
	}
	selected := spec.SelectCasesInOrder(allCases, ids)
	if len(selected) == 0 {
		writeErr(w, http.StatusBadRequest, "no matching cases found on disk")
		return
	}

	rec := h.buildRunRecord(r, rp, selected, runReq)
	state, ok := h.enqueueOrStartRun(rec, proj, selected, runReq)
	if !ok {
		writeErr(w, http.StatusTooManyRequests, "server busy: run queue is full")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": rec.ID, "state": string(state)})
}

func (h *Handler) buildRunRecord(r *http.Request, rp *resolvedProject, cases []*spec.TestCaseSpec, req runRequest) *runstore.RunRecord {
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
	proj := rp.Config
	baseURL := proj.BaseURL
	if req.BaseURL != "" {
		baseURL = req.BaseURL
	}
	var projID string
	if rp.Record != nil {
		projID = rp.Record.ID
	}
	claims := auth.GetClaims(r.Context())
	var trigUID, trigEmail string
	if claims != nil {
		trigUID = claims.UserID
		trigEmail = claims.Email
	}
	tester := strings.TrimSpace(req.Tester)
	if tester == "" && trigEmail != "" {
		tester = trigEmail
	}

	return &runstore.RunRecord{
		ID:                runID,
		ProjectID:         projID,
		ProjectName:       proj.Name,
		ProjectDir:        proj.Dir,
		TriggeredByUserID: trigUID,
		TriggeredByEmail:  trigEmail,
		BaseURL:           baseURL,
		SuiteID:           req.SuiteID,
		SuiteName:         req.SuiteName,
		AppVersion:        req.AppVersion,
		Tester:            tester,
		Module:            req.Module,
		Tag:               req.Tag,
		CaseIDs:           caseIDs,
		Mode:              mode,
		UATMode:           req.UATMode,
		VideoEnabled:      req.Video && !h.opts.DisableVideo,
		State:             agent.StateIdle,
		ArtifactsDir:      artDir,
		CreatedAt:         time.Now(),
	}
}

func (h *Handler) executeRunWithCtx(ctx context.Context, cancel context.CancelFunc, rec *runstore.RunRecord, proj *spec.ProjectConfig, cases []*spec.TestCaseSpec, req runRequest) {
	defer func() {
		h.activeMu.Lock()
		delete(h.activeCancels, rec.ID)
		h.activeMu.Unlock()
		cancel()
		h.finishRunSlotAndDispatch(rec)
	}()

	execCtx := execution.NewContext(h.events, h.recs, h.visuals)
	allCases, _ := spec.DiscoverCases(proj.Dir)

	screenshotMode := strings.TrimSpace(req.ScreenshotMode)
	if screenshotMode == "" {
		screenshotMode = "evidence"
	}

	uatMode := req.UATMode && !h.opts.ForceHeadless
	pauseOnFail := req.PauseOnFail && !h.opts.ForceHeadless
	pwOpts := h.basePlaywrightOptions(ctx, uatMode, rec.ArtifactsDir)
	pwOpts.ScreenshotMode = screenshotMode
	pwOpts.LiveStream = true
	pwOpts.RecordVideo = req.Video && !h.opts.DisableVideo
	pwOpts.RecordTrace = req.Trace
	pwOpts.PauseOnFail = pauseOnFail
	pwOpts.FailFast = req.FailFast
	pwOpts.BaseURLOverride = req.BaseURL

	combined, execErr := agent.ExecuteUnifiedSuite(ctx, proj, cases, agent.UnifiedSuiteOptions{
		AllCases:   allCases,
		ExecCtx:    execCtx,
		RunID:      rec.ID,
		Playwright: pwOpts,
		OnAPIStepEvent: func(evt agent.StepEvent) {
			h.events.Emit(rec.ID, events.StepCompleted, "running", fmt.Sprintf("[%s] %s (%s)", evt.CaseName, evt.StepName, evt.Status), map[string]string{
				"status": evt.Status,
				"index":  fmt.Sprintf("%d", evt.StepIndex),
				"total":  fmt.Sprintf("%d", evt.TotalSteps),
			})
		},
	})
	if combined == nil {
		combined = &agent.RunResult{Failures: []agent.Failure{}}
	}

	now := time.Now()
	rec.FinishedAt = &now
	if combined.DurationMs <= 0 && !rec.CreatedAt.IsZero() {
		if d := now.Sub(rec.CreatedAt).Milliseconds(); d > 0 {
			combined.DurationMs = d
		}
	}
	rec.Result = combined

	if errors.Is(ctx.Err(), context.Canceled) {
		rec.State = agent.StateFailed
		rec.Error = "Cancelled by user"
	} else if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		rec.State = agent.StateFailed
		rec.Error = "Run timed out"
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
				AppVersion:  rec.AppVersion,
				Tester:      rec.Tester,
			})
			_ = f.Close()
			rec.ReportPath = repPath
			rec.Result.ReportPath = repPath
		}
	}
	_ = h.runStore.Save(rec)

	if rec.State == agent.StateDone {
		h.emitRunLifecycle(rec, events.RunCompleted, "done", fmt.Sprintf("Completed: %d/%d passed", combined.Passed, combined.Total))
	} else {
		msg := rec.Error
		if msg == "" {
			msg = fmt.Sprintf("Failed: %d/%d failed", combined.Failed, combined.Total)
		}
		h.emitRunLifecycle(rec, events.RunFailed, "failed", msg)
	}
}

func (h *Handler) handleListRuns(w http.ResponseWriter, r *http.Request) {
	if !h.multiUser {
		proj := r.URL.Query().Get("project")
		runs, err := h.runStore.List(proj, 100)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, runs)
		return
	}

	userID := h.actingUserID(r)
	allowedSet, err := h.accessibleProjectIDSet(r.Context(), userID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	filterProjID := strings.TrimSpace(r.URL.Query().Get("project_id"))
	if filterProjID == "" {
		if qProj := strings.TrimSpace(r.URL.Query().Get("project")); qProj != "" {
			rp, _, rErr := h.resolveProjectForUser(r, qProj, workspace.RoleViewer)
			if rErr != nil || rp.Record == nil {
				writeJSON(w, http.StatusOK, []*runstore.RunRecord{})
				return
			}
			filterProjID = rp.Record.ID
		}
	}
	runs, err := h.runStore.ListByProjectIDs(allowedSet, filterProjID, 100)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]*runstore.RunRecord, 0, len(runs))
	for _, rec := range runs {
		out = append(out, h.scrubRunForResponse(rec))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) handleGetRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rec, _, status, err := h.canAccessRun(r, id)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, h.scrubRunForResponse(rec))
}

func (h *Handler) handleGetRunEvents(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if h.multiUser {
		if _, _, status, err := h.canAccessRun(r, id); err != nil {
			writeErr(w, status, err.Error())
			return
		}
	}
	evts := h.events.GetEvents(id)
	if evts == nil {
		evts = []events.Event{}
	}
	writeJSON(w, http.StatusOK, evts)
}

func (h *Handler) handleStream(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if h.multiUser {
		if _, _, status, err := h.canAccessRun(r, id); err != nil {
			writeErr(w, status, err.Error())
			return
		}
	}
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
	if h.multiUser {
		if _, _, status, err := h.canAccessRun(r, id); err != nil {
			writeErr(w, status, err.Error())
			return
		}
	}
	rd, err := h.runStore.RunDir(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "report not found")
		return
	}
	repPath, err := spec.SafePathWithin(rd, "report.html", spec.SafePathOptions{
		DenyDotfiles: true,
		AllowedExts:  []string{".html"},
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, "report not found")
		return
	}
	if info, err := os.Stat(repPath); err != nil || info.IsDir() {
		writeErr(w, http.StatusNotFound, "report not found")
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src data:; media-src 'self' data:; style-src 'unsafe-inline'; script-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	http.ServeFile(w, r, repPath)
}

func (h *Handler) handleRunJUnit(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rec, _, status, err := h.canAccessRun(r, id)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	xmlBytes, err := junit.GenerateXML(rec.ToTestRun())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	shortID := id
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="junit-%s.xml"`, shortID))
	_, _ = w.Write(xmlBytes)
}

func (h *Handler) handleCompareRuns(w http.ResponseWriter, r *http.Request) {
	targetID := strings.TrimSpace(r.URL.Query().Get("target"))
	baseID := strings.TrimSpace(r.URL.Query().Get("base"))
	if targetID == "" {
		writeErr(w, http.StatusBadRequest, "target run ID is required")
		return
	}
	targetRec, _, tStatus, err := h.canAccessRun(r, targetID)
	if err != nil {
		writeErr(w, tStatus, err.Error())
		return
	}

	var baseRec *runstore.RunRecord
	if baseID != "" {
		var bStatus int
		baseRec, _, bStatus, err = h.canAccessRun(r, baseID)
		if err != nil {
			writeErr(w, bStatus, "baseline run not found")
			return
		}
	} else {
		var list []*runstore.RunRecord
		var lErr error
		if h.multiUser && targetRec.ProjectID != "" {
			list, lErr = h.runStore.ListByProjectIDs(map[string]bool{targetRec.ProjectID: true}, targetRec.ProjectID, 30)
		} else {
			list, lErr = h.runStore.List(targetRec.ProjectName, 30)
		}
		if lErr == nil {
			for _, cand := range list {
				if cand.ID != targetRec.ID && cand.State != agent.StateRunning && cand.State != agent.StateQueued {
					baseRec = cand
					break
				}
			}
		}
		if baseRec == nil {
			writeErr(w, http.StatusNotFound, "no prior run available to compare against")
			return
		}
	}

	diff := compare.Compare(baseRec.ToTestRun(), targetRec.ToTestRun())
	writeJSON(w, http.StatusOK, map[string]any{
		"diff": diff,
		"base": map[string]any{
			"id":         baseRec.ID,
			"state":      baseRec.State,
			"created_at": baseRec.CreatedAt,
			"suite_name": baseRec.SuiteName,
		},
		"target": map[string]any{
			"id":         targetRec.ID,
			"state":      targetRec.State,
			"created_at": targetRec.CreatedAt,
			"suite_name": targetRec.SuiteName,
		},
	})
}

func (h *Handler) handleArtifact(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "runId")
	if h.multiUser {
		if _, _, status, err := h.canAccessRun(r, runID); err != nil {
			writeErr(w, status, err.Error())
			return
		}
	}
	filename := chi.URLParam(r, "filename")
	p, err := h.runStore.ResolveArtifactPath(runID, filename)
	if err != nil {
		writeErr(w, http.StatusNotFound, "artifact not found")
		return
	}
	if filename == "_live.jpg" {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	}
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".webm", ".mp4":
		w.Header().Set("Content-Disposition", "inline")
	default:
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename=%q`, filepath.Base(filename)))
	}
	http.ServeFile(w, r, p)
}

func (h *Handler) handleCancelRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rec, role, status, err := h.canAccessRun(r, id)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	if h.multiUser && role == workspace.RoleViewer && rec.TriggeredByUserID != h.actingUserID(r) {
		writeErr(w, http.StatusForbidden, "viewers can only cancel their own runs")
		return
	}
	if h.cancelQueuedRun(id) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "cancelled",
			"run_id": id,
		})
		return
	}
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
	writeErr(w, http.StatusConflict, "run is not currently active")
}

func (h *Handler) handleDeleteRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if h.multiUser {
		rec, role, status, err := h.canAccessRun(r, id)
		if err != nil {
			writeErr(w, status, err.Error())
			return
		}
		if !roleSatisfies(role, workspace.RoleEditor) {
			writeErr(w, http.StatusForbidden, "editor or owner role required to delete runs")
			return
		}
		if rec.State == agent.StateQueued {
			writeErr(w, http.StatusConflict, "run is queued; cancel it before deleting")
			return
		}
	}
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
		RecordPasswords bool   `json:"record_passwords"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	rp, status, err := h.resolveProjectForUser(r, req.Project, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	proj := rp.Config

	targetURL := strings.TrimSpace(req.URL)
	if targetURL == "" {
		targetURL = proj.BaseURL
	} else if !strings.HasPrefix(targetURL, "http://") && !strings.HasPrefix(targetURL, "https://") && proj.BaseURL != "" {
		targetURL = strings.TrimRight(proj.BaseURL, "/") + "/" + strings.TrimLeft(targetURL, "/")
	}

	safety := h.applySafety(r.Context(), proj.Safety)
	if err := spec.ValidateTargetURL(targetURL, safety); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	var storageState string
	if profName := strings.TrimSpace(req.AuthProfile); profName != "" && proj.AuthProfiles != nil {
		if prof, ok := proj.AuthProfiles[profName]; ok && strings.TrimSpace(prof.StorageState) != "" {
			stateCandidate := prof.StorageState
			if h.opts.SandboxFiles {
				authDir := filepath.Join(proj.Dir, ".auth")
				safeState, sErr := spec.SafePathWithin(authDir, stateCandidate, spec.SafePathOptions{
					DenyDotfiles: true,
					AllowedExts:  []string{".json"},
				})
				if sErr != nil {
					writeErr(w, http.StatusBadRequest, "invalid auth storage_state path: "+sErr.Error())
					return
				}
				stateCandidate = safeState
			}
			if info, statErr := os.Stat(stateCandidate); statErr == nil && !info.IsDir() {
				storageState = stateCandidate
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
		validatedOut, err := spec.SafePathWithin(proj.Dir, filepath.Join("cases", outFile), spec.SafePathOptions{
			DenyDotfiles:  true,
			DenyLocalYAML: true,
			AllowedExts:   []string{".yaml", ".yml"},
		})
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		outPath = validatedOut
	}

	sess, err := agent.StartRecorder(context.Background(), agent.RecordOptions{
		TargetURL:               targetURL,
		CaseID:                  caseID,
		CaseName:                caseName,
		Module:                  req.Module,
		ChromePath:              h.opts.ChromePath,
		IgnoreProjectChromePath: h.opts.LockChromePath,
		StorageState:            storageState,
		BaseURL:                 proj.BaseURL,
		SkipInitialGoto:         req.SkipInitialGoto || req.InsertOnly,
		ViewportWidth:           proj.Browser.Viewport.Width,
		ViewportHeight:          proj.Browser.Viewport.Height,
		RecordPasswords:         req.RecordPasswords,
		Safety:                  safety,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	sid := uuid.New().String()
	h.recMu.Lock()
	h.recordings[sid] = &activeRecSession{
		session:         sess,
		userID:          h.actingUserID(r),
		projectDir:      proj.Dir,
		outPath:         outPath,
		caseID:          caseID,
		caseName:        caseName,
		module:          req.Module,
		authProfile:     strings.TrimSpace(req.AuthProfile),
		insertOnly:      req.InsertOnly,
		recordPasswords: req.RecordPasswords,
	}
	h.recMu.Unlock()

	respOutPath := outPath
	if h.multiUser && outPath != "" {
		if rel, err := filepath.Rel(proj.Dir, outPath); err == nil {
			respOutPath = filepath.ToSlash(rel)
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"session_id": sid, "out_path": respOutPath, "case_id": caseID})
}

func (h *Handler) handleRecordStop(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	callerUID := h.actingUserID(r)
	h.recMu.Lock()
	recSess, ok := h.recordings[req.SessionID]
	if ok && h.multiUser && recSess.userID != callerUID {
		ok = false
	}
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
	var vaultedKeys []string
	if recSess.recordPasswords && recSess.projectDir != "" {
		vaulted, keys, _, vErr := spec.VaultPasswordSteps(recSess.projectDir, recSess.caseID, steps)
		if vErr != nil {
			writeErr(w, http.StatusInternalServerError, fmt.Sprintf("failed to vault password into .env.local: %v", vErr))
			return
		}
		steps = vaulted
		vaultedKeys = keys
	}
	if recSess.insertOnly {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":       "captured",
			"steps":        steps,
			"count":        len(steps),
			"vaulted_keys": vaultedKeys,
			"vault_file":   boolStr(len(vaultedKeys) > 0, ".env.local"),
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
	respPath := recSess.outPath
	if h.multiUser && recSess.projectDir != "" {
		if rel, rErr := filepath.Rel(recSess.projectDir, recSess.outPath); rErr == nil {
			respPath = filepath.ToSlash(rel)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":       "saved",
		"path":         respPath,
		"case_id":      recSess.caseID,
		"steps":        len(steps),
		"vaulted_keys": vaultedKeys,
		"vault_file":   boolStr(len(vaultedKeys) > 0, ".env.local"),
	})
}

func (h *Handler) handleRecordStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	callerUID := h.actingUserID(r)
	h.recMu.Lock()
	recSess, ok := h.recordings[id]
	if ok && h.multiUser && recSess.userID != callerUID {
		ok = false
	}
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
	respOut := recSess.outPath
	if h.multiUser && recSess.projectDir != "" && respOut != "" {
		if rel, err := filepath.Rel(recSess.projectDir, respOut); err == nil {
			respOut = filepath.ToSlash(rel)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"active":   active,
		"steps":    steps,
		"count":    len(steps),
		"out_path": respOut,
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
	return spec.SafePathWithin(h.specsDir, raw, spec.SafePathOptions{
		DenyDotfiles:  true,
		DenyLocalYAML: true,
		AllowedExts:   []string{".yaml", ".yml"},
	})
}

func sanitizeSlug(s string) string {
	low := strings.ToLower(strings.TrimSpace(s))
	slug := nonSlugRe.ReplaceAllString(low, "-")
	return strings.Trim(slug, "-_")
}

func boolStr(cond bool, val string) string {
	if cond {
		return val
	}
	return ""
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
