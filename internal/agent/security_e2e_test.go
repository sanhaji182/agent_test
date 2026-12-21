package agent_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/spec"
)

func TestSecurity_APIRunner_BlocksCookieFileEscape_And_GlobalDeny(t *testing.T) {
	projDir := t.TempDir()
	outsideDir := t.TempDir()
	outsideJSON := filepath.Join(outsideDir, "stolen.json")
	_ = os.WriteFile(outsideJSON, []byte(`{"cookies":[{"name":"sid","value":"secret","domain":"127.0.0.1","path":"/"}]}`), 0600)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	proj := spec.DefaultProjectConfig("api-sec", srv.URL)
	proj.Dir = projDir
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}

	ar := agent.NewNativeAPIRunner(agent.APIOptions{
		SandboxFiles:    true,
		GlobalDenyHosts: []string{"denied.internal"},
	})

	// 1. cookie_file outside .auth must be blocked
	res, err := ar.RunSpecSuite(context.Background(), proj, []*spec.TestCaseSpec{
		{
			ID:   "escape_cookie",
			Name: "Escape cookie file",
			Type: "api",
			Requests: []spec.APIRequestSpec{
				{
					Method: "GET",
					URL:    "/health",
					Auth:   &spec.APIAuthSpec{Type: "cookie_file", StorageStatePath: outsideJSON},
					Assert: spec.APIAssertSpec{Status: spec.IntPtr(200)},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected runner err: %v", err)
	}
	if res.Failed != 1 || res.Passed != 0 {
		t.Fatalf("expected cookie_file outside .auth to fail, got %+v", res)
	}

	// 2. GlobalDenyHosts blocks 127.0.0.1 even if project allows it
	arDeny := agent.NewNativeAPIRunner(agent.APIOptions{
		SandboxFiles:    true,
		GlobalDenyHosts: []string{"127.0.0.1"},
	})
	resDeny, err := arDeny.RunSpecSuite(context.Background(), proj, []*spec.TestCaseSpec{
		{
			ID:   "global_deny",
			Name: "Denied host",
			Type: "api",
			Requests: []spec.APIRequestSpec{
				{Method: "GET", URL: srv.URL + "/health", Assert: spec.APIAssertSpec{Status: spec.IntPtr(200)}},
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected runner err: %v", err)
	}
	if resDeny.Failed != 1 {
		t.Fatalf("expected GlobalDenyHosts to fail API request, got %+v", resDeny)
	}
}

func TestSecurity_Playwright_Sandbox_EnvScrub_ChromeLock_And_SSRF(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome security E2E test in short mode")
	}

	var mu sync.Mutex
	submittedVal := ""

	deniedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<h1>Secret Internal Service</h1>"))
	}))
	defer deniedSrv.Close()

	appSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/form":
			if r.Method == http.MethodPost {
				b, _ := io.ReadAll(r.Body)
				mu.Lock()
				submittedVal = string(b)
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true}`))
				return
			}
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>
				<input id="tok" name="tok" type="text" />
				<button id="send" onclick="fetch('/form',{method:'POST',body:document.getElementById('tok').value})">Send</button>
				<input id="up" type="file" />
				<a id="dl" href="/download">Download</a>
			</body></html>`))
		case "/download":
			w.Header().Set("Content-Disposition", `attachment; filename="report.txt"`)
			_, _ = w.Write([]byte("ok-download"))
		case "/redir":
			// Server-side 302 redirect to localhost while project only allows 127.0.0.1 (localhost denied by GlobalDenyHosts)
			http.Redirect(w, r, strings.Replace(deniedSrv.URL, "127.0.0.1", "localhost", 1), http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer appSrv.Close()

	projDir := t.TempDir()
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	_ = os.WriteFile(outsideFile, []byte("top-secret-host-file"), 0600)

	proj := spec.DefaultProjectConfig("pw-sec", appSrv.URL)
	proj.Dir = projDir
	proj.Browser.ExecutablePath = "/nonexistent/evil-chrome-binary"
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1"}}

	t.Setenv("JWT_SECRET", "sentinel-reserved-server-secret")

	runner := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
		Headless:                true,
		IgnoreProjectChromePath: true,
		SandboxFiles:            true,
		GlobalDenyHosts:         []string{"localhost", "169.254.169.254"},
		ArtifactsDir:            t.TempDir(),
		StrictMode:              true,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 1. IgnoreProjectChromePath + JWT_SECRET scrubbing in worker env
	resEnv, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{
		{
			ID:   "env_scrub",
			Name: "Env scrub & chrome lock",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/form"},
				{Action: "fill", Selector: "#tok", Value: "val:${JWT_SECRET}"},
				{Action: "click", Selector: "#send"},
				{Action: "wait", Ms: 150},
			},
		},
	})
	if err != nil {
		t.Fatalf("expected IgnoreProjectChromePath to bypass evil binary path, got err: %v", err)
	}
	if resEnv.Failed != 0 || resEnv.Passed != 1 {
		t.Fatalf("expected env_scrub case to pass, got %+v", resEnv)
	}
	mu.Lock()
	gotSubmitted := submittedVal
	mu.Unlock()
	if gotSubmitted != "val:" {
		t.Fatalf("expected JWT_SECRET to be scrubbed from worker env (got unexpected length %d)", len(gotSubmitted))
	}

	// 2. Pre-flight URL guard rejects file:// and metadata IPs before Chrome even launches
	preflightBad := []*spec.TestCaseSpec{
		{
			ID: "bad_file_scheme", Name: "Block file:// scheme", Type: "ui",
			Steps: []spec.Step{{Action: "goto", URL: "file:///etc/passwd"}},
		},
		{
			ID: "bad_metadata", Name: "Block 169.254.169.254", Type: "ui",
			Steps: []spec.Step{{Action: "goto", URL: "http://169.254.169.254/latest/meta-data/"}},
		},
	}
	for _, tc := range preflightBad {
		if _, pErr := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tc}); pErr == nil {
			t.Fatalf("expected pre-flight URL guard to reject case %q, got nil", tc.ID)
		}
	}

	// 3. Runtime Chrome sandbox blocks upload outside projectDir, save_auth_state outside .auth, download save_path escape, and 302 redirect to denied host
	badCases := []*spec.TestCaseSpec{
		{
			ID: "bad_upload", Name: "Upload outside project", Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/form"},
				{Action: "upload", Selector: "#up", Value: outsideFile},
			},
		},
		{
			ID: "bad_auth_state", Name: "Save auth state outside .auth", Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/form"},
				{Action: "save_auth_state", Value: filepath.Join(outsideDir, "auth.json")},
			},
		},
		{
			ID: "bad_download", Name: "Download outside artifacts", Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/form"},
				{Action: "expect_download", Selector: "#dl", Download: &spec.DownloadExpectation{SavePath: filepath.Join(outsideDir, "dl.txt")}},
			},
		},
		{
			ID: "bad_redirect", Name: "Block 302 redirect to denied host", Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/redir"},
			},
		},
	}

	resBad, err := runner.RunSpecSuite(ctx, proj, badCases)
	if err != nil {
		t.Fatalf("unexpected runner fatal err: %v", err)
	}
	if resBad.Passed != 0 || resBad.Failed != len(badCases) {
		t.Fatalf("expected ALL %d bad security cases to fail (Passed=%d Failed=%d): %+v", len(badCases), resBad.Passed, resBad.Failed, resBad.Cases)
	}
}
