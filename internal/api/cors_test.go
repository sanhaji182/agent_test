package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func runCORS(t *testing.T, allowedOrigins, requestOrigin, method string) *httptest.ResponseRecorder {
	t.Helper()
	handler := newCORSMiddleware(allowedOrigins)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(method, "/api/v1/health", nil)
	if requestOrigin != "" {
		req.Header.Set("Origin", requestOrigin)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestCORS_EmptyDisablesCrossOriginAndStarDisablesCredentials(t *testing.T) {
	// Empty CORS_ALLOWED_ORIGINS: strict same-origin (no ACAO or ACAC echoed)
	recEmpty := runCORS(t, "", "https://evil.example.com", http.MethodGet)
	if got := recEmpty.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("empty allowlist must not emit ACAO, got %q", got)
	}
	if recEmpty.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatal("empty allowlist must not allow credentials")
	}

	// Wildcard "*": ACAO * without Allow-Credentials
	recStar := runCORS(t, "*", "https://evil.example.com", http.MethodGet)
	if got := recStar.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("wildcard '*' must emit ACAO=*, got %q", got)
	}
	if recStar.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatal("wildcard '*' must never emit Allow-Credentials: true")
	}
}

func TestCORS_AllowlistedOriginEchoed(t *testing.T) {
	rec := runCORS(t, "https://app.example.com, https://staging.example.com", "https://app.example.com", http.MethodGet)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Fatalf("expected origin echoed, got %q", got)
	}
	if rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatal("allowlisted origin should allow credentials")
	}
	if rec.Header().Get("Vary") != "Origin" {
		t.Fatalf("expected Vary: Origin, got %q", rec.Header().Get("Vary"))
	}
}

func TestCORS_UnlistedOriginNotEchoed(t *testing.T) {
	rec := runCORS(t, "https://app.example.com", "https://evil.example.com", http.MethodGet)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unlisted origin must not get ACAO header, got %q", got)
	}
	// Request itself still succeeds (CORS is browser-enforced).
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCORS_CaseAndTrailingSlashInsensitive(t *testing.T) {
	rec := runCORS(t, "https://App.Example.com/", "https://app.example.com", http.MethodGet)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Fatalf("expected normalized match, got %q", got)
	}
}

func TestCORS_PreflightShortCircuits(t *testing.T) {
	rec := runCORS(t, "https://app.example.com", "https://app.example.com", http.MethodOptions)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for OPTIONS, got %d", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Methods") == "" {
		t.Fatal("preflight should include allowed methods")
	}
}
