package webui

import (
	"context"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/auth"
	"github.com/go-go-golems/gotest-agent/internal/runstore"
	"github.com/go-go-golems/gotest-agent/internal/spec"
	"github.com/go-go-golems/gotest-agent/internal/workspace"
)

func TestWebUI_RealChrome_ZeroConsoleErrors_NavigationAndDarkMode(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome WebUI render test in short mode")
	}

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
	h, err := NewHandler(specsDir, rs, nil)
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(h)
	defer srv.Close()

	proj := spec.DefaultProjectConfig("webui-self-test", srv.URL)
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}

	tc := &spec.TestCaseSpec{
		ID:   "webui_navigation_and_theme",
		Name: "Navigate all redesigned GoTest Studio views without JS/HTTP errors",
		Type: "ui",
		Steps: []spec.Step{
			{Action: "goto", URL: "/"},
			{Action: "assert_visible", Selector: "aside.sidebar"},
			{Action: "assert_text", Selector: ".brand-name", Contains: "GoTest"},
			{Action: "assert_text", Selector: "h1.page-title", Contains: "QA Overview"},
			{Action: "assert_text", Selector: "#view-root", Contains: "4 Passive Safety Guards"},
			{Action: "click", Selector: "#btn-cmdk"},
			{Action: "assert_visible", Selector: "#cmdk-modal"},
			{Action: "assert_text", Selector: "#cmdk-list", Contains: "Smoke Check"},
			{Action: "click", Selector: ".cmdk-item[data-cmdk-idx='0']"},
			{Action: "click", Selector: "a[data-route='tests']"},
			{Action: "assert_text", Selector: "h1.page-title", Contains: "Test Library"},
			{Action: "assert_text", Selector: "#view-root", Contains: "Smoke Check"},
			{Action: "click", Selector: "a[data-route='runs']"},
			{Action: "assert_text", Selector: "h1.page-title", Contains: "Test Runs"},
			{Action: "click", Selector: "a[data-route='projects']"},
			{Action: "assert_text", Selector: "h1.page-title", Contains: "Projects & Roles"},
			{Action: "click", Selector: "a[data-route='recorder']"},
			{Action: "assert_text", Selector: "h1.page-title", Contains: "Record New Flow"},
			{Action: "assert_visible", Selector: "#rec-auth-profile"},
			{Action: "click", Selector: "a[data-route='doctor']"},
			{Action: "assert_text", Selector: "h1.page-title", Contains: "System Status"},
			{Action: "click", Selector: "#btn-theme-toggle"},
			{Action: "click", Selector: "#btn-theme-toggle"},
			{Action: "click", Selector: "a[data-route='overview']"},
			{Action: "assert_visible", Selector: "#view-root"},
		},
	}

	runner := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
		Headless:     true,
		ArtifactsDir: t.TempDir(),
		StrictMode:   true,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tc})
	if err != nil {
		t.Fatalf("Playwright render check failed: %v", err)
	}
	if res.Failed != 0 || res.Passed != 1 || len(res.GuardViolations) > 0 {
		t.Fatalf("WebUI render check failed (must have 0 console/page/http errors): %+v", res)
	}
}

func TestWebUI_RealChrome_FlowBuilder_And_RunFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome Flow Builder test in short mode")
	}

	specsDir := t.TempDir()
	projDir := filepath.Join(specsDir, "demo")
	if err := os.MkdirAll(filepath.Join(projDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	projYAML := `name: demo
base_url: http://127.0.0.1:9999
safety:
  allowed_hosts: ["127.0.0.1", "localhost"]
auth_profiles:
  ppk:
    storage_state: .auth/ppk.json
    steps: []
  pokja:
    storage_state: .auth/pokja.json
    steps: []
`
	if err := os.WriteFile(filepath.Join(projDir, "project.yaml"), []byte(projYAML), 0644); err != nil {
		t.Fatal(err)
	}
	casesYAML := `cases:
  - id: multi_role_flow
    name: Estafet PPK ke Pokja
    module: ep2027
    type: ui
    auth_profile: ppk
    expected_result: Semua role berhasil memproses paket.
    steps:
      - { name: "Buka daftar PPK", action: goto, url: "/ppk/pengadaan", capture: true }
      - { name: "Estafet ke Pokja", action: switch_auth, profile: pokja }
      - { name: "Klik Simpan", action: click, selector: "text=Simpan" }
      - { name: "Pastikan tersimpan", action: assert_text, selector: "body", contains: "Sukses" }
  - id: api_health_flow
    name: API Cek Kesehatan
    module: api
    type: api
    expected_result: Endpoint status 200 OK
    requests:
      - name: GET /health
        method: GET
        url: /health
        assert:
          status: 200
          json:
            - { path: "status", equals: "ok" }
`
	if err := os.WriteFile(filepath.Join(projDir, "cases", "01_flows.yaml"), []byte(casesYAML), 0644); err != nil {
		t.Fatal(err)
	}

	rs, err := runstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	artDir, err := rs.ArtifactsDir("run-visual-1")
	if err != nil {
		t.Fatal(err)
	}
	shotFile, err := os.Create(filepath.Join(artDir, "step1.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(shotFile, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	_ = shotFile.Close()

	now := time.Now()
	if err := rs.Save(&runstore.RunRecord{
		ID:          "run-visual-1",
		ProjectName: "demo",
		Mode:        "headless",
		State:       agent.StateFailed,
		CaseIDs:     []string{"multi_role_flow"},
		CreatedAt:   now.Add(-5 * time.Second),
		FinishedAt:  &now,
		Result: &agent.RunResult{
			Passed: 0,
			Failed: 1,
			Total:  1,
			Cases: []agent.CaseResult{
				{
					ID:     "multi_role_flow",
					Name:   "Estafet PPK ke Pokja",
					Type:   "ui",
					Status: "failed",
					Error:  "Tombol tidak ditemukan",
					Steps: []agent.StepResult{
						{Index: 1, Name: "Buka daftar PPK", Action: "goto", Target: "/ppk/pengadaan", Status: "passed", DurationMs: 120, Screenshot: "step1.png"},
						{Index: 2, Name: "Estafet ke Pokja", Action: "switch_auth", Target: "pokja", Status: "failed", DurationMs: 45, Error: "Tombol tidak ditemukan"},
					},
				},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	h, err := NewHandler(specsDir, rs, nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	proj := spec.DefaultProjectConfig("webui-flow-e2e", srv.URL)
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}

	tc := &spec.TestCaseSpec{
		ID:   "webui_flow_builder_and_run_flow",
		Name: "Exercise Visual Flow Builder and Run Flow in real Chrome with 0 errors",
		Type: "ui",
		Steps: []spec.Step{
			{Action: "goto", URL: "/#/tests"},
			{Action: "assert_visible", Selector: "#btn-new-flow"},
			{Action: "assert_visible", Selector: "[data-del-case='multi_role_flow']"},
			{Action: "click", Selector: "[data-flow='multi_role_flow']"},
			{Action: "assert_visible", Selector: "#flow-canvas-host"},
			{Action: "assert_visible", Selector: ".flow-node-start"},
			{Action: "assert_visible", Selector: ".flow-node-role"},
			{Action: "assert_visible", Selector: ".flow-insert-btn"},
			{Action: "assert_visible", Selector: "#flow-inspector"},
			{Action: "click", Selector: ".flow-node[data-idx='1']"},
			{Action: "fill", Selector: "#fi-step-name", Value: "Pindah ke Pokja Baru"},
			{Action: "assert_visible", Selector: "#flow-dirty-pill"},
			{Action: "click", Selector: "#flow-btn-save"},
			{Action: "assert_text", Selector: "#flow-btn-save", Contains: "Saved"},
			{Action: "click", Selector: ".flow-insert-btn[data-insert='1']"},
			{Action: "assert_visible", Selector: "#fm-rec-start"},
			{Action: "click", Selector: "[data-pick-action='assert_text']"},
			{Action: "assert_visible", Selector: "#fi-step-contains"},
			{Action: "click", Selector: "#flow-btn-revert"},
			{Action: "select", Selector: "#flow-case-select", Value: "api_health_flow"},
			{Action: "assert_visible", Selector: ".flow-node.cat-api"},
			{Action: "assert_visible", Selector: "#fi-req-method"},
			{Action: "assert_visible", Selector: "#fi-add-json-rule"},
			{Action: "click", Selector: "#flow-btn-new"},
			{Action: "fill", Selector: "#fc-name", Value: "Cek Alur QA Baru"},
			{Action: "click", Selector: "#fc-submit"},
			{Action: "assert_text", Selector: ".flow-node-start", Contains: "Cek Alur QA Baru"},
			{Action: "scroll", Y: 300},
			{Action: "click", Selector: "#flow-btn-del"},
			{Action: "assert_visible", Selector: "#fd-confirm"},
			{Action: "click", Selector: "#fd-confirm"},
			{Action: "assert_visible", Selector: "#flow-canvas-host"},
			{Action: "goto", URL: "/#/runs/run-visual-1"},
			{Action: "assert_visible", Selector: ".run-flow-canvas"},
			{Action: "assert_visible", Selector: ".run-flow-node.pass"},
			{Action: "assert_visible", Selector: ".run-flow-node.fail"},
			{Action: "assert_visible", Selector: ".run-flow-thumb"},
			{Action: "assert_visible", Selector: ".run-flow-node.skipped"},
			{Action: "click", Selector: "[data-step-view='list']"},
			{Action: "assert_visible", Selector: ".list-card"},
			{Action: "click", Selector: "[data-step-view='flow']"},
			{Action: "assert_visible", Selector: ".run-flow-canvas"},
			{Action: "click", Selector: "#rd-edit-flow"},
			{Action: "assert_visible", Selector: "#flow-canvas-host"},
			{Action: "click", Selector: "#btn-theme-toggle"},
			{Action: "click", Selector: "#btn-theme-toggle"},
			{Action: "assert_no_dom_errors"},
		},
	}

	runner := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
		Headless:     true,
		ArtifactsDir: t.TempDir(),
		StrictMode:   true,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tc})
	if err != nil {
		t.Fatalf("Playwright Flow Builder check failed: %v", err)
	}
	if res.Failed != 0 || res.Passed != 1 || len(res.GuardViolations) > 0 {
		t.Fatalf("Flow Builder real Chrome check failed (must have 0 console/page/http errors): %+v", res)
	}
}

func TestWebUI_RealChrome_Suites_Combination(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome Suites test in short mode")
	}

	specsDir := t.TempDir()
	projDir := filepath.Join(specsDir, "demo")
	if err := os.MkdirAll(filepath.Join(projDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(projDir, "project.yaml"), []byte("name: demo\nbase_url: http://127.0.0.1:9999\nsafety:\n  allowed_hosts: [\"127.0.0.1\", \"localhost\"]\n"), 0644)
	_ = os.WriteFile(filepath.Join(projDir, "cases", "01_alpha.yaml"), []byte("id: case_alpha\nname: Alur Pertama\nmodule: ppk\ntype: ui\nsteps:\n  - { action: goto, url: /a }\n"), 0644)
	_ = os.WriteFile(filepath.Join(projDir, "cases", "02_beta.yaml"), []byte("id: case_beta\nname: Alur Kedua\nmodule: pokja\ntype: ui\nsteps:\n  - { action: goto, url: /b }\n"), 0644)

	alphaDir := filepath.Join(specsDir, "alpha_other")
	_ = os.MkdirAll(filepath.Join(alphaDir, "cases"), 0755)
	_ = os.WriteFile(filepath.Join(alphaDir, "project.yaml"), []byte("name: alpha_other\nbase_url: http://127.0.0.1:9999\n"), 0644)
	_ = os.WriteFile(filepath.Join(alphaDir, "cases", "01_other.yaml"), []byte("id: other_case\nname: Other\ntype: ui\nsteps:\n  - { action: goto, url: / }\n"), 0644)

	rs, err := runstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(specsDir, rs, nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	proj := spec.DefaultProjectConfig("webui-suites-e2e", srv.URL)
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}

	tc := &spec.TestCaseSpec{
		ID:   "webui_suites_combination",
		Name: "Exercise Kombinasi Alur creation, reordering, Test Library checkboxes, and deletion in real Chrome",
		Type: "ui",
		Steps: []spec.Step{
			{Action: "goto", URL: "/#/suites"},
			{Action: "select", Selector: "#global-project-select", Value: "demo"},
			{Action: "reload"},
			{Action: "assert_text", Selector: "#view-root", Contains: "Test Suites"},
			{Action: "assert_visible", Selector: "[data-add-case='case_alpha']"},
			{Action: "assert_visible", Selector: "#suite-btn-new"},
			{Action: "click", Selector: "#suite-btn-new"},
			{Action: "fill", Selector: "#sc-name", Value: "Kombinasi Estafet QA"},
			{Action: "click", Selector: "#sc-submit"},
			{Action: "assert_text", Selector: ".flow-node-start", Contains: "kombinasi_estafet_qa"},
			{Action: "assert_visible", Selector: "#suite-name-input"},
			{Action: "click", Selector: "[data-add-case='case_beta']"},
			{Action: "click", Selector: "[data-smove-up='1']"},
			{Action: "check", Selector: "#suite-failfast"},
			{Action: "click", Selector: "#suite-btn-save"},
			{Action: "assert_text", Selector: "#suite-btn-save", Contains: "Saved"},
			{Action: "goto", URL: "/#/tests"},
			{Action: "check", Selector: "[data-check-case='case_beta']"},
			{Action: "check", Selector: "[data-check-case='case_alpha']"},
			{Action: "assert_text", Selector: ".suite-selection-bar", Contains: "2 flows selected"},
			{Action: "goto", URL: "/#/suites"},
			{Action: "assert_text", Selector: ".flow-node[data-sidx='0']", Contains: "case_beta"},
			{Action: "click", Selector: "#suite-btn-del"},
			{Action: "assert_visible", Selector: "#sd-confirm"},
			{Action: "click", Selector: "#sd-confirm"},
			{Action: "assert_visible", Selector: "#suite-empty-new"},
			{Action: "assert_no_dom_errors"},
		},
	}

	runner := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
		Headless:     true,
		ArtifactsDir: t.TempDir(),
		StrictMode:   true,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tc})
	if err != nil {
		t.Fatalf("Playwright Suites check failed: %v", err)
	}
	if res.Failed != 0 || res.Passed != 1 || len(res.GuardViolations) > 0 {
		t.Fatalf("Suites real Chrome check failed (must have 0 console/page/http errors): %+v", res)
	}
}

func TestWebUI_RealChrome_FailureTriage_SessionBadge_And_DeleteRun(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome Failure Triage test in short mode")
	}

	specsDir := t.TempDir()
	projDir := filepath.Join(specsDir, "demo")
	if err := os.MkdirAll(filepath.Join(projDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(projDir, ".auth"), 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(projDir, ".auth", "ppk.json"), []byte(`{"cookies":[]}`), 0644)

	projYAML := `name: demo
base_url: http://127.0.0.1:9999
safety:
  allowed_hosts: ["127.0.0.1", "localhost"]
auth_profiles:
  ppk:
    storage_state: .auth/ppk.json
    check_url: /ppk/pengadaan
    steps: []
  pokja:
    storage_state: .auth/pokja.json
    check_url: /pokja/pengadaan
    steps: []
`
	if err := os.WriteFile(filepath.Join(projDir, "project.yaml"), []byte(projYAML), 0644); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(projDir, "cases", "01_pass.yaml"), []byte("id: case_pass\nname: Alur Lulus\nmodule: ppk\nauth_profile: ppk\ntype: ui\nsteps:\n  - { action: goto, url: /ok }\n"), 0644)
	_ = os.WriteFile(filepath.Join(projDir, "cases", "02_fail.yaml"), []byte("id: case_fail\nname: Alur Bermasalah\nmodule: pokja\nauth_profile: pokja\ntype: ui\nsteps:\n  - { action: switch_auth, profile: ppk }\n  - { action: click, selector: 'text=Simpan' }\n"), 0644)

	rs, err := runstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := rs.Save(&runstore.RunRecord{
		ID:          "run-triage-1",
		ProjectName: "demo",
		Mode:        "headless",
		State:       agent.StateFailed,
		CaseIDs:     []string{"case_pass", "case_fail"},
		CreatedAt:   now.Add(-90 * time.Second),
		FinishedAt:  &now,
		Result: &agent.RunResult{
			Passed:     1,
			Failed:     1,
			Total:      2,
			DurationMs: 75000,
			Cases: []agent.CaseResult{
				{ID: "case_pass", Name: "Alur Lulus", Type: "ui", Status: "passed", DurationMs: 25000},
				{ID: "case_fail", Name: "Alur Bermasalah", Type: "ui", Status: "failed", DurationMs: 50000, Error: "Tombol Simpan tidak muncul"},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	h, err := NewHandler(specsDir, rs, nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	proj := spec.DefaultProjectConfig("webui-triage-e2e", srv.URL)
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
	proj.Browser.Viewport = spec.ViewportConfig{Width: 960, Height: 820}

	tc := &spec.TestCaseSpec{
		ID:   "webui_triage_and_badges",
		Name: "Verify role badges, session ready badge, auto-focus failed case, and delete run in real Chrome",
		Type: "ui",
		Steps: []spec.Step{
			{Action: "goto", URL: "/#/projects"},
			{Action: "assert_text", Selector: "#view-root", Contains: "✓ Session Ready"},
			{Action: "assert_text", Selector: "#view-root", Contains: "Not Logged In"},
			{Action: "goto", URL: "/#/tests"},
			{Action: "assert_text", Selector: "#view-root", Contains: "Alur Bermasalah"},
			{Action: "assert_text", Selector: "#view-root", Contains: "1x Role Switch"},
			{Action: "goto", URL: "/#/runs/run-triage-1"},
			{Action: "assert_text", Selector: "#rd-duration-top", Contains: "1m 15s"},
			{Action: "assert_text", Selector: "#view-root", Contains: "Failed Scenarios (1)"},
			{Action: "assert_visible", Selector: "[data-jump-case-idx='1']"},
			{Action: "assert_text", Selector: ".case-summary-bar", Contains: "Alur Bermasalah"},
			{Action: "click", Selector: "#rd-delete-run"},
			{Action: "assert_visible", Selector: "#rd-delete-confirm"},
			{Action: "click", Selector: "#rd-delete-confirm"},
			{Action: "assert_text", Selector: "h1.page-title", Contains: "Test Runs"},
			{Action: "assert_no_dom_errors"},
		},
	}

	runner := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
		Headless:     true,
		ArtifactsDir: t.TempDir(),
		StrictMode:   true,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tc})
	if err != nil {
		t.Fatalf("Playwright Triage check failed: %v", err)
	}
	if res.Failed != 0 || res.Passed != 1 || len(res.GuardViolations) > 0 {
		t.Fatalf("Triage real Chrome check failed: %+v", res)
	}
	if _, err := rs.Get("run-triage-1"); !os.IsNotExist(err) {
		t.Fatalf("expected run-triage-1 to be deleted from runstore, got err=%v", err)
	}
}

func TestWebUI_RealChrome_AuthGate_LoginAndLogout(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome WebUI auth gate test in short mode")
	}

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
	h, err := NewHandlerWithOptions(specsDir, rs, nil, Options{
		AdminEmail:    "qa@asisten.digital",
		AdminPassword: "StrongPassword!123",
		LockChromePath: true,
		SandboxFiles:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	proj := spec.DefaultProjectConfig("webui-auth-gate", srv.URL)
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
	proj.Browser.Viewport = spec.ViewportConfig{Width: 1100, Height: 780}

	tc := &spec.TestCaseSpec{
		ID:   "webui_auth_gate_flow",
		Name: "Verify Studio Auth Gate login, dashboard unlock, and logout in real Chrome",
		Type: "ui",
		Steps: []spec.Step{
			{Action: "goto", URL: "/"},
			{Action: "assert_visible", Selector: "#auth-gate"},
			{Action: "assert_visible", Selector: "#auth-email"},
			{Action: "fill", Selector: "#auth-email", Value: "qa@asisten.digital"},
			{Action: "fill", Selector: "#auth-password", Value: "StrongPassword!123"},
			{Action: "click", Selector: "#auth-submit"},
			{Action: "assert_visible", Selector: "h1.page-title"},
			{Action: "assert_text", Selector: "h1.page-title", Contains: "QA Overview"},
			{Action: "assert_visible", Selector: "#btn-logout"},
			{Action: "click", Selector: "#btn-logout"},
			{Action: "assert_visible", Selector: "#auth-gate"},
			{Action: "assert_no_dom_errors"},
		},
	}

	runner := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
		Headless:     true,
		ArtifactsDir: t.TempDir(),
		StrictMode:   true,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tc})
	if err != nil {
		t.Fatalf("Playwright AuthGate check failed: %v", err)
	}
	if res.Failed != 0 || res.Passed != 1 || len(res.GuardViolations) > 0 {
		t.Fatalf("AuthGate real Chrome check failed: %+v", res)
	}
}

func TestWebUI_RealChrome_MultiUser_ForcePasswordAndWorkspace(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome multi-user WebUI test in short mode")
	}

	us := auth.NewUserStore()
	if _, err := us.CreateWithOptions("admin@team.local", "AdminStrong!123", "Admin", auth.RoleAdmin, false); err != nil {
		t.Fatal(err)
	}
	rs, err := runstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandlerWithOptions(t.TempDir(), rs, nil, Options{
		MultiUser:      true,
		Workspace:      workspace.NewMemStore(),
		ProjectsDir:    t.TempDir(),
		UserStore:      us,
		KeyStore:       auth.NewKeyStore(),
		LockChromePath: true,
		SandboxFiles:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Shutdown()

	srv := httptest.NewServer(h)
	defer srv.Close()

	proj := spec.DefaultProjectConfig("webui-multiuser", srv.URL)
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
	proj.Browser.Viewport = spec.ViewportConfig{Width: 1200, Height: 820}

	tc := &spec.TestCaseSpec{
		ID:   "webui_multiuser_flow",
		Name: "Admin creates user and secret, Member changes temp password and gets empty isolated workspace",
		Type: "ui",
		Steps: []spec.Step{
			// 1. Admin login -> #nav-admin visible -> create project + save secret -> open Admin Panel & create member
			{Action: "goto", URL: "/"},
			{Action: "assert_visible", Selector: "#auth-gate"},
			{Action: "fill", Selector: "#auth-email", Value: "admin@team.local"},
			{Action: "fill", Selector: "#auth-password", Value: "AdminStrong!123"},
			{Action: "click", Selector: "#auth-submit"},
			{Action: "assert_visible", Selector: "#nav-admin"},
			{Action: "click", Selector: "a[data-route='projects']"},
			{Action: "assert_visible", Selector: "#np-name"},
			{Action: "fill", Selector: "#np-name", Value: "Admin Private Proj"},
			{Action: "click", Selector: "#np-submit"},
			{Action: "assert_visible", Selector: "#sec-key"},
			{Action: "fill", Selector: "#sec-key", Value: "SECRET_PASS"},
			{Action: "fill", Selector: "#sec-val", Value: "SuperHidden!999"},
			{Action: "click", Selector: "#sec-save"},
			{Action: "assert_text", Selector: "#proj-extras-root", Contains: "SECRET_PASS"},
			{Action: "click", Selector: "#nav-admin"},
			{Action: "assert_visible", Selector: "#adm-u-email"},
			{Action: "fill", Selector: "#adm-u-email", Value: "qa.new@team.local"},
			{Action: "fill", Selector: "#adm-u-name", Value: "New QA"},
			{Action: "fill", Selector: "#adm-u-pass", Value: "TempPass!123"},
			{Action: "click", Selector: "#adm-u-submit"},
			{Action: "assert_text", Selector: "#adm-users-list", Contains: "qa.new@team.local"},
			{Action: "click", Selector: "#btn-logout"},

			// 2. Member logs in -> sees mandatory #force-pw-gate -> changes password -> sees empty workspace -> creates own project
			{Action: "assert_visible", Selector: "#auth-gate"},
			{Action: "fill", Selector: "#auth-email", Value: "qa.new@team.local"},
			{Action: "fill", Selector: "#auth-password", Value: "TempPass!123"},
			{Action: "click", Selector: "#auth-submit"},
			{Action: "assert_visible", Selector: "#force-pw-gate"},
			{Action: "fill", Selector: "#fpw-current", Value: "TempPass!123"},
			{Action: "fill", Selector: "#fpw-new", Value: "MemberStrong!456"},
			{Action: "fill", Selector: "#fpw-confirm", Value: "MemberStrong!456"},
			{Action: "click", Selector: "#fpw-submit"},
			{Action: "assert_visible", Selector: "h1.page-title"},
			{Action: "assert_text", Selector: "#view-root", Contains: "Your workspace is empty"},
			{Action: "assert_hidden", Selector: "#nav-admin"},
			{Action: "click", Selector: "a[data-route='projects']"},
			{Action: "fill", Selector: "#np-name", Value: "Member Own Proj"},
			{Action: "click", Selector: "#np-submit"},
			{Action: "assert_text", Selector: "#view-root", Contains: "Member Own Proj"},
			{Action: "assert_no_dom_errors"},
		},
	}

	runner := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
		Headless:     true,
		ArtifactsDir: t.TempDir(),
		StrictMode:   true,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tc})
	if err != nil {
		t.Fatalf("Playwright MultiUser check failed: %v", err)
	}
	if res.Failed != 0 || res.Passed != 1 || len(res.GuardViolations) > 0 {
		t.Fatalf("MultiUser real Chrome check failed: %+v", res)
	}
}
