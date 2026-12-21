package agent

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

	"github.com/go-go-golems/gotest-agent/internal/spec"
)

func TestAdvancedRecorderAndVisibleFirstReplay(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome recorder/replay test in short mode")
	}

	var mu sync.Mutex
	autoDoneCh := make(chan struct{})
	var closeOnce sync.Once

	mux := http.NewServeMux()
	isAutoRec := func(r *http.Request) bool {
		if r.URL.Query().Get("rec") == "1" {
			return true
		}
		c, err := r.Cookie("auto_rec")
		return err == nil && c.Value == "1"
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("rec") == "1" {
			http.SetCookie(w, &http.Cookie{Name: "auto_rec", Value: "1", Path: "/"})
		}
		autoScript := ""
		if isAutoRec(r) {
			autoScript = `<script>
				setTimeout(function () {
					var a = document.querySelector('#nav_desktop a.btn');
					if (a) a.click();
				}, 350);
			</script>`
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!DOCTYPE html>
<html>
<head><title>Beranda Test</title></head>
<body>
  <nav>
    <div id="nav_mobile" style="display:none">
      <a href="/login" class="btn btn-sm btn-primary">Login</a>
    </div>
    <div id="nav_desktop">
      <a href="/login" class="btn btn-sm btn-primary">Login</a>
    </div>
  </nav>
  <main><h1>Beranda E-Lang</h1></main>
  %s
</body>
</html>`, autoScript)
	})

	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			user := r.FormValue("username")
			http.SetCookie(w, &http.Cookie{Name: "sess_user", Value: user, Path: "/"})
			http.Redirect(w, r, "/dashboard", http.StatusFound)
			return
		}
		autoScript := ""
		if isAutoRec(r) {
			autoScript = `<script>
				setTimeout(function () {
					var inp = document.getElementById('exampleInputEmail');
					inp.focus();
					inp.value = '200090';
					inp.dispatchEvent(new Event('input', { bubbles: true }));
					// Click submit immediately without blurring inp first
					document.getElementById('btnSubmit').click();
				}, 350);
			</script>`
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!DOCTYPE html>
<html>
<head><title>Login</title></head>
<body>
  <form method="post" action="/login">
    <input type="text" id="exampleInputEmail" name="username" placeholder="Username">
    <button type="submit" id="btnSubmit">Masuk Sekarang</button>
  </form>
  %s
</body>
</html>`, autoScript)
	})

	mux.HandleFunc("/dashboard", func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("sess_user")
		if err != nil || c.Value != "200090" {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		autoScript := ""
		if isAutoRec(r) {
			autoScript = `<script>
				setTimeout(function () {
					var box = document.getElementById('filterBox');
					box.focus();
					box.value = 'uji';
					box.dispatchEvent(new Event('input', { bubbles: true }));
					box.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
					fetch('/rec-done').catch(function () {});
				}, 350);
			</script>`
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!DOCTYPE html>
<html>
<head><title>Dashboard</title></head>
<body>
  <h1 id="dashHeading">Selamat datang 200090</h1>
  <input type="text" id="filterBox" placeholder="Cari paket">
  <div id="statusMsg">Ready</div>
  <script>
    document.getElementById('filterBox').addEventListener('keydown', function (e) {
      if (e.key === 'Escape') {
        document.getElementById('statusMsg').textContent = 'Escaped';
      }
    });
  </script>
  %s
</body>
</html>`, autoScript)
	})

	mux.HandleFunc("/rec-done", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		closeOnce.Do(func() { close(autoDoneCh) })
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	// 1. Visible-first replay must skip hidden mobile link and click visible desktop link.
	t.Run("VisibleFirstReplay_SkipsHiddenMobileLink", func(t *testing.T) {
		tmpDir := t.TempDir()
		proj := spec.DefaultProjectConfig("visible-first-test", srv.URL)
		proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
		tc := &spec.TestCaseSpec{
			ID:   "visible_first_login_link",
			Name: "Click text=Login clicks visible desktop link and ignores hidden mobile link",
			Type: "ui",
			Steps: []spec.Step{
				{Name: "Open /", Action: "goto", URL: "/"},
				{Name: "Click text=Login", Action: "click", Selector: `text="Login"`},
				{Name: "Verify arrived at /login", Action: "assert_url", Contains: "/login"},
				{Name: "Verify username input visible", Action: "assert_visible", Selector: "#exampleInputEmail"},
			},
		}

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		runner := NewNativePlaywrightRunner(PlaywrightOptions{
			Headless:     true,
			ArtifactsDir: filepath.Join(tmpDir, "artifacts"),
			StrictMode:   true,
		})
		res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{tc})
		if err != nil {
			t.Fatalf("RunSpecSuite error: %v", err)
		}
		if res.Failed != 0 || res.Passed != 1 || len(res.GuardViolations) > 0 {
			t.Fatalf("expected PASS with 0 guard violations, got passed=%d failed=%d failures=%+v guards=%+v",
				res.Passed, res.Failed, res.Failures, res.GuardViolations)
		}
	})

	// 2. End-to-end headless recorder captures unique selector, flushes keyboard input before click/Escape,
	// turns click redirects into wait_for_url, and replays cleanly with zero changes to interaction steps.
	t.Run("AdvancedRecorder_UniqueSelector_KeyboardFlush_SmartNav_AndReplay", func(t *testing.T) {
		recCtx, recCancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer recCancel()

		sess, err := StartRecorder(recCtx, RecordOptions{
			TargetURL:      srv.URL + "/?rec=1",
			BaseURL:        srv.URL,
			ViewportWidth:  1280,
			ViewportHeight: 720,
			Headless:       true,
			Safety:         spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}},
		})
		if err != nil {
			t.Fatalf("StartRecorder failed: %v", err)
		}

		select {
		case <-autoDoneCh:
			// Give Playwright exposeBinding a brief moment to deliver the last Escape step.
			time.Sleep(250 * time.Millisecond)
		case <-time.After(25 * time.Second):
			_, _ = sess.Stop()
			t.Fatal("timed out waiting for headless recording sequence to complete")
		}

		steps, recErr := sess.Stop()
		if recErr != nil {
			t.Fatalf("Recorder Stop error: %v", recErr)
		}
		if len(steps) < 7 {
			t.Fatalf("expected at least 7 recorded steps, got %d: %+v", len(steps), steps)
		}

		var (
			sawDesktopClick bool
			fillUserIdx     = -1
			submitClickIdx  = -1
			fillFilterIdx   = -1
			pressEscIdx     = -1
			sawWaitForLogin bool
			sawWaitForDash  bool
			extraGotoCount  int
		)

		for i, st := range steps {
			switch st.Action {
			case "goto":
				if i > 0 {
					extraGotoCount++
				}
			case "wait_for_url":
				if strings.Contains(st.URL, "/login") {
					sawWaitForLogin = true
				}
				if strings.Contains(st.URL, "/dashboard") {
					sawWaitForDash = true
				}
			case "click":
				if strings.Contains(st.Name, "Login") {
					if st.Selector == `text="Login"` || st.Selector == "text='Login'" {
						t.Fatalf("recorder emitted ambiguous %q despite hidden duplicate; want unique CSS selector", st.Selector)
					}
					if !strings.Contains(st.Selector, "nav_desktop") {
						t.Fatalf("expected desktop login selector anchored to #nav_desktop, got %q", st.Selector)
					}
					sawDesktopClick = true
				}
				if st.Selector == "#btnSubmit" {
					submitClickIdx = i
				}
			case "fill":
				if strings.Contains(st.Selector, "username") || st.Selector == "#exampleInputEmail" {
					if st.Value != "200090" {
						t.Fatalf("expected fill value '200090', got %q", st.Value)
					}
					fillUserIdx = i
				}
				if st.Selector == "#filterBox" && st.Value == "uji" {
					fillFilterIdx = i
				}
			case "press":
				if st.Key == "Escape" {
					pressEscIdx = i
				}
			}
		}

		if !sawDesktopClick {
			t.Fatalf("missing unique desktop Login click in steps: %+v", steps)
		}
		if extraGotoCount > 0 {
			t.Fatalf("expected 0 extra goto steps on click-triggered redirects, got %d in %+v", extraGotoCount, steps)
		}
		if !sawWaitForLogin || !sawWaitForDash {
			t.Fatalf("expected wait_for_url for /login (%v) and /dashboard (%v), steps: %+v", sawWaitForLogin, sawWaitForDash, steps)
		}
		if fillUserIdx == -1 || submitClickIdx == -1 || fillUserIdx > submitClickIdx {
			t.Fatalf("expected fill username (%d) BEFORE click #btnSubmit (%d), steps: %+v", fillUserIdx, submitClickIdx, steps)
		}
		if fillFilterIdx == -1 || pressEscIdx == -1 || fillFilterIdx > pressEscIdx {
			t.Fatalf("expected fill #filterBox (%d) BEFORE press Escape (%d), steps: %+v", fillFilterIdx, pressEscIdx, steps)
		}

		// Replay recorded steps in fresh clean Chrome context (without ?rec=1 auto-script).
		replaySteps := make([]spec.Step, len(steps))
		copy(replaySteps, steps)
		if replaySteps[0].Action == "goto" {
			replaySteps[0].URL = "/"
		}
		replaySteps = append(replaySteps, spec.Step{
			Name:     "Verify Escape listener triggered",
			Action:   "assert_text",
			Selector: "#statusMsg",
			Contains: "Escaped",
		})

		tmpDir := t.TempDir()
		proj := spec.DefaultProjectConfig("recorder-replay-test", srv.URL)
		proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
		tc := &spec.TestCaseSpec{
			ID:    "replayed_flow",
			Name:  "Replayed Recorded Flow",
			Type:  "ui",
			Steps: replaySteps,
		}

		// Ensure YAML serialization also works cleanly
		yamlBytes, err := BuildRecordedCaseYAML(tc.ID, tc.Name, "uat", replaySteps)
		if err != nil {
			t.Fatalf("BuildRecordedCaseYAML: %v", err)
		}
		yamlPath := filepath.Join(tmpDir, "recorded.yaml")
		if err := os.WriteFile(yamlPath, yamlBytes, 0644); err != nil {
			t.Fatal(err)
		}

		repCtx, repCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer repCancel()
		runner := NewNativePlaywrightRunner(PlaywrightOptions{
			Headless:     true,
			ArtifactsDir: filepath.Join(tmpDir, "artifacts"),
			StrictMode:   true,
		})
		res, err := runner.RunSpecSuite(repCtx, proj, []*spec.TestCaseSpec{tc})
		if err != nil {
			t.Fatalf("Replay RunSpecSuite error: %v", err)
		}
		if res.Failed != 0 || res.Passed != 1 || len(res.GuardViolations) > 0 {
			t.Fatalf("replay failed: passed=%d failed=%d failures=%+v guards=%+v\nsteps=%s",
				res.Passed, res.Failed, res.Failures, res.GuardViolations, string(yamlBytes))
		}
	})

	// 3. Password option: masked to ${PASSWORD} by default, literal value when RecordPasswords=true.
	t.Run("Recorder_PasswordOption_DefaultMasked_And_ExplicitLiteral", func(t *testing.T) {
		for _, recPass := range []bool{false, true} {
			pwDone := make(chan struct{})
			var pwOnce sync.Once

			pwMux := http.NewServeMux()
			pwMux.HandleFunc("/pw-login", func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					_ = r.ParseForm()
					if r.FormValue("password") == "rahasia_lokal_123" {
						http.Redirect(w, r, "/pw-ok", http.StatusFound)
						return
					}
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				auto := ""
				if r.URL.Query().Get("rec") == "1" {
					http.SetCookie(w, &http.Cookie{Name: "pw_rec", Value: "1", Path: "/"})
					auto = `<script>
						setTimeout(function () {
							var u = document.getElementById('uInput');
							var p = document.getElementById('pwInput');
							u.focus(); u.value = '200090';
							u.dispatchEvent(new Event('input', { bubbles: true }));
							p.focus(); p.value = 'rahasia_lokal_123';
							p.dispatchEvent(new Event('input', { bubbles: true }));
							document.getElementById('pwSubmit').click();
						}, 350);
					</script>`
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				fmt.Fprintf(w, `<!DOCTYPE html><html><body>
					<form method="post" action="/pw-login">
						<input type="text" id="uInput" name="username">
						<input type="password" id="pwInput" name="password">
						<button type="submit" id="pwSubmit">Login</button>
					</form>%s
				</body></html>`, auto)
			})
			pwMux.HandleFunc("/pw-ok", func(w http.ResponseWriter, r *http.Request) {
				doneScript := ""
				if c, err := r.Cookie("pw_rec"); err == nil && c.Value == "1" {
					doneScript = `<script>setTimeout(function () { fetch('/pw-done').catch(function(){}); }, 200);</script>`
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				fmt.Fprintf(w, `<!DOCTYPE html><html><body><h1 id="okHeading">Login OK</h1>%s</body></html>`, doneScript)
			})
			pwMux.HandleFunc("/pw-done", func(w http.ResponseWriter, r *http.Request) {
				pwOnce.Do(func() { close(pwDone) })
				w.WriteHeader(http.StatusNoContent)
			})

			pwSrv := httptest.NewServer(pwMux)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			sess, err := StartRecorder(ctx, RecordOptions{
				TargetURL:       pwSrv.URL + "/pw-login?rec=1",
				BaseURL:         pwSrv.URL,
				Headless:        true,
				RecordPasswords: recPass,
				Safety:          spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}},
			})
			if err != nil {
				cancel()
				pwSrv.Close()
				t.Fatalf("StartRecorder(recPass=%v) failed: %v", recPass, err)
			}

			select {
			case <-pwDone:
				time.Sleep(250 * time.Millisecond)
			case <-time.After(20 * time.Second):
				_, _ = sess.Stop()
				cancel()
				pwSrv.Close()
				t.Fatalf("timeout waiting password recorder (recPass=%v)", recPass)
			}

			steps, recErr := sess.Stop()
			cancel()
			if recErr != nil {
				pwSrv.Close()
				t.Fatalf("Stop(recPass=%v) err: %v", recPass, recErr)
			}

			var pwVal string
			for _, st := range steps {
				if st.Action == "fill" && (st.Selector == "#pwInput" || strings.Contains(st.Selector, "password")) {
					pwVal = st.Value
					break
				}
			}
			want := "${PASSWORD}"
			if recPass {
				want = "rahasia_lokal_123"
			}
			if pwVal != want {
				pwSrv.Close()
				t.Fatalf("recPass=%v: expected password step value %q, got %q (steps=%+v)", recPass, want, pwVal, steps)
			}

			if recPass {
				replaySteps := make([]spec.Step, len(steps))
				copy(replaySteps, steps)
				if replaySteps[0].Action == "goto" {
					replaySteps[0].URL = "/pw-login"
				}
				replaySteps = append(replaySteps, spec.Step{
					Name: "Verify login OK", Action: "assert_text", Selector: "#okHeading", Contains: "Login OK",
				})
				proj := spec.DefaultProjectConfig("literal-pass-replay", pwSrv.URL)
				proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
				runner := NewNativePlaywrightRunner(PlaywrightOptions{
					Headless:     true,
					ArtifactsDir: filepath.Join(t.TempDir(), "artifacts"),
					StrictMode:   true,
				})
				rCtx, rCancel := context.WithTimeout(context.Background(), 20*time.Second)
				res, err := runner.RunSpecSuite(rCtx, proj, []*spec.TestCaseSpec{{
					ID: "literal_pass_login", Name: "Literal password replay", Type: "ui", Steps: replaySteps,
				}})
				rCancel()
				if err != nil || res.Failed != 0 || res.Passed != 1 || len(res.GuardViolations) > 0 {
					pwSrv.Close()
					t.Fatalf("literal password replay failed: err=%v passed=%d failed=%d failures=%+v guards=%+v",
						err, res.Passed, res.Failed, res.Failures, res.GuardViolations)
				}
			}
			pwSrv.Close()
		}
	})

	// 4. Enter submit inside a form must NOT emit a duplicate Fill on blur/change or synthetic Click (detail=0).
	t.Run("Recorder_EnterSubmit_NoDuplicateFillOrSyntheticClick", func(t *testing.T) {
		doneCh := make(chan struct{})
		var doneOnce sync.Once

		emux := http.NewServeMux()
		emux.HandleFunc("/enter-login", func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				http.Redirect(w, r, "/enter-ok", http.StatusFound)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><body>
				<form id="eForm" method="post" action="/enter-login">
					<input type="password" id="pwInput" name="password">
					<button type="submit" id="pwSubmit">Login</button>
				</form>
				<script>
					setTimeout(function () {
						var p = document.getElementById('pwInput');
						p.focus();
						p.value = 'lokal_enter_123';
						p.dispatchEvent(new Event('input', { bubbles: true }));
						p.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
						// Simulate browser post-Enter change event + implicit synthetic click (detail=0)
						p.dispatchEvent(new Event('change', { bubbles: true }));
						document.getElementById('pwSubmit').dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 0 }));
						setTimeout(function () { document.getElementById('eForm').submit(); }, 30);
					}, 350);
				</script>
			</body></html>`))
		})
		emux.HandleFunc("/enter-ok", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><h1>OK</h1><script>setTimeout(function(){ fetch('/enter-done').catch(function(){}); }, 200);</script></body></html>`))
		})
		emux.HandleFunc("/enter-done", func(w http.ResponseWriter, r *http.Request) {
			doneOnce.Do(func() { close(doneCh) })
			w.WriteHeader(http.StatusNoContent)
		})

		esrv := httptest.NewServer(emux)
		defer esrv.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		sess, err := StartRecorder(ctx, RecordOptions{
			TargetURL:       esrv.URL + "/enter-login",
			BaseURL:         esrv.URL,
			Headless:        true,
			RecordPasswords: true,
			Safety:          spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}},
		})
		if err != nil {
			t.Fatalf("StartRecorder: %v", err)
		}

		select {
		case <-doneCh:
			time.Sleep(200 * time.Millisecond)
		case <-time.After(20 * time.Second):
			_, _ = sess.Stop()
			t.Fatal("timeout waiting enter submit test")
		}

		steps, err := sess.Stop()
		if err != nil {
			t.Fatalf("Stop: %v", err)
		}

		var fillCount, pressEnterIdx, postEnterClickCount int
		pressEnterIdx = -1
		for i, st := range steps {
			if st.Action == "fill" && st.Selector == "#pwInput" {
				fillCount++
				if pressEnterIdx != -1 {
					t.Fatalf("unexpected duplicate fill AFTER press Enter: %+v", steps)
				}
			}
			if st.Action == "press" && st.Key == "Enter" {
				pressEnterIdx = i
			}
			if st.Action == "click" && st.Selector == "#pwSubmit" && pressEnterIdx != -1 {
				postEnterClickCount++
			}
		}
		if fillCount != 1 {
			t.Fatalf("expected exactly 1 fill step for #pwInput, got %d in %+v", fillCount, steps)
		}
		if pressEnterIdx == -1 {
			t.Fatalf("expected press Enter step, got %+v", steps)
		}
		if postEnterClickCount != 0 {
			t.Fatalf("expected 0 synthetic clicks on #pwSubmit after Enter, got %d in %+v", postEnterClickCount, steps)
		}
	})

	// 5. Quick-Assert toolbar (Alt+Click + Alt+U + Alt+S), click+fill coalesce, and semantic row selector resilience
	t.Run("Recorder_QuickAssertToolbar_CoalesceClickFill_And_SemanticRowSelector", func(t *testing.T) {
		qaDone := make(chan struct{})
		var qaOnce sync.Once
		var muRows sync.Mutex
		reordered := false

		qmux := http.NewServeMux()
		qmux.HandleFunc("/qa-table", func(w http.ResponseWriter, r *http.Request) {
			muRows.Lock()
			swapOrder := reordered
			muRows.Unlock()
			rowsHTML := `
				<tr class="dsb-paket"><td>1</td><td><b>Pengadaan Server</b></td><td><button type="button" class="btn-detail">Detail</button></td></tr>
				<tr class="dsb-paket"><td>2</td><td><b>Dukungan Seni Budaya</b></td><td><button type="button" class="btn-detail">Detail</button></td></tr>`
			if swapOrder {
				rowsHTML = `
				<tr class="dsb-paket"><td>1</td><td><b>Paket Baru Lain</b></td><td><button type="button" class="btn-detail">Detail</button></td></tr>
				<tr class="dsb-paket"><td>2</td><td><b>Pengadaan Server</b></td><td><button type="button" class="btn-detail">Detail</button></td></tr>
				<tr class="dsb-paket"><td>3</td><td><b>Dukungan Seni Budaya</b></td><td><button type="button" class="btn-detail">Detail</button></td></tr>`
			}
			auto := ""
			if r.URL.Query().Get("rec") == "1" {
				auto = `<script>
					setTimeout(function () {
						var box = document.getElementById('searchBox');
						// Simulate real focus click immediately followed by typing
						box.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 1 }));
						box.focus();
						box.value = 'Seni';
						box.dispatchEvent(new Event('input', { bubbles: true }));
						// Click Detail button in Dukungan Seni Budaya row
						var btns = document.querySelectorAll('tr.dsb-paket button.btn-detail');
						if (btns[1]) btns[1].click();
						// Alt+Click heading to emit assert_text
						var h = document.getElementById('pickedTitle');
						h.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, altKey: true, detail: 1 }));
						fetch('/qa-done').catch(function(){});
					}, 350);
				</script>`
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<!DOCTYPE html><html><body>
				<h2 id="pickedTitle">Belum dipilih</h2>
				<input type="text" id="searchBox" name="q" placeholder="Cari">
				<table><tbody>%s</tbody></table>
				<script>
					document.querySelectorAll('tr.dsb-paket button.btn-detail').forEach(function (btn) {
						btn.addEventListener('click', function () {
							var tr = btn.closest('tr');
							document.getElementById('pickedTitle').textContent = 'Dipilih: ' + tr.querySelector('b').textContent;
						});
					});
				</script>%s
			</body></html>`, rowsHTML, auto)
		})
		qmux.HandleFunc("/qa-done", func(w http.ResponseWriter, r *http.Request) {
			qaOnce.Do(func() { close(qaDone) })
			w.WriteHeader(http.StatusNoContent)
		})

		qsrv := httptest.NewServer(qmux)
		defer qsrv.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		sess, err := StartRecorder(ctx, RecordOptions{
			TargetURL: qsrv.URL + "/qa-table?rec=1",
			BaseURL:   qsrv.URL,
			Headless:  true,
			Safety:    spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}},
		})
		if err != nil {
			t.Fatalf("StartRecorder: %v", err)
		}
		select {
		case <-qaDone:
			time.Sleep(250 * time.Millisecond)
		case <-time.After(20 * time.Second):
			_, _ = sess.Stop()
			t.Fatal("timeout waiting quick-assert recorder")
		}
		steps, err := sess.Stop()
		if err != nil {
			t.Fatalf("Stop: %v", err)
		}

		var clickSearchCount, fillSearchCount, rowClickCount, rowFallbacksCount, assertTextCount int
		var rowSelector string
		for _, st := range steps {
			if st.Action == "click" && st.Selector == "#searchBox" {
				clickSearchCount++
			}
			if st.Action == "fill" && st.Selector == "#searchBox" {
				fillSearchCount++
			}
			if st.Action == "click" && strings.Contains(st.Selector, "has-text") {
				rowClickCount++
				rowSelector = st.Selector
				rowFallbacksCount = len(st.Fallbacks)
			}
			if st.Action == "assert_text" && st.Selector == "#pickedTitle" {
				assertTextCount++
			}
		}
		if clickSearchCount != 0 || fillSearchCount != 1 {
			t.Fatalf("expected click+#searchBox to coalesce into 1 fill step, got clicks=%d fills=%d steps=%+v", clickSearchCount, fillSearchCount, steps)
		}
		if rowClickCount != 1 || !strings.Contains(rowSelector, "Dukungan Seni Budaya") || rowFallbacksCount == 0 {
			t.Fatalf("expected semantic row selector for 'Dukungan Seni Budaya' with fallbacks, got count=%d sel=%q fallbacks=%d steps=%+v", rowClickCount, rowSelector, rowFallbacksCount, steps)
		}
		if assertTextCount != 1 {
			t.Fatalf("expected 1 Alt+Click assert_text step, got %d in %+v", assertTextCount, steps)
		}

		// Reorder the table rows BEFORE replaying! Semantic row selector must still pick 'Dukungan Seni Budaya'.
		muRows.Lock()
		reordered = true
		muRows.Unlock()

		replaySteps := make([]spec.Step, len(steps))
		copy(replaySteps, steps)
		if replaySteps[0].Action == "goto" {
			replaySteps[0].URL = "/qa-table"
		}
		proj := spec.DefaultProjectConfig("qa-semantic-replay", qsrv.URL)
		proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
		runner := NewNativePlaywrightRunner(PlaywrightOptions{
			Headless:     true,
			ArtifactsDir: filepath.Join(t.TempDir(), "artifacts"),
			StrictMode:   true,
		})
		res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{{
			ID: "semantic_replay", Name: "Semantic Row Replay After Reorder", Type: "ui", Steps: replaySteps,
		}})
		if err != nil || res.Failed != 0 || res.Passed != 1 {
			t.Fatalf("replay failed after row reorder: err=%v res=%+v steps=%+v", err, res, replaySteps)
		}
	})

	// 6. Auto-Vault stores password in .env.local (0600), rewrites YAML step to ${REC_PASS_...}, and replays with 0 manual env setup
	t.Run("Recorder_SecretFlag_And_AutoVault_OneClickReplay", func(t *testing.T) {
		vDone := make(chan struct{})
		var vOnce sync.Once
		vmux := http.NewServeMux()
		vmux.HandleFunc("/v-login", func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				_ = r.ParseForm()
				if r.FormValue("password") == "vault_secret_xyz" {
					http.Redirect(w, r, "/v-home", http.StatusFound)
					return
				}
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			auto := ""
			if r.URL.Query().Get("rec") == "1" {
				auto = `<script>
					setTimeout(function () {
						var p = document.getElementById('vPass');
						p.focus(); p.value = 'vault_secret_xyz';
						p.dispatchEvent(new Event('input', { bubbles: true }));
						document.getElementById('vBtn').click();
					}, 350);
				</script>`
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<!DOCTYPE html><html><body>
				<form method="post" action="/v-login">
					<input type="password" id="vPass" name="password">
					<button type="submit" id="vBtn">Masuk</button>
				</form>%s
			</body></html>`, auto)
		})
		vmux.HandleFunc("/v-home", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><h1 id="vWelcome">Welcome</h1><script>setTimeout(function(){ fetch('/v-done').catch(function(){}); }, 200);</script></body></html>`))
		})
		vmux.HandleFunc("/v-done", func(w http.ResponseWriter, r *http.Request) {
			vOnce.Do(func() { close(vDone) })
			w.WriteHeader(http.StatusNoContent)
		})

		vsrv := httptest.NewServer(vmux)
		defer vsrv.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		sess, err := StartRecorder(ctx, RecordOptions{
			TargetURL:       vsrv.URL + "/v-login?rec=1",
			BaseURL:         vsrv.URL,
			Headless:        true,
			RecordPasswords: true,
			Safety:          spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}},
		})
		if err != nil {
			t.Fatalf("StartRecorder: %v", err)
		}
		select {
		case <-vDone:
			time.Sleep(200 * time.Millisecond)
		case <-time.After(20 * time.Second):
			_, _ = sess.Stop()
			t.Fatal("timeout waiting vault recorder")
		}
		steps, err := sess.Stop()
		if err != nil {
			t.Fatalf("Stop: %v", err)
		}

		projDir := t.TempDir()
		vaulted, keys, envPath, err := spec.VaultPasswordSteps(projDir, "vault_flow", steps)
		if err != nil {
			t.Fatalf("VaultPasswordSteps: %v", err)
		}
		if len(keys) != 1 || keys[0] != "REC_PASS_VAULT_FLOW" {
			t.Fatalf("expected [REC_PASS_VAULT_FLOW], got %+v", keys)
		}
		yamlBytes, err := BuildRecordedCaseYAML("vault_flow", "Vault Flow", "auth", vaulted)
		if err != nil {
			t.Fatalf("BuildRecordedCaseYAML: %v", err)
		}
		if strings.Contains(string(yamlBytes), "vault_secret_xyz") {
			t.Fatalf("literal secret leaked into generated YAML:\n%s", string(yamlBytes))
		}
		if !strings.Contains(string(yamlBytes), "${REC_PASS_VAULT_FLOW}") {
			t.Fatalf("expected placeholder ${REC_PASS_VAULT_FLOW} in YAML:\n%s", string(yamlBytes))
		}
		info, _ := os.Stat(envPath)
		if info.Mode().Perm() != 0600 {
			t.Fatalf("expected .env.local perms 0600, got %o", info.Mode().Perm())
		}

		if vaulted[0].Action == "goto" {
			vaulted[0].URL = "/v-login"
		}
		vaulted = append(vaulted, spec.Step{Name: "Verify Welcome", Action: "assert_text", Selector: "#vWelcome", Contains: "Welcome"})

		proj := spec.DefaultProjectConfig("vault-replay", vsrv.URL)
		proj.Dir = projDir
		proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
		runner := NewNativePlaywrightRunner(PlaywrightOptions{
			Headless:     true,
			ArtifactsDir: filepath.Join(t.TempDir(), "artifacts"),
			StrictMode:   true,
		})
		res, err := runner.RunSpecSuite(ctx, proj, []*spec.TestCaseSpec{{
			ID: "vault_flow", Name: "Vault Replay", Type: "ui", Steps: vaulted,
		}})
		if err != nil || res.Failed != 0 || res.Passed != 1 {
			t.Fatalf("expected auto-vaulted flow to replay cleanly without os.Setenv: err=%v res=%+v", err, res)
		}
	})
}
