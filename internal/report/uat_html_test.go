package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-go-golems/gotest-agent/internal/agent"
)

func TestGenerateUATReport_SelfContained_EmbeddedScreenshot(t *testing.T) {
	tmpDir := t.TempDir()
	shotPath := filepath.Join(tmpDir, "fail.png")
	// Minimal 1x1 PNG bytes
	if err := os.WriteFile(shotPath, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00}, 0644); err != nil {
		t.Fatal(err)
	}

	run := &agent.TestRun{
		ID:          "run-uat-1",
		ProjectPath: "http://localhost:9999",
		State:       agent.StateFailed,
		RunResult: &agent.RunResult{
			Passed:     1,
			Failed:     1,
			Total:      2,
			DurationMs: 1450,
			GuardViolations: []agent.GuardViolation{
				{Category: "unexpected_dialog", Severity: "critical", Message: "Unexpected JS alert: DataTables warning", URL: "http://localhost:9999/usulan"},
			},
			Cases: []agent.CaseResult{
				{ID: "tc_1", Name: "Dashboard", Module: "core", Type: "ui", Status: "passed", DurationMs: 500},
				{
					ID: "tc_2", Name: "Usulan CRUD", Module: "usulan", Type: "ui",
					ExpectedResult: "Form saves cleanly without alert",
					Status:         "failed",
					DurationMs:     950,
					Error:          "Unexpected JS alert",
					Screenshots:    []string{shotPath},
				},
			},
		},
	}

	var sb strings.Builder
	if err := GenerateUATReport(&sb, run, UATReportMeta{ProjectName: "E-Lang Sandbox", Environment: "local", Mode: "UAT"}); err != nil {
		t.Fatalf("GenerateUATReport failed: %v", err)
	}
	html := sb.String()

	for _, want := range []string{
		"E-Lang Sandbox",
		"UAT Execution Report",
		"Print / Save PDF",
		"PASSED",
		"FAILED",
		"UAT Sign-Off &amp; Approval",
		"unexpected_dialog",
		"DataTables warning",
		"data:image/png;base64,",
		"Usulan CRUD",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected HTML to contain %q", want)
		}
	}
	// Ensure zero external CDN dependencies
	if strings.Contains(html, "https://cdn.") || strings.Contains(html, "unpkg.com") {
		t.Fatal("report HTML must be 100% offline with zero CDN links")
	}
}

func TestGenerateUATReport_V2_InlineJPEG_SingleBase64_Badges_And_Payloads(t *testing.T) {
	tmpDir := t.TempDir()
	shotPath := filepath.Join(tmpDir, "step_1.jpg")
	// Minimal JPEG header bytes
	jpgBytes := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01, 0x01, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0xFF, 0xD9}
	if err := os.WriteFile(shotPath, jpgBytes, 0644); err != nil {
		t.Fatal(err)
	}

	run := &agent.TestRun{
		ID:          "run-v2-1",
		ProjectPath: "http://127.0.0.1:8082",
		State:       agent.StateFailed,
		RunResult: &agent.RunResult{
			Passed:     1,
			Failed:     1,
			Total:      2,
			DurationMs: 2400,
			GuardViolations: []agent.GuardViolation{
				{
					Category:     "http_error",
					Severity:     "critical",
					Method:       "POST",
					Status:       500,
					Message:      "HTTP 500 on POST http://127.0.0.1:8082/api/save",
					URL:          "http://127.0.0.1:8082/api/save",
					RequestBody:  `{"password":"[REDACTED]","nama":"Paket 1"}`,
					ResponseBody: `{"error":"SQLSTATE[23505] duplicate key"}`,
					ContentType:  "application/json",
				},
			},
			Cases: []agent.CaseResult{
				{
					ID:             "tc_verified",
					Name:           "Verifikasi Dasbor",
					Module:         "dasbor",
					RequirementID:  "REQ-DSB-01",
					AuthProfile:    "ppk",
					AssertionCount: 2,
					Type:           "ui",
					Status:         "passed",
					DurationMs:     1200,
					Steps: []agent.StepResult{
						{Index: 1, Name: "Open /dasbor", Action: "goto", Target: "/dasbor", Status: "passed", DurationMs: 400, Screenshot: shotPath},
						{Index: 2, Name: "Assert chart", Action: "assert_text", Target: "#title", Status: "passed", DurationMs: 800, UsedFallback: "h1.title"},
					},
					Screenshots: []string{shotPath},
				},
				{
					ID:         "tc_smoke",
					Name:       "Smoke Simpan",
					Module:     "usulan",
					Type:       "ui",
					Status:     "failed",
					DurationMs: 1200,
					Error:      "HTTP 500 on POST /api/save",
				},
			},
		},
	}

	var sb strings.Builder
	err := GenerateUATReport(&sb, run, UATReportMeta{
		ProjectName: "E-Lang Pilot",
		SuiteName:   "Regression Suite",
		Environment: "local",
		Mode:        "UAT",
		AppVersion:  "commit-abc123",
		Tester:      "Tim QA",
	})
	if err != nil {
		t.Fatalf("GenerateUATReport v2: %v", err)
	}
	html := sb.String()

	for _, want := range []string{
		"data:image/jpeg;base64,",
		"VERIFIED (2 asserts)",
		"SMOKE ONLY",
		"REQ: REQ-DSB-01",
		"Role: ppk",
		"Module Coverage Summary",
		"commit-abc123",
		"Tim QA",
		"Fallback used:",
		"Inspect Redacted Network / Guard Details",
		"duplicate key",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected v2 HTML to contain %q", want)
		}
	}

	// Inline step evidence must embed each screenshot base64 only ONCE (no data-src duplication or extra gallery duplicate)
	if cnt := strings.Count(html, "data:image/jpeg;base64,"); cnt != 1 {
		t.Fatalf("expected exactly 1 embedded JPEG data URI occurrence, got %d", cnt)
	}
}
