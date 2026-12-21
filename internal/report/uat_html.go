// Package report generates modern, self-contained, offline-ready UAT HTML reports.
package report

import (
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/spec"
)

// UATReportMeta carries presentation metadata for UAT reports.
type UATReportMeta struct {
	ProjectName string
	SuiteName   string
	Environment string
	Mode        string
	Role        string
	AppVersion  string
	Tester      string
}

type reportScreenshot struct {
	Label   string
	DataURI template.URL
}

type reportStepVM struct {
	agent.StepResult
	ShotDataURI template.URL
	ShotLabel   string
}

type moduleSummaryVM struct {
	Module    string
	Total     int
	Passed    int
	Failed    int
	Verified  int
	SmokeOnly int
	PassRate  int
}

type reportCaseVM struct {
	agent.CaseResult
	AssertionCount int
	Verified       bool
	StepsVM        []reportStepVM
	ExtraShots     []reportScreenshot
	VideoBase      string
	TraceBase      string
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
	AppVersion      string
	Tester          string
	GeneratedAt     string
	DurationMs      int64
	Passed          int
	Failed          int
	Total           int
	PassRate        int
	ViolationCount  int
	VerifiedCount   int
	SmokeOnlyCount  int
	TotalAssertions int
	Modules         []moduleSummaryVM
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
  .badge.warn { background: var(--warn-bg); color: var(--warn); }
  .badge.type { background: #eef2ff; color: var(--accent); }
  .pill-meta { display: inline-block; padding: 2px 7px; border-radius: 6px; font-size: 11px; background: var(--subtle); border: 1px solid var(--border); color: var(--text); margin-right: 4px; }
  .violation { border: 1px solid #fecaca; background: var(--fail-bg); border-radius: 8px; padding: 10px 12px; margin-bottom: 8px; font-size: 13px; }
  .violation-cat { font-weight: 700; color: var(--fail); font-size: 11px; text-transform: uppercase; }
  .case-head { display: flex; justify-content: space-between; align-items: center; gap: 10px; flex-wrap: wrap; }
  .step-thumb { width: 88px; height: 52px; object-fit: cover; border-radius: 6px; border: 1px solid var(--border); cursor: zoom-in; display: block; background: var(--subtle); }
  .shots { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 10px; margin-top: 10px; }
  .shot { border: 1px solid var(--border); border-radius: 8px; overflow: hidden; background: var(--subtle); cursor: pointer; }
  .shot img { width: 100%; height: 140px; object-fit: cover; display: block; }
  .shot .cap { padding: 6px 8px; font-size: 11px; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  details.payload { margin-top: 8px; font-size: 12px; }
  details.payload summary { cursor: pointer; font-weight: 600; color: var(--fail); }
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
        {{if .AppVersion}}<span>Build/Commit: <code>{{.AppVersion}}</code></span>{{end}}
        {{if .Tester}}<span>Tester: <strong>{{.Tester}}</strong></span>{{end}}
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
    <div class="kpi"><div class="num {{if and (gt .Total 0) (eq .SmokeOnlyCount 0)}}pass{{else}}warn{{end}}">{{.VerifiedCount}}/{{.Total}}</div><div class="lbl">Business Verified ({{.SmokeOnlyCount}} smoke-only)</div></div>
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
      {{if or .Method .RequestBody .ResponseBody .Details}}
      <details class="payload"{{if eq .Category "http_error"}} open{{end}}>
        <summary>Inspect Redacted Network / Guard Details</summary>
        {{if .Method}}<div><strong>Method:</strong> <code>{{.Method}}</code> {{if .ContentType}}· <code>{{.ContentType}}</code>{{end}}</div>{{end}}
        {{if .RequestBody}}<div style="margin-top:4px;"><strong>Request Payload:</strong><pre>{{.RequestBody}}</pre></div>{{end}}
        {{if .ResponseBody}}<div style="margin-top:4px;"><strong>Response Body (Redacted):</strong><pre>{{.ResponseBody}}</pre></div>{{else if .Details}}<div style="margin-top:4px;"><strong>Details:</strong><pre>{{.Details}}</pre></div>{{end}}
      </details>
      {{end}}
    </div>
    {{end}}
  </div>
  {{end}}

  {{if .Modules}}
  <div class="card">
    <h2>Module Coverage Summary</h2>
    <table>
      <thead><tr><th>Module</th><th>Total</th><th>Passed</th><th>Failed</th><th>Verified</th><th>Smoke Only</th><th>Pass Rate</th></tr></thead>
      <tbody>
        {{range .Modules}}
        <tr>
          <td><strong>{{.Module}}</strong></td>
          <td>{{.Total}}</td>
          <td style="color:var(--pass);font-weight:700;">{{.Passed}}</td>
          <td style="color:{{if gt .Failed 0}}var(--fail){{else}}var(--muted){{end}};font-weight:700;">{{.Failed}}</td>
          <td><span class="badge pass">{{.Verified}}</span></td>
          <td>{{if gt .SmokeOnly 0}}<span class="badge warn">{{.SmokeOnly}}</span>{{else}}0{{end}}</td>
          <td><strong>{{.PassRate}}%</strong></td>
        </tr>
        {{end}}
      </tbody>
    </table>
  </div>
  {{end}}

  {{if .Cases}}
  <div class="card">
    <h2>UAT Scenario Summary</h2>
    <table>
      <thead><tr><th>ID</th><th>Module &amp; Traceability</th><th>Scenario &amp; Expected Result</th><th>Type</th><th>Verification</th><th>Status</th><th>Duration</th></tr></thead>
      <tbody>
        {{range .Cases}}
        <tr>
          <td><code>{{.ID}}</code></td>
          <td>
            {{if .Module}}<strong>{{.Module}}</strong>{{else}}-{{end}}
            {{if .RequirementID}}<div style="margin-top:3px;"><span class="pill-meta">REQ: {{.RequirementID}}</span></div>{{end}}
            {{if .AuthProfile}}<div style="margin-top:3px;"><span class="pill-meta">Role: {{.AuthProfile}}</span></div>{{end}}
          </td>
          <td>
            <strong>{{.Name}}</strong>
            {{if .ExpectedResult}}<br><span style="color:var(--muted);font-size:12px;">Expected: {{.ExpectedResult}}</span>{{end}}
            {{if .AcceptanceCriteria}}<br><span style="color:var(--muted);font-size:11.5px;">Criteria: {{.AcceptanceCriteria}}</span>{{end}}
          </td>
          <td><span class="badge type">{{upper .Type}}</span></td>
          <td>{{if .Verified}}<span class="badge pass">VERIFIED ({{.AssertionCount}})</span>{{else}}<span class="badge warn">SMOKE ONLY</span>{{end}}</td>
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
        {{if .Verified}}<span class="badge pass" style="margin-left:4px;">VERIFIED ({{.AssertionCount}} asserts)</span>{{else}}<span class="badge warn" style="margin-left:4px;">SMOKE ONLY (0 asserts)</span>{{end}}
        <strong style="margin-left:8px;">{{.Name}}</strong> <code style="color:var(--muted);margin-left:6px;">{{.ID}}</code>
        {{if .RequirementID}}<span class="pill-meta" style="margin-left:6px;">REQ: {{.RequirementID}}</span>{{end}}
        {{if .AuthProfile}}<span class="pill-meta">Role: {{.AuthProfile}}</span>{{end}}
      </div>
      <span style="font-size:12px;color:var(--muted);">{{formatDur .DurationMs}} {{if .VideoBase}}• Video: <code>{{.VideoBase}}</code>{{end}} {{if .TraceBase}}• Trace: <code>{{.TraceBase}}</code>{{end}}</span>
    </div>
    {{if .Error}}<div class="violation" style="margin-top:10px;"><strong>Error:</strong> {{.Error}}</div>{{end}}
    {{if .StepsVM}}
    <table style="margin-top:10px;">
      <thead><tr><th>#</th><th>Step</th><th>Action</th><th>Target</th><th>Status</th><th>Time</th><th>Evidence</th></tr></thead>
      <tbody>
        {{range .StepsVM}}
        <tr>
          <td>{{.Index}}</td>
          <td>
            {{.Name}}
            {{if .UsedFallback}}<div style="color:var(--warn);font-size:11px;margin-top:2px;">Fallback used: <code>{{.UsedFallback}}</code></div>{{end}}
            {{if .Error}}<div style="color:var(--fail);font-size:12px;margin-top:2px;">{{.Error}}</div>{{end}}
          </td>
          <td><span>{{actLabel .Action}}</span><br><code style="color:var(--muted);">{{.Action}}</code></td>
          <td><code>{{.Target}}</code></td>
          <td><span class="badge {{statusClass .Status}}">{{statusLabel .Status}}</span></td>
          <td>{{formatDur .DurationMs}}</td>
          <td>{{if .ShotDataURI}}<img class="step-thumb" src="{{.ShotDataURI}}" alt="{{.ShotLabel}}" onclick="openLightbox(this.src)">{{else}}<span style="color:var(--muted);font-size:11px;">—</span>{{end}}</td>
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
    {{if .ExtraShots}}
    <h2 style="margin-top:14px;">Additional Screenshots</h2>
    <div class="shots">
      {{range .ExtraShots}}
      <div class="shot" onclick="openLightbox(this.querySelector('img').src)">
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
		AppVersion:  meta.AppVersion,
		Tester:      meta.Tester,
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

		modIndex := make(map[string]int)
		var modOrder []string
		modMap := make(map[string]*moduleSummaryVM)

		for _, c := range run.RunResult.Cases {
			assertCnt := c.AssertionCount
			if assertCnt == 0 {
				for _, s := range c.Steps {
					if spec.IsBusinessAssertionAction(s.Action) {
						assertCnt++
					}
				}
				for _, al := range c.APILogs {
					assertCnt += len(al.Assertions)
				}
			}
			verified := assertCnt > 0
			vm.TotalAssertions += assertCnt
			if verified {
				vm.VerifiedCount++
			} else {
				vm.SmokeOnlyCount++
			}

			modName := strings.TrimSpace(c.Module)
			if modName == "" {
				modName = "general"
			}
			ms, ok := modMap[modName]
			if !ok {
				ms = &moduleSummaryVM{Module: modName}
				modMap[modName] = ms
				modIndex[modName] = len(modOrder)
				modOrder = append(modOrder, modName)
			}
			ms.Total++
			if strings.EqualFold(c.Status, "passed") {
				ms.Passed++
			} else {
				ms.Failed++
			}
			if verified {
				ms.Verified++
			} else {
				ms.SmokeOnly++
			}

			cvm := reportCaseVM{
				CaseResult:     c,
				AssertionCount: assertCnt,
				Verified:       verified,
			}
			if c.VideoPath != "" {
				cvm.VideoBase = filepath.Base(c.VideoPath)
			}
			if c.TracePath != "" {
				cvm.TraceBase = filepath.Base(c.TracePath)
			}

			usedShots := make(map[string]bool)
			for _, st := range c.Steps {
				svm := reportStepVM{StepResult: st}
				if st.Screenshot != "" {
					if dataURI := embedImageDataURI(st.Screenshot); dataURI != "" {
						svm.ShotDataURI = dataURI
						svm.ShotLabel = filepath.Base(st.Screenshot)
						usedShots[st.Screenshot] = true
						usedShots[filepath.Base(st.Screenshot)] = true
					}
				}
				cvm.StepsVM = append(cvm.StepsVM, svm)
			}
			for _, shotPath := range c.Screenshots {
				if usedShots[shotPath] || usedShots[filepath.Base(shotPath)] {
					continue
				}
				if dataURI := embedImageDataURI(shotPath); dataURI != "" {
					cvm.ExtraShots = append(cvm.ExtraShots, reportScreenshot{
						Label:   filepath.Base(shotPath),
						DataURI: dataURI,
					})
				}
			}
			vm.Cases = append(vm.Cases, cvm)
		}

		for _, mName := range modOrder {
			ms := modMap[mName]
			if ms.Total > 0 {
				ms.PassRate = (ms.Passed * 100) / ms.Total
			}
			vm.Modules = append(vm.Modules, *ms)
		}
		_ = modIndex
	}

	return uatTmpl.Execute(w, vm)
}

func embedImageDataURI(path string) template.URL {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return ""
	}
	mime := detectImageMIME(path, data)
	return template.URL("data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data))
}

func detectImageMIME(path string, data []byte) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".png":
		return "image/png"
	}
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "image/jpeg"
	}
	return "image/png"
}
