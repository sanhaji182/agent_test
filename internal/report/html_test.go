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
