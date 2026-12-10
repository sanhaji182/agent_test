// Package report generates modern, self-contained, offline-ready UAT HTML reports.
package report

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/agent"
)

// UATReportMeta carries presentation metadata for UAT reports.
type UATReportMeta struct {
	ProjectName string
	SuiteName   string
	Environment string
	Mode        string
	Role        string
}

type reportScreenshot struct {
	Label   string
	DataURI template.URL
}

type reportCaseVM struct {
	agent.CaseResult
	EmbeddedShots []reportScreenshot
	VideoBase     string
	TraceBase     string
}

type uatReportVM struct {
	ID              string
	State           string
	ProjectName     string
	SuiteName       string
	BaseURL         string
	Environment     string
	Mode            string
	Role            string
	GeneratedAt     string
	DurationMs      int64
	Passed          int
	Failed          int
	Total           int
	PassRate        int
	ViolationCount  int
	Cases           []reportCaseVM
	GuardViolations []agent.GuardViolation
	APILogs         []agent.APILogEntry
	Failures        []agent.Failure
	TestPlan        *agent.TestPlan
}

func formatDurationHuman(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	if ms < 1000 {
		return fmt.Sprintf("%d ms", ms)
	}
	if ms < 60000 {
		s := fmt.Sprintf("%.1f", float64(ms)/1000.0)
		s = strings.TrimSuffix(s, ".0")
		return s + "s"
	}
	totalSec := (ms + 500) / 1000
	min := totalSec / 60
	rem := totalSec % 60
	if rem == 0 {
		return fmt.Sprintf("%dm", min)
	}
	return fmt.Sprintf("%dm %ds", min, rem)
}

func actionLabelEN(act string) string {
	switch strings.ToLower(strings.TrimSpace(act)) {
	case "goto":
		return "Open Page"
	case "switch_auth":
		return "Switch Role"
	case "click":
		return "Click Element"
	case "click_if_visible":
		return "Click If Visible"
	case "fill":
		return "Fill Input"
	case "select":
		return "Select Option"
	case "check":
		return "Check Box"
	case "uncheck":
		return "Uncheck Box"
	case "press":
		return "Press Key"
	case "assert_text":
		return "Check Text"
	case "assert_visible":
		return "Check Visible"
	case "assert_hidden":
		return "Check Hidden"
	case "assert_url":
		return "Check URL"
	case "assert_no_dom_errors":
		return "Check Clean Page"
	case "screenshot":
		return "Take Screenshot"
	default:
		return act
	}
}

var uatTmpl = template.Must(template.New("uat_report").Funcs(template.FuncMap{
	"upper": strings.ToUpper,
	"statusClass": func(s string) string {
		if strings.EqualFold(s, "passed") || strings.EqualFold(s, "done") {
			return "pass"
		}
		return "fail"
	},
	"statusLabel": func(s string) string {
		if strings.EqualFold(s, "passed") || strings.EqualFold(s, "done") {
			return "PASSED"
		}
		return "FAILED"
	},
	"formatDur": formatDurationHuman,
	"actLabel":  actionLabelEN,
}).Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>UAT Execution Report — {{.ProjectName}} ({{.ID}})</title>
<style>
  :root {
    --bg: #f8f9fc; --card: #ffffff; --subtle: #f1f4f9; --border: #e2e6ef;
    --text: #111827; --muted: #6b7280; --accent: #4f46e5;
    --pass: #059669; --pass-bg: #ecfdf5; --fail: #dc2626; --fail-bg: #fef2f2;
    --warn: #d97706; --warn-bg: #fffbeb;
  }
  * { box-sizing: border-box; }
  body { margin: 0; font-family: system-ui, -apple-system, Segoe UI, Roboto, sans-serif; background: var(--bg); color: var(--text); line-height: 1.5; }
  .wrap { max-width: 1080px; margin: 0 auto; padding: 28px 20px 60px; }
  .header { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: flex-start; gap: 16px; background: var(--card); border: 1px solid var(--border); border-radius: 12px; padding: 20px 24px; box-shadow: 0 1px 3px rgba(0,0,0,0.04); }
  .brand { font-size: 12px; font-weight: 700; text-transform: uppercase; letter-spacing: .06em; color: var(--accent); }
  h1 { margin: 4px 0 6px; font-size: 22px; }
  .meta { font-size: 13px; color: var(--muted); display: flex; flex-wrap: wrap; gap: 14px; }
  .actions { display: flex; gap: 8px; }
  .btn { border: 1px solid var(--border); background: var(--card); color: var(--text); padding: 8px 14px; border-radius: 8px; font-size: 13px; font-weight: 600; cursor: pointer; }
  .btn-primary { background: var(--accent); color: #fff; border-color: var(--accent); }
  .kpis { display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 12px; margin: 18px 0; }
  .kpi { background: var(--card); border: 1px solid var(--border); border-radius: 10px; padding: 14px 16px; }
  .kpi .num { font-size: 26px; font-weight: 800; line-height: 1.1; }
  .kpi .lbl { font-size: 12px; color: var(--muted); margin-top: 4px; }
  .num.pass { color: var(--pass); } .num.fail { color: var(--fail); } .num.warn { color: var(--warn); }
  .bar { height: 8px; background: var(--fail-bg); border-radius: 99px; overflow: hidden; margin-bottom: 22px; border: 1px solid var(--border); }
  .bar-fill { height: 100%; background: var(--pass); }
  .card { background: var(--card); border: 1px solid var(--border); border-radius: 12px; padding: 18px 20px; margin-bottom: 16px; }
  h2 { font-size: 16px; margin: 0 0 12px; }
  table { width: 100%; border-collapse: collapse; font-size: 13px; }
  th, td { border-bottom: 1px solid var(--border); padding: 9px 10px; text-align: left; vertical-align: top; }
  th { font-size: 11px; text-transform: uppercase; letter-spacing: .04em; color: var(--muted); background: var(--subtle); }
  .badge { display: inline-block; padding: 2px 8px; border-radius: 999px; font-size: 11px; font-weight: 700; text-transform: uppercase; }
  .badge.pass { background: var(--pass-bg); color: var(--pass); }
  .badge.fail { background: var(--fail-bg); color: var(--fail); }
  .badge.type { background: #eef2ff; color: var(--accent); }
  .violation { border: 1px solid #fecaca; background: var(--fail-bg); border-radius: 8px; padding: 10px 12px; margin-bottom: 8px; font-size: 13px; }
  .violation-cat { font-weight: 700; color: var(--fail); font-size: 11px; text-transform: uppercase; }
  .case-head { display: flex; justify-content: space-between; align-items: center; gap: 10px; flex-wrap: wrap; }
  .shots { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 10px; margin-top: 10px; }
  .shot { border: 1px solid var(--border); border-radius: 8px; overflow: hidden; background: var(--subtle); cursor: pointer; }
  .shot img { width: 100%; height: 140px; object-fit: cover; display: block; }
  .shot .cap { padding: 6px 8px; font-size: 11px; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .sign-grid { display: grid; grid-template-columns: repeat(2, 1fr); gap: 24px; margin-top: 14px; }
  .sign-box { border: 1px dashed var(--border); border-radius: 10px; padding: 16px; min-height: 110px; display: flex; flex-direction: column; justify-content: space-between; }
  .sign-role { font-size: 12px; font-weight: 700; color: var(--muted); text-transform: uppercase; }
  .sign-line { border-top: 1px solid var(--border); padding-top: 6px; font-size: 12px; color: var(--muted); }
  code, pre { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 12px; }
  pre { background: var(--subtle); padding: 10px; border-radius: 8px; overflow-x: auto; margin: 6px 0; }
  .lightbox { display: none; position: fixed; inset: 0; background: rgba(0,0,0,0.8); z-index: 9999; align-items: center; justify-content: center; padding: 24px; }
  .lightbox.open { display: flex; }
  .lightbox img { max-width: 95%; max-height: 92vh; border-radius: 8px; box-shadow: 0 20px 50px rgba(0,0,0,0.5); }
  @media print {
    body { background: #fff; }
    .actions { display: none; }
    .card, .header, .kpi { box-shadow: none; break-inside: avoid; }
  }
</style>
</head>
<body>
<div class="wrap">
  <div class="header">
    <div>
      <div class="brand">GoTest Studio • UAT Execution Report</div>
      <h1>{{.ProjectName}}{{if .SuiteName}} — {{.SuiteName}}{{end}}</h1>
      <div class="meta">
        <span>Run ID: <code>{{.ID}}</code></span>
        {{if .SuiteName}}<span>Suite: <strong>{{.SuiteName}}</strong></span>{{end}}
        {{if .BaseURL}}<span>Target URL: <code>{{.BaseURL}}</code></span>{{end}}
        {{if .Environment}}<span>Environment: <strong>{{.Environment}}</strong></span>{{end}}
        {{if .Mode}}<span>Mode: <strong>{{.Mode}}</strong></span>{{end}}
        <span>Generated: {{.GeneratedAt}}</span>
        <span>Total Duration: <strong>{{formatDur .DurationMs}}</strong></span>
      </div>
    </div>
    <div class="actions">
      <button class="btn btn-primary" onclick="window.print()">Print / Save PDF</button>
    </div>
  </div>

  <div class="kpis">
    <div class="kpi"><div class="num pass">{{.Passed}}</div><div class="lbl">Passed Scenarios</div></div>
    <div class="kpi"><div class="num fail">{{.Failed}}</div><div class="lbl">Failed Scenarios</div></div>
    <div class="kpi"><div class="num">{{.Total}}</div><div class="lbl">Total Scenarios</div></div>
    <div class="kpi"><div class="num {{if eq .PassRate 100}}pass{{else}}fail{{end}}">{{.PassRate}}%</div><div class="lbl">Pass Rate</div></div>
    <div class="kpi"><div class="num {{if gt .ViolationCount 0}}fail{{else}}pass{{end}}">{{.ViolationCount}}</div><div class="lbl">Safety Guard Findings</div></div>
  </div>

  <div class="bar"><div class="bar-fill" style="width: {{.PassRate}}%"></div></div>

  {{if .GuardViolations}}
  <div class="card">
    <h2>Passive Safety Guard Findings (Anti-False-Green)</h2>
    {{range .GuardViolations}}
    <div class="violation">
      <div class="violation-cat">{{.Category}} {{if .Status}}(HTTP {{.Status}}){{end}}</div>
      <div>{{.Message}}</div>
      {{if .URL}}<div style="font-size:12px;color:var(--muted);margin-top:2px;">Page: <code>{{.URL}}</code> {{if .StepName}}• Step {{.StepIndex}}: {{.StepName}}{{end}}</div>{{end}}
    </div>
    {{end}}
  </div>
  {{end}}

  {{if .Cases}}
  <div class="card">
    <h2>UAT Scenario Summary</h2>
    <table>
      <thead><tr><th>ID</th><th>Module</th><th>Scenario &amp; Expected Result</th><th>Type</th><th>Status</th><th>Duration</th></tr></thead>
      <tbody>
        {{range .Cases}}
        <tr>
          <td><code>{{.ID}}</code></td>
          <td>{{if .Module}}{{.Module}}{{else}}-{{end}}</td>
          <td><strong>{{.Name}}</strong>{{if .ExpectedResult}}<br><span style="color:var(--muted);font-size:12px;">Expected: {{.ExpectedResult}}</span>{{end}}</td>
          <td><span class="badge type">{{upper .Type}}</span></td>
          <td><span class="badge {{statusClass .Status}}">{{statusLabel .Status}}</span></td>
          <td>{{formatDur .DurationMs}}</td>
        </tr>
        {{end}}
      </tbody>
    </table>
  </div>

  {{range .Cases}}
  <div class="card">
    <div class="case-head">
      <div>
        <span class="badge {{statusClass .Status}}">{{statusLabel .Status}}</span>
        <strong style="margin-left:8px;">{{.Name}}</strong> <code style="color:var(--muted);margin-left:6px;">{{.ID}}</code>
      </div>
      <span style="font-size:12px;color:var(--muted);">{{formatDur .DurationMs}} {{if .VideoBase}}• Video: <code>{{.VideoBase}}</code>{{end}} {{if .TraceBase}}• Trace: <code>{{.TraceBase}}</code>{{end}}</span>
    </div>
    {{if .Error}}<div class="violation" style="margin-top:10px;"><strong>Error:</strong> {{.Error}}</div>{{end}}
    {{if .Steps}}
    <table style="margin-top:10px;">
      <thead><tr><th>#</th><th>Step</th><th>Action</th><th>Target</th><th>Status</th><th>Time</th></tr></thead>
      <tbody>
        {{range .Steps}}
        <tr>
          <td>{{.Index}}</td>
          <td>{{.Name}}{{if .Error}}<div style="color:var(--fail);font-size:12px;margin-top:2px;">{{.Error}}</div>{{end}}</td>
          <td><span>{{actLabel .Action}}</span><br><code style="color:var(--muted);">{{.Action}}</code></td>
          <td><code>{{.Target}}</code></td>
          <td><span class="badge {{statusClass .Status}}">{{statusLabel .Status}}</span></td>
          <td>{{formatDur .DurationMs}}</td>
        </tr>
        {{end}}
      </tbody>
    </table>
    {{end}}
    {{if .APILogs}}
    <h2 style="margin-top:14px;">API Requests (Redacted)</h2>
    <table>
      <thead><tr><th>#</th><th>Request</th><th>Status</th><th>Latency</th><th>Assertions</th></tr></thead>
      <tbody>
        {{range .APILogs}}
        <tr>
          <td>{{.Index}}</td>
          <td><strong>{{.Method}}</strong> <code>{{.URL}}</code>{{if .Error}}<div style="color:var(--fail);font-size:12px;">{{.Error}}</div>{{end}}</td>
          <td>{{.Status}}</td>
          <td>{{formatDur .DurationMs}}</td>
          <td>{{range .Assertions}}<div>✓ {{.}}</div>{{end}}</td>
        </tr>
        {{end}}
      </tbody>
    </table>
    {{end}}
    {{if .EmbeddedShots}}
    <div class="shots">
      {{range .EmbeddedShots}}
      <div class="shot" data-src="{{.DataURI}}" onclick="openLightbox(this.dataset.src)">
        <img src="{{.DataURI}}" alt="{{.Label}}">
        <div class="cap">{{.Label}}</div>
      </div>
      {{end}}
    </div>
    {{end}}
  </div>
  {{end}}
  {{else if .Failures}}
  <div class="card">
    <h2>Failures</h2>
    <table>
      <thead><tr><th>Test</th><th>Error</th></tr></thead>
      <tbody>
        {{range .Failures}}<tr><td>{{.Test}}</td><td>{{.Message}}</td></tr>{{end}}
      </tbody>
    </table>
  </div>
  {{end}}

  <div class="card">
    <h2>UAT Sign-Off &amp; Approval</h2>
    <div class="sign-grid">
      <div class="sign-box">
        <div class="sign-role">Tested By (QA / Engineering)</div>
        <div class="sign-line">Name &amp; Date: ................................................</div>
      </div>
      <div class="sign-box">
        <div class="sign-role">Approved By (Product / Stakeholder)</div>
        <div class="sign-line">Name &amp; Date: ................................................</div>
      </div>
    </div>
  </div>
</div>
<div class="lightbox" id="lb" onclick="this.classList.remove('open')"><img id="lb-img" src="" alt="Evidence Preview"></div>
<script>
function openLightbox(src) {
  document.getElementById('lb-img').src = src;
  document.getElementById('lb').classList.add('open');
}
</script>
</body>
</html>`))

// GenerateHTML writes a self-contained HTML report for run (backward-compatible wrapper).
func GenerateHTML(w io.Writer, run *agent.TestRun) error {
	return GenerateUATReport(w, run, UATReportMeta{
		ProjectName: run.ProjectPath,
		Mode:        run.Mode,
	})
}

// GenerateUATReport writes a full self-contained offline UAT HTML report with embedded screenshots.
func GenerateUATReport(w io.Writer, run *agent.TestRun, meta UATReportMeta) error {
	vm := uatReportVM{
		ID:          run.ID,
		State:       string(run.State),
		ProjectName: meta.ProjectName,
		SuiteName:   meta.SuiteName,
		BaseURL:     run.ProjectPath,
		Environment: meta.Environment,
		Mode:        meta.Mode,
		Role:        meta.Role,
		GeneratedAt: time.Now().Format("2006-01-02 15:04:05"),
		TestPlan:    run.TestPlan,
	}
	if vm.ProjectName == "" {
		vm.ProjectName = "GoTest Agent Run"
	}

	if run.RunResult != nil {
		vm.Passed = run.RunResult.Passed
		vm.Failed = run.RunResult.Failed
		vm.Total = run.RunResult.Total
		vm.DurationMs = run.RunResult.DurationMs
		vm.GuardViolations = run.RunResult.GuardViolations
		vm.ViolationCount = len(run.RunResult.GuardViolations)
		vm.APILogs = run.RunResult.APILogs
		vm.Failures = run.RunResult.Failures

		if vm.Total > 0 {
			vm.PassRate = (vm.Passed * 100) / vm.Total
		}

		for _, c := range run.RunResult.Cases {
			cvm := reportCaseVM{
				CaseResult: c,
			}
			if c.VideoPath != "" {
				cvm.VideoBase = filepath.Base(c.VideoPath)
			}
			if c.TracePath != "" {
				cvm.TraceBase = filepath.Base(c.TracePath)
			}
			for _, shotPath := range c.Screenshots {
				if dataURI := embedPNGDataURI(shotPath); dataURI != "" {
					cvm.EmbeddedShots = append(cvm.EmbeddedShots, reportScreenshot{
						Label:   filepath.Base(shotPath),
						DataURI: dataURI,
					})
				}
			}
			vm.Cases = append(vm.Cases, cvm)
		}
	}

	return uatTmpl.Execute(w, vm)
}

// GenerateHTMLString returns the self-contained HTML report as a string.
func GenerateHTMLString(run *agent.TestRun) (string, error) {
	var buf bytes.Buffer
	if err := GenerateHTML(&buf, run); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func embedPNGDataURI(path string) template.URL {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return ""
	}
	return template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(data))
}
