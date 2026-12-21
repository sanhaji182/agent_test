package api_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-go-golems/gotest-agent/internal/api"
	"github.com/go-go-golems/gotest-agent/internal/auth"
	"github.com/go-go-golems/gotest-agent/internal/config"
	"github.com/go-go-golems/gotest-agent/internal/db"
)

func TestServer_AdminPasswordProtectsLiteAndV1AndMetrics_And_SpecSandbox(t *testing.T) {
	specsDir := t.TempDir()
	projDir := filepath.Join(specsDir, "demo")
	_ = os.MkdirAll(filepath.Join(projDir, "cases"), 0755)
	_ = os.WriteFile(filepath.Join(projDir, "project.yaml"), []byte("name: demo\nbase_url: http://127.0.0.1:9999\nsafety:\n  allowed_hosts: [\"127.0.0.1\"]\n"), 0644)
	_ = os.WriteFile(filepath.Join(projDir, ".env.local"), []byte("SECRET=nope\n"), 0600)

	outsideDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(outsideDir, "outside.yaml"), []byte("id: out\n"), 0600)

	srv := api.NewServer(&config.Config{
		Mode:              "lite",
		SpecsDir:          specsDir,
		ArtifactsDir:      t.TempDir(),
		AdminEmail:        "admin@asisten.digital",
		AdminPassword:     "ServerPass!999",
		ReadOnly:          true,
		MaxConcurrentRuns: 2,
	}, db.NewMemoryStore(), nil)
	defer srv.Shutdown()

	// Public /health and /api/lite/session return 200
	if w := get(srv, "/health"); w.Code != http.StatusOK {
		t.Fatalf("expected /health 200, got %d", w.Code)
	}
	if w := get(srv, "/api/lite/session"); w.Code != http.StatusOK {
		t.Fatalf("expected /api/lite/session 200, got %d", w.Code)
	}

	// Protected routes must reject unauthenticated requests (even without APIKey set)
	for _, p := range []string{"/api/lite/projects", "/api/v1/runs", "/api/v1/stream", "/metrics"} {
		if w := get(srv, p); w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 on %s without auth, got %d", p, w.Code)
		}
	}

	// Authenticate via /api/lite/session/login cookie -> works across both /api/lite/* and /api/v1/*
	loginReq := httptest.NewRequest(http.MethodPost, "/api/lite/session/login", strings.NewReader(`{"email":"admin@asisten.digital","password":"ServerPass!999"}`))
	loginRec := httptest.NewRecorder()
	srv.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on session login, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie")
	}

	for _, p := range []string{"/api/lite/projects", "/api/v1/runs", "/metrics"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		req.AddCookie(cookies[0])
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on %s with session cookie, got %d", p, rec.Code)
		}
	}

	// /api/v1/specs/run rejects path traversal, dotfiles, and inline yaml in ReadOnly mode
	for _, body := range []string{
		`{"spec_path":"` + filepath.Join(outsideDir, "outside.yaml") + `"}`,
		`{"spec_path":"demo/.env.local"}`,
		`{"project":"` + outsideDir + `"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/specs/run", strings.NewReader(body))
		req.AddCookie(cookies[0])
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 on sandbox violation %s, got %d: %s", body, rec.Code, rec.Body.String())
		}
	}

	roReq := httptest.NewRequest(http.MethodPost, "/api/v1/specs/run", strings.NewReader(`{"yaml":"id: x\nsteps:\n  - action: wait\n"}`))
	roReq.AddCookie(cookies[0])
	roRec := httptest.NewRecorder()
	srv.ServeHTTP(roRec, roReq)
	if roRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for inline yaml in ReadOnly mode, got %d", roRec.Code)
	}
}

func TestServer_MultiUser_LocksV1AndMetricsToAdmin_AndRevokesToken(t *testing.T) {
	srv := api.NewServer(&config.Config{
		Mode:                "lite",
		MultiUser:           true,
		DatabaseURLExplicit: true,
		SpecsDir:            t.TempDir(),
		ProjectsDir:         t.TempDir(),
		ArtifactsDir:        t.TempDir(),
		AdminEmail:          "admin@team.local",
		AdminPassword:       "AdminStrong!123",
		APIKey:              "global-ci-admin-key",
		MaxConcurrentRuns:   2,
	}, db.NewMemoryStore(), nil)
	defer srv.Shutdown()

	// Admin logs in via session login -> accesses /api/lite/admin/users, /api/v1/runs, /metrics
	admLogin := httptest.NewRequest(http.MethodPost, "/api/lite/session/login", strings.NewReader(`{"email":"admin@team.local","password":"AdminStrong!123"}`))
	admRec := httptest.NewRecorder()
	srv.ServeHTTP(admRec, admLogin)
	if admRec.Code != http.StatusOK {
		t.Fatalf("expected admin login 200, got %d: %s", admRec.Code, admRec.Body.String())
	}
	admCookie := admRec.Result().Cookies()[0]

	for _, path := range []string{"/api/v1/runs", "/metrics", "/api/lite/admin/users"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(admCookie)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected admin 200 on %s, got %d: %s", path, rec.Code, rec.Body.String())
		}
	}

	// Admin creates member user
	cuReq := httptest.NewRequest(http.MethodPost, "/api/lite/admin/users", strings.NewReader(`{"email":"m1@team.local","name":"M1","password":"TempPass!123","role":"member"}`))
	cuReq.AddCookie(admCookie)
	cuRec := httptest.NewRecorder()
	srv.ServeHTTP(cuRec, cuReq)
	if cuRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating member, got %d: %s", cuRec.Code, cuRec.Body.String())
	}

	// Member logs in -> must change password first, and is denied legacy /api/v1/* & /metrics with 403
	mLogin := httptest.NewRequest(http.MethodPost, "/api/lite/session/login", strings.NewReader(`{"email":"m1@team.local","password":"TempPass!123"}`))
	mRec := httptest.NewRecorder()
	srv.ServeHTTP(mRec, mLogin)
	if mRec.Code != http.StatusOK {
		t.Fatalf("expected member login 200, got %d", mRec.Code)
	}
	mCookie := mRec.Result().Cookies()[0]

	// Change password via /api/lite/account/password -> gets fresh cookie
	pwReq := httptest.NewRequest(http.MethodPost, "/api/lite/account/password", strings.NewReader(`{"current_password":"TempPass!123","new_password":"MemberStrong!999"}`))
	pwReq.AddCookie(mCookie)
	pwRec := httptest.NewRecorder()
	srv.ServeHTTP(pwRec, pwReq)
	if pwRec.Code != http.StatusOK {
		t.Fatalf("expected 200 changing password, got %d: %s", pwRec.Code, pwRec.Body.String())
	}
	newMCookie := pwRec.Result().Cookies()[0]

	// Old token must fail with 401 on /api/v1/runs and /api/lite/projects
	oldV1Req := httptest.NewRequest(http.MethodGet, "/api/v1/runs", nil)
	oldV1Req.AddCookie(mCookie)
	oldV1Rec := httptest.NewRecorder()
	srv.ServeHTTP(oldV1Rec, oldV1Req)
	if oldV1Rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old JWT rejected with 401 after password change, got %d", oldV1Rec.Code)
	}

	// New member cookie gets 403 on legacy v1/metrics/videos
	for _, path := range []string{"/api/v1/runs", "/api/v1/stream", "/metrics", "/videos/a.webm"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(newMCookie)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for member role %s on %s, got %d", auth.RoleMember, path, rec.Code)
		}
	}

	// Global APIKey still gets 200 on /api/v1/runs & /metrics
	keyReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	keyReq.Header.Set("X-Api-Key", "global-ci-admin-key")
	keyRec := httptest.NewRecorder()
	srv.ServeHTTP(keyRec, keyReq)
	if keyRec.Code != http.StatusOK {
		t.Fatalf("expected global admin X-Api-Key 200 on /metrics, got %d", keyRec.Code)
	}
}
