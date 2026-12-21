package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/auth"
	"github.com/go-go-golems/gotest-agent/internal/runstore"
	"github.com/go-go-golems/gotest-agent/internal/spec"
	"golang.org/x/crypto/bcrypt"
)

func setupHardenedWebUI(t *testing.T, extraOpts ...func(*Options)) (*Handler, string) {
	t.Helper()
	specsDir := t.TempDir()
	projDir := filepath.Join(specsDir, "demo")
	if err := os.MkdirAll(filepath.Join(projDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(projDir, ".auth"), 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(projDir, "project.yaml"), []byte("name: demo\nbase_url: http://127.0.0.1:9999\nsafety:\n  allowed_hosts: [\"127.0.0.1\", \"localhost\"]\n"), 0644)
	_ = os.WriteFile(filepath.Join(projDir, "cases", "01_smoke.yaml"), []byte("id: smoke_1\nname: Smoke Check\nmodule: core\ntype: ui\nsteps:\n  - { action: goto, url: / }\n"), 0644)
	_ = os.WriteFile(filepath.Join(projDir, ".env.local"), []byte("REC_PASS_ADMIN=supersecret\n"), 0600)
	_ = os.WriteFile(filepath.Join(projDir, ".auth", "admin.json"), []byte(`{"cookies":[]}`), 0600)
	_ = os.WriteFile(filepath.Join(projDir, "cases", "override.local.yaml"), []byte("id: loc\n"), 0644)

	hash, err := bcrypt.GenerateFromPassword([]byte("StrongPass!123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := runstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{
		APIKey:            "test-api-key-999",
		JWTAuth:           auth.New("jwt-signing-secret-xyz"),
		AdminEmail:        "qa@asisten.digital",
		AdminPasswordHash: string(hash),
		LockChromePath:    true,
		SandboxFiles:      true,
		MaxConcurrentRuns: 2,
		RunTimeout:        30 * time.Second,
	}
	for _, fn := range extraOpts {
		fn(&opts)
	}
	h, err := NewHandlerWithOptions(specsDir, rs, nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	return h, specsDir
}

func TestWebUI_AuthGate_SessionLogin_CookieFlags_CSRF_RateLimit(t *testing.T) {
	h, _ := setupHardenedWebUI(t)

	// 1. Public health and session status remain reachable without auth
	recHealth := httptest.NewRecorder()
	h.ServeHTTP(recHealth, httptest.NewRequest(http.MethodGet, "/health", nil))
	if recHealth.Code != http.StatusOK {
		t.Fatalf("expected /health 200, got %d", recHealth.Code)
	}
	if recHealth.Header().Get("X-Frame-Options") != "DENY" || recHealth.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("expected security headers on responses")
	}

	recSess := httptest.NewRecorder()
	h.ServeHTTP(recSess, httptest.NewRequest(http.MethodGet, "/api/lite/session", nil))
	if recSess.Code != http.StatusOK {
		t.Fatalf("expected /api/lite/session 200, got %d", recSess.Code)
	}
	var sessPayload map[string]any
	_ = json.Unmarshal(recSess.Body.Bytes(), &sessPayload)
	if sessPayload["auth_enabled"] != true || sessPayload["authenticated"] != false {
		t.Fatalf("expected auth_enabled=true, authenticated=false, got %+v", sessPayload)
	}

	// 2. Protected routes must reject unauthenticated callers (including ?token=)
	for _, path := range []string{"/api/lite/projects", "/api/lite/specs/file?path=demo/project.yaml", "/api/lite/stream", "/api/lite/runs"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 on %s without auth, got %d", path, rec.Code)
		}
	}

	// 3. Login via X-Forwarded-Proto: https sets Secure + HttpOnly + SameSite=Strict cookie
	loginReq := httptest.NewRequest(http.MethodPost, "/api/lite/session/login", strings.NewReader(`{"email":"qa@asisten.digital","password":"StrongPass!123"}`))
	loginReq.RemoteAddr = "127.0.0.1:4444"
	loginReq.Header.Set("X-Forwarded-Proto", "https")
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected login 200, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != auth.CookieName || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected login cookie attributes: %+v", cookies)
	}
	sessionCookie := cookies[0]

	// 4. Query param ?token= must NOT authenticate /api/lite/*
	tokReq := httptest.NewRequest(http.MethodGet, "/api/lite/projects?token="+sessionCookie.Value, nil)
	tokRec := httptest.NewRecorder()
	h.ServeHTTP(tokRec, tokReq)
	if tokRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected ?token= to be rejected on /api/lite/*, got %d", tokRec.Code)
	}

	// 5. Cookie authenticates same-origin requests
	okReq := httptest.NewRequest(http.MethodGet, "/api/lite/projects", nil)
	okReq.AddCookie(sessionCookie)
	okRec := httptest.NewRecorder()
	h.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200 with session cookie, got %d: %s", okRec.Code, okRec.Body.String())
	}

	// 6. Cross-origin cookie POST must be blocked by CSRF check (403)
	csrfReq := httptest.NewRequest(http.MethodPost, "/api/lite/run", strings.NewReader(`{"project":"demo"}`))
	csrfReq.Host = "qa.asisten.digital"
	csrfReq.Header.Set("Origin", "https://evil.example.net")
	csrfReq.AddCookie(sessionCookie)
	csrfRec := httptest.NewRecorder()
	h.ServeHTTP(csrfRec, csrfReq)
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin cookie POST, got %d", csrfRec.Code)
	}

	// 7. X-Api-Key header authenticates cleanly
	apiReq := httptest.NewRequest(http.MethodGet, "/api/lite/projects", nil)
	apiReq.Header.Set("X-Api-Key", "test-api-key-999")
	apiRec := httptest.NewRecorder()
	h.ServeHTTP(apiRec, apiReq)
	if apiRec.Code != http.StatusOK {
		t.Fatalf("expected 200 with X-Api-Key, got %d", apiRec.Code)
	}

	// 8. Logout clears cookie
	outReq := httptest.NewRequest(http.MethodPost, "/api/lite/session/logout", nil)
	outRec := httptest.NewRecorder()
	h.ServeHTTP(outRec, outReq)
	if outRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", outRec.Code)
	}
	if len(outRec.Result().Cookies()) == 0 || outRec.Result().Cookies()[0].MaxAge != -1 {
		t.Fatalf("expected cleared cookie on logout, got %+v", outRec.Result().Cookies())
	}

	// 9. Brute-force rate limit returns 429 after 10 bad logins per IP
	for i := 0; i < 10; i++ {
		badReq := httptest.NewRequest(http.MethodPost, "/api/lite/session/login", strings.NewReader(`{"email":"qa@asisten.digital","password":"wrong"}`))
		badReq.RemoteAddr = "198.51.100.22:9000"
		badRec := httptest.NewRecorder()
		h.ServeHTTP(badRec, badReq)
		if badRec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d expected 401, got %d", i+1, badRec.Code)
		}
	}
	rlReq := httptest.NewRequest(http.MethodPost, "/api/lite/session/login", strings.NewReader(`{"email":"qa@asisten.digital","password":"wrong"}`))
	rlReq.RemoteAddr = "198.51.100.22:9000"
	rlRec := httptest.NewRecorder()
	h.ServeHTTP(rlRec, rlReq)
	if rlRec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 11th bad login, got %d", rlRec.Code)
	}
}

func TestWebUI_SpecSandbox_ReadOnly_RecorderDisabled_Headers_Concurrency(t *testing.T) {
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "leak.yaml"), []byte("id: leak\n"), 0600)

	// Part A: Spec file path sandbox, ReadOnly, DisableRecorder, Report CSP & Artifact disposition
	h, specsDir := setupHardenedWebUI(t, func(o *Options) {
		o.ReadOnly = true
		o.DisableRecorder = true
	})
	_ = os.Symlink(filepath.Join(outside, "leak.yaml"), filepath.Join(specsDir, "demo", "cases", "sym.yaml"))

	blockedReads := []string{
		"demo/.env.local",
		"demo/.auth/admin.json",
		"demo/cases/override.local.yaml",
		"demo/cases/sym.yaml",
		"../outside.yaml",
	}
	for _, p := range blockedReads {
		req := httptest.NewRequest(http.MethodGet, "/api/lite/specs/file?path="+p, nil)
		req.Header.Set("X-Api-Key", "test-api-key-999")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 blocking secret/symlink spec read %q, got %d", p, rec.Code)
		}
	}

	// ReadOnly blocks PUT /api/lite/specs/file and POST /api/lite/projects
	saveReq := httptest.NewRequest(http.MethodPut, "/api/lite/specs/file", strings.NewReader(`{"path":"demo/cases/01_smoke.yaml","content":"id: x"}`))
	saveReq.Header.Set("X-Api-Key", "test-api-key-999")
	saveRec := httptest.NewRecorder()
	h.ServeHTTP(saveRec, saveReq)
	if saveRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on PUT /specs/file in ReadOnly mode, got %d", saveRec.Code)
	}

	// DisableRecorder blocks POST /api/lite/record/start
	recStartReq := httptest.NewRequest(http.MethodPost, "/api/lite/record/start", strings.NewReader(`{"project":"demo"}`))
	recStartReq.Header.Set("X-Api-Key", "test-api-key-999")
	recStartRec := httptest.NewRecorder()
	h.ServeHTTP(recStartRec, recStartReq)
	if recStartRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when DisableRecorder=true, got %d", recStartRec.Code)
	}

	// Report CSP & Artifact attachment disposition for .html vs inline for .jpg
	rd, err := h.runStore.RunDir("run-sec-1")
	if err != nil {
		t.Fatal(err)
	}
	artDir, err := h.runStore.ArtifactsDir("run-sec-1")
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(rd, "report.html"), []byte("<html><body>report</body></html>"), 0644)
	_ = os.WriteFile(filepath.Join(artDir, "evil.html"), []byte("<script>alert(1)</script>"), 0644)
	_ = os.WriteFile(filepath.Join(artDir, "shot.jpg"), []byte{0xff, 0xd8, 0xff}, 0644)

	repReq := httptest.NewRequest(http.MethodGet, "/api/lite/runs/run-sec-1/report", nil)
	repReq.Header.Set("X-Api-Key", "test-api-key-999")
	repRec := httptest.NewRecorder()
	h.ServeHTTP(repRec, repReq)
	if repRec.Code != http.StatusOK || !strings.Contains(repRec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("expected 200 + strict CSP on report, got code=%d csp=%q", repRec.Code, repRec.Header().Get("Content-Security-Policy"))
	}

	htmlArtReq := httptest.NewRequest(http.MethodGet, "/api/lite/artifacts/run-sec-1/evil.html", nil)
	htmlArtReq.Header.Set("X-Api-Key", "test-api-key-999")
	htmlArtRec := httptest.NewRecorder()
	h.ServeHTTP(htmlArtRec, htmlArtReq)
	if htmlArtRec.Code != http.StatusOK || !strings.HasPrefix(htmlArtRec.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("expected attachment disposition on HTML artifact, got %q", htmlArtRec.Header().Get("Content-Disposition"))
	}

	jpgArtReq := httptest.NewRequest(http.MethodGet, "/api/lite/artifacts/run-sec-1/shot.jpg", nil)
	jpgArtReq.Header.Set("X-Api-Key", "test-api-key-999")
	jpgArtRec := httptest.NewRecorder()
	h.ServeHTTP(jpgArtRec, jpgArtReq)
	if jpgArtRec.Header().Get("Content-Disposition") != "inline" {
		t.Fatalf("expected inline disposition on JPG artifact, got %q", jpgArtRec.Header().Get("Content-Disposition"))
	}

	// Part B: MaxConcurrentRuns=1 returns 429 when a run slot is occupied
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		w.WriteHeader(http.StatusOK)
	}))
	defer slowSrv.Close()
	defer close(release)

	hCap, capSpecs := setupHardenedWebUI(t, func(o *Options) {
		o.MaxConcurrentRuns = 1
		o.MaxQueuedRuns = -1
	})
	defer hCap.Shutdown()
	_ = os.WriteFile(filepath.Join(capSpecs, "demo", "cases", "02_slow_api.yaml"), []byte("id: slow_api\nname: Slow API\ntype: api\nrequests:\n  - method: GET\n    url: "+slowSrv.URL+"/\n    assert: { status: 200 }\n"), 0644)

	run1Req := httptest.NewRequest(http.MethodPost, "/api/lite/run", bytes.NewBufferString(`{"project":"demo","case_id":"slow_api"}`))
	run1Req.Header.Set("X-Api-Key", "test-api-key-999")
	run1Rec := httptest.NewRecorder()
	hCap.ServeHTTP(run1Rec, run1Req)
	if run1Rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for first run, got %d: %s", run1Rec.Code, run1Rec.Body.String())
	}

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for slow API run to start")
	}

	run2Req := httptest.NewRequest(http.MethodPost, "/api/lite/run", bytes.NewBufferString(`{"project":"demo","case_id":"slow_api"}`))
	run2Req.Header.Set("X-Api-Key", "test-api-key-999")
	run2Rec := httptest.NewRecorder()
	hCap.ServeHTTP(run2Rec, run2Req)
	if run2Rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when concurrent run cap is reached, got %d", run2Rec.Code)
	}
}

func TestWebUI_DiskGuardAndDisableVideo(t *testing.T) {
	specsDir := t.TempDir()
	projDir := filepath.Join(specsDir, "demo")
	if err := os.MkdirAll(filepath.Join(projDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(projDir, "project.yaml"), []byte("name: demo\nbase_url: http://127.0.0.1:9999\nsafety:\n  allowed_hosts: [\"127.0.0.1\", \"localhost\"]\n"), 0644)
	_ = os.WriteFile(filepath.Join(projDir, "cases", "01_smoke.yaml"), []byte("id: smoke_1\nname: Smoke Check\nmodule: core\ntype: ui\nsteps:\n  - { action: goto, url: / }\n"), 0644)

	rs, err := runstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	oldTS := time.Now().Add(-9 * 24 * time.Hour)
	newTS := time.Now().Add(-2 * time.Hour)
	if err := rs.Save(&runstore.RunRecord{
		ID:          "expired-run",
		ProjectName: "demo",
		State:       agent.StateDone,
		CreatedAt:   oldTS,
		FinishedAt:  &oldTS,
	}); err != nil {
		t.Fatal(err)
	}
	if err := rs.Save(&runstore.RunRecord{
		ID:          "fresh-run",
		ProjectName: "demo",
		State:       agent.StateDone,
		CreatedAt:   newTS,
		FinishedAt:  &newTS,
	}); err != nil {
		t.Fatal(err)
	}

	h, err := NewHandlerWithOptions(specsDir, rs, nil, Options{
		APIKey:           "disk-key",
		DisableVideo:     true,
		MaxArtifactsMB:   1024,
		RunRetentionDays: 7,
		LockChromePath:   true,
		SandboxFiles:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Shutdown()

	// Startup retention sweep must immediately remove expired-run and keep fresh-run.
	if _, err := rs.Get("expired-run"); !os.IsNotExist(err) {
		t.Fatalf("expected expired-run pruned on startup, got err=%v", err)
	}
	if _, err := rs.Get("fresh-run"); err != nil {
		t.Fatalf("expected fresh-run retained on startup, got err=%v", err)
	}

	// /api/lite/session reports video_enabled=false and disk guard limits.
	sessReq := httptest.NewRequest(http.MethodGet, "/api/lite/session", nil)
	sessRec := httptest.NewRecorder()
	h.ServeHTTP(sessRec, sessReq)
	if sessRec.Code != http.StatusOK {
		t.Fatalf("session status: %d", sessRec.Code)
	}
	var sessResp struct {
		Capabilities struct {
			VideoEnabled     bool `json:"video_enabled"`
			MaxArtifactsMB   int  `json:"max_artifacts_mb"`
			RunRetentionDays int  `json:"run_retention_days"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(sessRec.Body.Bytes(), &sessResp); err != nil {
		t.Fatal(err)
	}
	if sessResp.Capabilities.VideoEnabled {
		t.Fatal("expected capabilities.video_enabled to be false")
	}
	if sessResp.Capabilities.MaxArtifactsMB != 1024 || sessResp.Capabilities.RunRetentionDays != 7 {
		t.Fatalf("unexpected capabilities storage limits: %+v", sessResp.Capabilities)
	}

	// /api/lite/doctor includes storage telemetry.
	docReq := httptest.NewRequest(http.MethodGet, "/api/lite/doctor", nil)
	docReq.Header.Set("X-Api-Key", "disk-key")
	docRec := httptest.NewRecorder()
	h.ServeHTTP(docRec, docReq)
	if docRec.Code != http.StatusOK {
		t.Fatalf("doctor status: %d body=%s", docRec.Code, docRec.Body.String())
	}
	var docResp map[string]any
	if err := json.Unmarshal(docRec.Body.Bytes(), &docResp); err != nil {
		t.Fatal(err)
	}
	storage, ok := docResp["storage"].(map[string]any)
	if !ok {
		t.Fatalf("expected storage object in doctor response, got %v", docResp)
	}
	if storage["video_enabled"] != false {
		t.Fatalf("expected storage.video_enabled=false, got %v", storage["video_enabled"])
	}
	if storage["run_retention_days"] != float64(7) || storage["max_artifacts_mb"] != float64(1024) {
		t.Fatalf("unexpected storage telemetry: %v", storage)
	}

	// buildRunRecord strips video: true when DisableVideo is enabled.
	rec := h.buildRunRecord(httptest.NewRequest(http.MethodPost, "/api/lite/run", nil), &resolvedProject{
		Config: h.loadProjectConfigForTest(t, projDir),
	}, nil, runRequest{Video: true})
	if rec.VideoEnabled {
		t.Fatal("expected VideoEnabled=false when DisableVideo is true")
	}
}

func (h *Handler) loadProjectConfigForTest(t *testing.T, projDir string) *spec.ProjectConfig {
	t.Helper()
	proj, err := spec.LoadProject(projDir)
	if err != nil {
		t.Fatal(err)
	}
	return proj
}
