package agent_test

import (
	"context"
	"fmt"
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

func TestPlaywrightE2E_RealChrome_ZeroFalseGreen(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome E2E test in short mode")
	}

	tmpDir := t.TempDir()
	logFile := filepath.Join(tmpDir, "app.log")
	// Pre-populate an OLD critical line before tests start (must be ignored by delta checker)
	if err := os.WriteFile(logFile, []byte("CRITICAL - 2026-01-01 --> Old historic error before test\n"), 0644); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	items := []string{"Usulan Awal"}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			if r.Method == http.MethodPost {
				_ = r.ParseForm()
				if r.FormValue("username") == "operator" && r.FormValue("password") == "pass123" {
					http.SetCookie(w, &http.Cookie{Name: "auth_step1", Value: "ok", Path: "/"})
					http.Redirect(w, r, "/pilih-satker", http.StatusFound)
					return
				}
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte("Login gagal"))
				return
			}
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>
				<h1>Login E-Lang Sandbox</h1>
				<form method="POST" action="/login">
					<label>Username <input name="username" type="text"></label>
					<label>Password <input name="password" type="password"></label>
					<button type="submit">Masuk</button>
				</form>
			</body></html>`))

		case "/pilih-satker":
			c, err := r.Cookie("auth_step1")
			if err != nil || c.Value != "ok" {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			if r.Method == http.MethodPost {
				_ = r.ParseForm()
				http.SetCookie(w, &http.Cookie{Name: "satker_id", Value: r.FormValue("satker_id"), Path: "/"})
				http.Redirect(w, r, "/dashboard", http.StatusFound)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>
				<h2>Pilih Satker</h2>
				<form method="POST" action="/pilih-satker">
					<select name="satker_id">
						<option value="101">Satker Pusat</option>
						<option value="202">Satker Daerah</option>
					</select>
					<button id="btn-pilih-satker" type="submit">Lanjut</button>
				</form>
			</body></html>`))

		case "/dashboard":
			c, err := r.Cookie("satker_id")
			if err != nil || c.Value == "" {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(fmt.Sprintf(`<!doctype html><html><body>
				<div class="user-profile">Operator Satker %s</div>
				<h1>Dashboard</h1>
				<a href="/usulan">Buka Usulan</a>
			</body></html>`, c.Value)))

		case "/usulan":
			c, err := r.Cookie("satker_id")
			if err != nil || c.Value == "" {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			if r.Method == http.MethodPost {
				_ = r.ParseForm()
				mu.Lock()
				items = append(items, r.FormValue("judul")+" ("+r.FormValue("kategori")+")")
				mu.Unlock()
				http.Redirect(w, r, "/usulan?saved=1", http.StatusFound)
				return
			}
			mu.Lock()
			var rows strings.Builder
			for _, it := range items {
				rows.WriteString("<tr><td>" + it + "</td></tr>")
			}
			mu.Unlock()
			banner := ""
			if r.URL.Query().Get("saved") == "1" {
				banner = `<div class="alert-success">Data tersimpan</div>`
			}
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(fmt.Sprintf(`<!doctype html><html><body>
				%s
				<div class="dataTables_processing" id="spinner">Loading...</div>
				<form method="POST" action="/usulan">
					<label>Judul <input name="judul" type="text"></label>
					<select name="kategori">
						<option value="reguler">Reguler</option>
						<option value="prioritas">Prioritas</option>
					</select>
					<button id="btn-simpan" type="submit">Simpan</button>
				</form>
				<table id="tbl-usulan"><tbody>%s</tbody></table>
				<script>setTimeout(() => { document.getElementById('spinner').style.display = 'none'; }, 180);</script>
			</body></html>`, banner, rows.String())))

		case "/trap-alert":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>
				<h1>Data Page</h1>
				<script>alert("DataTables warning: table id=tbl - Cannot reinitialise DataTable");</script>
			</body></html>`))

		case "/trap-confirm":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>
				<button id="btn-del" onclick="if (confirm('Yakin hapus?')) { document.getElementById('msg').innerText='Terhapus'; }">Hapus</button>
				<div id="msg"></div>
			</body></html>`))

		case "/trap-no-dialog":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body><button id="btn-noop">Noop</button></body></html>`))

		case "/trap-console-js":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>
				<h1>Clean Looking UI</h1>
				<script>
					console.error("fatal widget init error");
					setTimeout(() => { throw new Error("uncaught boom"); }, 20);
				</script>
			</body></html>`))

		case "/trap-ajax-500":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>
				<button id="btn-save" onclick="fetch('/simpan', {method:'POST'})">Simpan</button>
			</body></html>`))

		case "/simpan":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"db fail"}`))

		case "/trap-dom-whoops":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>
				<h1>Whoops!</h1>
				<p>Undefined index: satker_id (SQLSTATE[42P01])</p>
			</body></html>`))

		case "/trap-blank":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body></body></html>`))

		case "/trap-log-write":
			f, err := os.OpenFile(logFile, os.O_APPEND|os.O_WRONLY, 0644)
			if err == nil {
				_, _ = f.WriteString("CRITICAL - 2026-12-02 --> ErrorException: crash during request\n")
				_ = f.Close()
			}
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body><h1>Page Looks Fine</h1></body></html>`))

		case "/trap-download":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>
				<a id="dl-ok" href="/file-ok">Download CSV</a>
				<a id="dl-empty" href="/file-empty">Download Empty</a>
			</body></html>`))

		case "/file-ok":
			w.Header().Set("Content-Disposition", `attachment; filename="laporan-usulan.csv"`)
			w.Header().Set("Content-Type", "text/csv")
			_, _ = w.Write([]byte("id,judul\n1,Usulan Uji\n"))

		case "/file-empty":
			w.Header().Set("Content-Disposition", `attachment; filename="kosong.csv"`)
			w.Header().Set("Content-Type", "text/csv")
			_, _ = w.Write([]byte{})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	statePath := filepath.Join(tmpDir, ".auth", "operator.json")
	artifactsDir := filepath.Join(tmpDir, "artifacts")

	proj := spec.DefaultProjectConfig("elang-dummy", srv.URL)
	proj.Safety = spec.SafetyConfig{
		AllowedHosts: []string{"127.0.0.1", "localhost"},
		DenyHosts:    []string{"10.15.36.191"},
	}
	proj.Browser.LoadingSelectors = []string{".dataTables_processing"}
	proj.AuthProfiles = map[string]spec.AuthProfile{
		"operator_satker": {
			StorageState:  statePath,
			CheckURL:      "/dashboard",
			CheckSelector: ".user-profile",
			Steps: []spec.Step{
				{Action: "goto", URL: "/login"},
				{Action: "fill", Selector: "input[name='username']", Value: "operator"},
				{Action: "fill", Selector: "input[name='password']", Value: "pass123"},
				{Action: "click", Selector: "button[type='submit']"},
				{Action: "select", Selector: "select[name='satker_id']", Value: "202"},
				{Action: "click", Selector: "button#btn-pilih-satker"},
				{Action: "assert_url", Contains: "/dashboard"},
			},
		},
	}
	proj.LogCheck = spec.LogCheckConfig{
		Enabled:      true,
		PathTemplate: logFile,
		FailPatterns: []string{"CRITICAL", "ERROR"},
	}

	runner := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
		Headless:     true,
		ArtifactsDir: artifactsDir,
		StrictMode:   true,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	t.Run("1_HappyPath_AuthReuse_Spinner_Select_CRUD_Reload", func(t *testing.T) {
		tc := &spec.TestCaseSpec{
			ID:          "happy_crud",
			Name:        "Auth multi-step + CRUD + Reload",
			Type:        "ui",
			AuthProfile: "operator_satker",
			Steps: []spec.Step{
				{Action: "goto", URL: "/usulan", Capture: true},
				{Action: "assert_visible", Selector: "table#tbl-usulan"},
				{Action: "fill", Selector: "input[name='judul']", Value: "Usulan Baru E2E"},
				{Action: "select", Selector: "select[name='kategori']", Label: "Prioritas"},
				{Action: "click", Selector: "button#btn-simpan"},
				{Action: "assert_visible", Selector: ".alert-success"},
				{Action: "reload"},
				{Action: "assert_text", Selector: "table#tbl-usulan", Contains: "Usulan Baru E2E (prioritas)"},
				{Action: "assert_count", Selector: "table#tbl-usulan tbody tr", Count: spec.IntPtr(2)},
			},
		}
		res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tc})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Passed != 1 || res.Failed != 0 {
			t.Fatalf("expected PASS, got res=%+v", res)
		}
		if _, err := os.Stat(statePath); err != nil {
			t.Fatalf("expected auth storage_state saved at %s: %v", statePath, err)
		}
		// Run a second case reusing cached storage_state
		tc2 := &spec.TestCaseSpec{
			ID:          "reuse_auth",
			Name:        "Reuse saved auth profile",
			Type:        "ui",
			AuthProfile: "operator_satker",
			Steps: []spec.Step{
				{Action: "goto", URL: "/dashboard"},
				{Action: "assert_text", Selector: ".user-profile", Contains: "Satker 202"},
			},
		}
		res2, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tc2})
		if err != nil || res2.Passed != 1 || res2.Failed != 0 {
			t.Fatalf("expected auth reuse PASS, got res2=%+v err=%v", res2, err)
		}
	})

	t.Run("2_Trap_UnexpectedDialog_MustFail_And_SaveScreenshot", func(t *testing.T) {
		tc := &spec.TestCaseSpec{
			ID:   "trap_alert",
			Name: "DataTables unexpected alert",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/trap-alert"},
			},
		}
		res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tc})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Failed != 1 || res.Passed != 0 {
			t.Fatalf("expected FAIL on unexpected alert, got %+v", res)
		}
		if len(res.GuardViolations) == 0 || res.GuardViolations[0].Category != "unexpected_dialog" {
			t.Fatalf("expected unexpected_dialog violation, got %+v", res.GuardViolations)
		}
		if len(res.Failures) == 0 || res.Failures[0].Screenshot == "" {
			t.Fatalf("expected failure screenshot path, got %+v", res.Failures)
		}
		info, statErr := os.Stat(res.Failures[0].Screenshot)
		if statErr != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty screenshot at %s, err=%v", res.Failures[0].Screenshot, statErr)
		}
	})

	t.Run("3_Trap_ExpectedDialog_Pass_And_MissingDialog_Fail", func(t *testing.T) {
		tcPass := &spec.TestCaseSpec{
			ID:   "trap_confirm_ok",
			Name: "Expected confirm accepted",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/trap-confirm"},
				{Action: "expect_dialog", ExpectDialog: &spec.DialogExpectation{Action: "accept", MessageContains: "Yakin hapus?"}},
				{Action: "click", Selector: "#btn-del"},
				{Action: "assert_text", Selector: "#msg", Exact: true, Value: "Terhapus"},
			},
		}
		resPass, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tcPass})
		if err != nil || resPass.Passed != 1 || resPass.Failed != 0 {
			t.Fatalf("expected PASS for handled confirm, got res=%+v err=%v", resPass, err)
		}

		tcMissing := &spec.TestCaseSpec{
			ID:   "trap_confirm_missing",
			Name: "Expected dialog never fires",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/trap-no-dialog"},
				{Action: "expect_dialog", ExpectDialog: &spec.DialogExpectation{Action: "accept"}},
				{Action: "click", Selector: "#btn-noop"},
			},
		}
		resMissing, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tcMissing})
		if err != nil || resMissing.Failed != 1 {
			t.Fatalf("expected FAIL when expected dialog never fired, got res=%+v err=%v", resMissing, err)
		}
	})

	t.Run("4_Trap_ConsoleError_And_UncaughtPageError", func(t *testing.T) {
		tc := &spec.TestCaseSpec{
			ID:   "trap_console",
			Name: "Console error & pageerror",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/trap-console-js"},
				{Action: "wait", Ms: 100},
			},
		}
		res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tc})
		if err != nil || res.Failed != 1 {
			t.Fatalf("expected FAIL on console/page error, got res=%+v err=%v", res, err)
		}
		hasConsole, hasPageErr := false, false
		for _, v := range res.GuardViolations {
			if v.Category == "console_error" {
				hasConsole = true
			}
			if v.Category == "page_error" {
				hasPageErr = true
			}
		}
		if !hasConsole || !hasPageErr {
			t.Fatalf("expected both console_error and page_error, got %+v", res.GuardViolations)
		}
	})

	t.Run("5_Trap_AJAX_HTTP500", func(t *testing.T) {
		tc := &spec.TestCaseSpec{
			ID:   "trap_ajax_500",
			Name: "AJAX POST returns 500",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/trap-ajax-500"},
				{Action: "click", Selector: "#btn-save"},
				{Action: "wait", Ms: 150},
			},
		}
		res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tc})
		if err != nil || res.Failed != 1 {
			t.Fatalf("expected FAIL on AJAX 500, got res=%+v err=%v", res, err)
		}
		found500 := false
		for _, v := range res.GuardViolations {
			if v.Category == "http_error" && v.Status == 500 && strings.Contains(v.URL, "/simpan") {
				found500 = true
			}
		}
		if !found500 {
			t.Fatalf("expected http_error 500 for /simpan, got %+v", res.GuardViolations)
		}
	})

	t.Run("6_Trap_DOM_Whoops_SQLSTATE_And_BlankPage", func(t *testing.T) {
		cases := []*spec.TestCaseSpec{
			{
				ID:   "trap_whoops",
				Name: "PHP Whoops & SQLSTATE",
				Type: "ui",
				Steps: []spec.Step{
					{Action: "goto", URL: "/trap-dom-whoops"},
				},
			},
			{
				ID:   "trap_blank",
				Name: "Blank white page",
				Type: "ui",
				Steps: []spec.Step{
					{Action: "goto", URL: "/trap-blank"},
				},
			},
		}
		res, err := runner.RunSpecSuite(ctx, proj, cases)
		if err != nil || res.Failed != 2 || res.Passed != 0 {
			t.Fatalf("expected 2 failures for DOM error and blank page, got res=%+v err=%v", res, err)
		}
	})

	t.Run("7_Trap_AppLogDeltaCheck", func(t *testing.T) {
		// Pre-populated old CRITICAL line was already there before run -> clean page must PASS
		tcClean := &spec.TestCaseSpec{
			ID:   "log_clean",
			Name: "Clean page ignores old log error",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/trap-confirm"},
			},
		}
		resClean, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tcClean})
		if err != nil || resClean.Passed != 1 || resClean.Failed != 0 {
			t.Fatalf("expected clean page to PASS ignoring old log error, got res=%+v err=%v", resClean, err)
		}

		// Endpoint appends NEW CRITICAL line -> must FAIL with app_log_error
		tcWrite := &spec.TestCaseSpec{
			ID:   "log_new_critical",
			Name: "Page appends CRITICAL to log",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/trap-log-write"},
			},
		}
		resWrite, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tcWrite})
		if err != nil || resWrite.Failed != 1 {
			t.Fatalf("expected FAIL when new CRITICAL appended to log, got res=%+v err=%v", resWrite, err)
		}
		foundLogErr := false
		for _, v := range resWrite.GuardViolations {
			if v.Category == "app_log_error" {
				foundLogErr = true
			}
		}
		if !foundLogErr {
			t.Fatalf("expected app_log_error violation, got %+v", resWrite.GuardViolations)
		}
	})

	t.Run("8_Trap_ExpectDownload_Valid_And_ZeroBytes", func(t *testing.T) {
		tcOK := &spec.TestCaseSpec{
			ID:   "dl_ok",
			Name: "Valid CSV download",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/trap-download"},
				{
					Action:   "expect_download",
					Selector: "#dl-ok",
					Download: &spec.DownloadExpectation{FilenameContains: "laporan-usulan", MinBytes: 5},
				},
			},
		}
		resOK, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tcOK})
		if err != nil || resOK.Passed != 1 || resOK.Failed != 0 {
			t.Fatalf("expected valid download PASS, got res=%+v err=%v", resOK, err)
		}

		tcEmpty := &spec.TestCaseSpec{
			ID:   "dl_empty",
			Name: "Empty 0-byte download",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/trap-download"},
				{
					Action:   "expect_download",
					Selector: "#dl-empty",
					Download: &spec.DownloadExpectation{MinBytes: 1},
				},
			},
		}
		resEmpty, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tcEmpty})
		if err != nil || resEmpty.Failed != 1 {
			t.Fatalf("expected 0-byte download FAIL, got res=%+v err=%v", resEmpty, err)
		}
	})

	t.Run("9_Trap_SafetyHostBlock", func(t *testing.T) {
		tcBlocked := &spec.TestCaseSpec{
			ID:   "safety_block",
			Name: "Blocked DB/prod host",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "http://10.15.36.191/admin"},
			},
		}
		_, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tcBlocked})
		if err == nil || !strings.Contains(err.Error(), "safety block") {
			t.Fatalf("expected safety block error before browser launch, got err=%v", err)
		}
	})
}
