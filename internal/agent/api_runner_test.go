package agent_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/spec"
)

func TestAPIRunner_RealHTTP_JWT_Cookie_Redaction_Assertions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/login":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["username"] != "admin" || body["password"] != "supersecret" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"invalid credentials"}`))
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "ci_session", Value: "sess-xyz", Path: "/"})
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok","data":{"token":"jwt-secret-999"}}`))

		case "/api/usulan":
			auth := r.Header.Get("Authorization")
			c, err := r.Cookie("ci_session")
			if auth != "Bearer jwt-secret-999" || err != nil || c.Value != "sess-xyz" {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":"forbidden"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok","items":[{"id":1,"judul":"Usulan A"},{"id":2,"judul":"Usulan B"}]}`))

		case "/api/cookie-only":
			c, err := r.Cookie("ui_sid")
			if err != nil || c.Value != "from-playwright" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"authenticated":true}`))

		case "/api/server-leak":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok","debug":"SQLSTATE[42P01]: Undefined table"}`))

		case "/api/fail500":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"boom"}`))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// Write mock storage_state.json for cookie_file auth test
	tmpDir := t.TempDir()
	stateFile := filepath.Join(tmpDir, "state.json")
	stateJSON := `{"cookies":[{"name":"ui_sid","value":"from-playwright","domain":"127.0.0.1","path":"/"}]}`
	if err := os.WriteFile(stateFile, []byte(stateJSON), 0644); err != nil {
		t.Fatal(err)
	}

	proj := spec.DefaultProjectConfig("api-test", srv.URL)
	proj.Safety = spec.SafetyConfig{
		AllowedHosts: []string{"127.0.0.1", "localhost"},
		DenyHosts:    []string{"10.15.36.191"},
	}

	runner := agent.NewNativeAPIRunner(agent.APIOptions{})

	t.Run("Pass_JWT_Cookie_Extract_Redaction", func(t *testing.T) {
		cases := []*spec.TestCaseSpec{{
			ID:   "api_happy",
			Name: "Login + Extract JWT + Reuse Cookie",
			Type: "api",
			Requests: []spec.APIRequestSpec{
				{
					Name:   "Login",
					Method: "POST",
					URL:    "/api/login",
					JSONBody: map[string]any{
						"username": "admin",
						"password": "supersecret",
					},
					Extract: map[string]spec.ExtractRule{
						"jwt": {From: "json", Path: "data.token"},
					},
					Assert: spec.APIAssertSpec{
						Status: spec.IntPtr(200),
						JSON: []spec.JSONAssert{
							{Path: "data.token", NotEmpty: true},
						},
					},
				},
				{
					Name:   "Get Usulan",
					Method: "GET",
					URL:    "/api/usulan",
					Auth:   &spec.APIAuthSpec{Type: "bearer", Token: "{{jwt}}"},
					Assert: spec.APIAssertSpec{
						Status:       spec.IntPtr(200),
						MaxLatencyMs: 2000,
						JSON: []spec.JSONAssert{
							{Path: "status", Equals: "ok"},
							{Path: "items", LenGte: spec.IntPtr(2)},
							{Path: "items.0.judul", Contains: "Usulan"},
						},
					},
				},
			},
		}}

		res, err := runner.RunSpecSuite(context.Background(), proj, cases)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Passed != 1 || res.Failed != 0 {
			t.Fatalf("expected 1 passed, 0 failed; got %+v", res)
		}
		// Verify secrets redacted in logs
		if len(res.APILogs) != 2 {
			t.Fatalf("expected 2 API logs, got %d", len(res.APILogs))
		}
		if strings.Contains(res.APILogs[0].RequestBody, "supersecret") {
			t.Fatalf("password leaked in RequestBody log: %s", res.APILogs[0].RequestBody)
		}
		if strings.Contains(res.APILogs[0].ResponseBody, "jwt-secret-999") {
			t.Fatalf("token leaked in ResponseBody log: %s", res.APILogs[0].ResponseBody)
		}
		if res.APILogs[1].RequestHeaders["Authorization"] != "[REDACTED]" {
			t.Fatalf("Authorization header not redacted: %+v", res.APILogs[1].RequestHeaders)
		}
	})

	t.Run("Pass_CookieFile_From_StorageState", func(t *testing.T) {
		cases := []*spec.TestCaseSpec{{
			ID:   "api_cookie_import",
			Name: "Reuse Playwright storage_state cookies",
			Type: "api",
			Requests: []spec.APIRequestSpec{{
				Method: "GET",
				URL:    "/api/cookie-only",
				Auth:   &spec.APIAuthSpec{Type: "cookie_file", StorageStatePath: stateFile},
				Assert: spec.APIAssertSpec{
					Status: spec.IntPtr(200),
					JSON:   []spec.JSONAssert{{Path: "authenticated", Equals: true}},
				},
			}},
		}}
		res, err := runner.RunSpecSuite(context.Background(), proj, cases)
		if err != nil || res.Failed != 0 {
			t.Fatalf("expected pass, got res=%+v err=%v", res, err)
		}
	})

	t.Run("Fail_ZeroFalseGreen_HTTP500_And_SQLSTATE_Leak", func(t *testing.T) {
		cases := []*spec.TestCaseSpec{
			{
				ID:   "api_500",
				Name: "Endpoint returns 500",
				Type: "api",
				Requests: []spec.APIRequestSpec{{
					Method: "GET",
					URL:    "/api/fail500",
				}},
			},
			{
				ID:   "api_leak",
				Name: "Endpoint returns 200 with SQLSTATE leak",
				Type: "api",
				Requests: []spec.APIRequestSpec{{
					Method: "GET",
					URL:    "/api/server-leak",
				}},
			},
		}
		res, err := runner.RunSpecSuite(context.Background(), proj, cases)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Passed != 0 || res.Failed != 2 {
			t.Fatalf("expected 0 passed, 2 failed; got %+v", res)
		}
	})

	t.Run("Fail_SafetyBlock_DenyHost", func(t *testing.T) {
		cases := []*spec.TestCaseSpec{{
			ID:   "api_blocked",
			Name: "Blocked external host",
			Type: "api",
			Requests: []spec.APIRequestSpec{{
				Method: "GET",
				URL:    "http://10.15.36.191:6432/secret",
			}},
		}}
		res, err := runner.RunSpecSuite(context.Background(), proj, cases)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Failed != 1 || !strings.Contains(res.Failures[0].Message, "safety block") {
			t.Fatalf("expected safety block failure, got %+v", res)
		}
	})

	t.Run("LegacyRun_InvalidContent_NeverFalseGreen", func(t *testing.T) {
		legacy := agent.NewAPIRunner()
		res, err := legacy.Run(context.Background(), []agent.TestFile{{Name: "bad.yaml", Content: "not valid api spec"}}, srv.URL)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.Failed != 1 || res.Passed != 0 {
			t.Fatalf("legacy invalid file must fail, got %+v", res)
		}
	})
}
