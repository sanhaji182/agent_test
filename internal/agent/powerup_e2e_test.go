package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/spec"
)

func TestHTTPGuardCapturesRedactedPayload(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome HTTP payload guard test in short mode")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body>
			<button id="btnErr">Trigger Save 500</button>
			<script>
				document.getElementById('btnErr').addEventListener('click', function () {
					fetch('/api/save', {
						method: 'POST',
						headers: { 'Content-Type': 'application/json' },
						body: JSON.stringify({ nama: 'Paket Uji', password: 'secret_should_redact' })
					});
				});
			</script>
		</body></html>`))
	})
	mux.HandleFunc("/api/save", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"DB_FAIL","detail":"constraint violation on kode_paket","token":"tok_hide"}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	proj := spec.DefaultProjectConfig("payload-guard", srv.URL)
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
	runner := NewNativePlaywrightRunner(PlaywrightOptions{
		Headless:     true,
		ArtifactsDir: filepath.Join(t.TempDir(), "artifacts"),
		StrictMode:   true,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{{
		ID:   "http_500_payload",
		Name: "HTTP 500 Captures Redacted Payload",
		Type: "ui",
		Steps: []spec.Step{
			{Action: "goto", URL: "/page"},
			{Action: "click", Selector: "#btnErr"},
			{Action: "wait", Ms: 200},
		},
	}})
	if err != nil {
		t.Fatalf("RunSpecSuite: %v", err)
	}
	if res.Failed != 1 || len(res.GuardViolations) == 0 {
		t.Fatalf("expected failure + http_error violation, got %+v", res)
	}
	gv := res.GuardViolations[0]
	if gv.Category != "http_error" || gv.Method != "POST" || gv.Status != 500 {
		t.Fatalf("unexpected guard metadata: %+v", gv)
	}
	if strings.Contains(gv.RequestBody, "secret_should_redact") || !strings.Contains(gv.RequestBody, "[REDACTED]") {
		t.Fatalf("request body not properly redacted: %q", gv.RequestBody)
	}
	if !strings.Contains(gv.ResponseBody, "constraint violation") || strings.Contains(gv.ResponseBody, "tok_hide") {
		t.Fatalf("response body missing detail or leaked token: %q", gv.ResponseBody)
	}
}

func TestUnifiedSuite_UIAndAPI_VariableHandoff_And_Dataset(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome unified suite handoff test in short mode")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/ui-create", func(w http.ResponseWriter, r *http.Request) {
		pkg := r.URL.Query().Get("pkg")
		if pkg == "" {
			pkg = "PKT-101"
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!DOCTYPE html><html><body><span id="pkgCode">%s</span></body></html>`, pkg)
	})
	mux.HandleFunc("/api/verify", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"code":"%s","status":"VALIDATED"}`, code)
	})
	mux.HandleFunc("/ui-confirm", func(w http.ResponseWriter, r *http.Request) {
		st := r.URL.Query().Get("status")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!DOCTYPE html><html><body><div id="finalStatus">%s</div></body></html>`, st)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	proj := spec.DefaultProjectConfig("unified-handoff", srv.URL)
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}

	cases := []*spec.TestCaseSpec{
		{
			ID:     "step1_ui",
			Name:   "Create & Extract Code",
			Module: "ep",
			Type:   "ui",
			Dataset: []map[string]string{
				{"_name": "Row 1", "in_pkg": "PKT-9001"},
			},
			Steps: []spec.Step{
				{Action: "goto", URL: "/ui-create?pkg={{in_pkg}}"},
				{Action: "extract_text", Selector: "#pkgCode", SaveAs: "created_code"},
				{Action: "assert_text", Selector: "#pkgCode", Contains: "PKT-9001"},
			},
		},
		{
			ID:         "step2_api",
			Name:       "Verify via API",
			Module:     "ep",
			Type:       "api",
			ExportVars: []string{"verified_status"},
			Requests: []spec.APIRequestSpec{{
				Method: "GET",
				URL:    "/api/verify?code={{created_code}}",
				Extract: map[string]spec.ExtractRule{
					"verified_status": {From: "json", Path: "status"},
				},
				Assert: spec.APIAssertSpec{
					Status: spec.IntPtr(200),
					JSON:   []spec.JSONAssert{{Path: "code", Equals: "{{created_code}}"}},
				},
			}},
		},
		{
			ID:     "step3_ui",
			Name:   "Confirm API Result in UI",
			Module: "ep",
			Type:   "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/ui-confirm?status={{verified_status}}"},
				{Action: "assert_text", Selector: "#finalStatus", Contains: "VALIDATED"},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	res, err := ExecuteUnifiedSuite(ctx, proj, cases, UnifiedSuiteOptions{
		AllCases: cases,
		Playwright: PlaywrightOptions{
			Headless:       true,
			ArtifactsDir:   filepath.Join(t.TempDir(), "artifacts"),
			ScreenshotMode: "evidence",
			StrictMode:     true,
		},
	})
	if err != nil {
		t.Fatalf("ExecuteUnifiedSuite: %v", err)
	}
	if res.Failed != 0 || res.Passed != 3 || len(res.Cases) != 3 {
		t.Fatalf("expected 3/3 passed in UI->API->UI suite, got %+v", res)
	}
	if res.Cases[0].ID != "step1_ui__row1" || res.Cases[0].AssertionCount != 1 {
		t.Fatalf("expected expanded dataset case ID step1_ui__row1 with 1 assertion, got %+v", res.Cases[0])
	}
	// Ensure ExportedVars is never leaked into serialized run JSON
	b, _ := json.Marshal(res)
	if strings.Contains(string(b), "exported_vars") || strings.Contains(string(b), "ExportedVars") {
		t.Fatalf("RunResult JSON must omit ExportedVars, got %s", string(b))
	}
}

func TestFallbackSelector_WhenPrimaryMissing(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome fallback selector test in short mode")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/fb", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body>
			<button id="btnFallback" onclick="document.getElementById('out').textContent='Saved via fallback'">Simpan</button>
			<div id="out">Idle</div>
		</body></html>`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	proj := spec.DefaultProjectConfig("fallback-test", srv.URL)
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
	runner := NewNativePlaywrightRunner(PlaywrightOptions{
		Headless:     true,
		ArtifactsDir: filepath.Join(t.TempDir(), "artifacts"),
		StrictMode:   true,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{{
		ID:   "fallback_click",
		Name: "Fallback Selector Resolution",
		Type: "ui",
		Steps: []spec.Step{
			{Action: "goto", URL: "/fb"},
			{Action: "click", Selector: "#oldMissingId", Fallbacks: []string{"#btnFallback"}, TimeoutMs: 1200},
			{Action: "assert_text", Selector: "#out", Contains: "Saved via fallback"},
		},
	}})
	if err != nil {
		t.Fatalf("RunSpecSuite: %v", err)
	}
	if res.Failed != 0 || res.Passed != 1 {
		t.Fatalf("expected fallback pass, got %+v", res)
	}
	if res.Cases[0].Steps[1].UsedFallback != "#btnFallback" {
		t.Fatalf("expected UsedFallback=#btnFallback, got %+v", res.Cases[0].Steps[1])
	}
}
