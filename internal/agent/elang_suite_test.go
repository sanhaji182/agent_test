package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/spec"
)

func TestElangSpecSuite_LoadSafetyAndSimulatedE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome E-Lang spec simulation in short mode")
	}

	specDir := filepath.Join("..", "..", "specs", "elang")
	proj, err := spec.LoadProject(specDir)
	if err != nil {
		t.Fatalf("LoadProject(%s): %v", specDir, err)
	}
	if proj.Name != "elang" {
		t.Fatalf("expected project name 'elang', got %q", proj.Name)
	}
	if len(proj.AuthProfiles) != 16 {
		t.Fatalf("expected 16 E-Lang auth_profiles, got %d", len(proj.AuthProfiles))
	}

	cases, err := spec.DiscoverCases(specDir)
	if err != nil {
		t.Fatalf("DiscoverCases(%s): %v", specDir, err)
	}
	if len(cases) != 40 {
		t.Fatalf("expected 40 E-Lang cases, got %d", len(cases))
	}

	seenIDs := make(map[string]bool, len(cases))
	for _, tc := range cases {
		if seenIDs[tc.ID] {
			t.Fatalf("duplicate case ID %q", tc.ID)
		}
		seenIDs[tc.ID] = true
	}

	// Verify SafetyConfig blocks dev/prod E-Lang servers and allows localhost sandbox.
	for _, blocked := range []string{
		"http://10.15.36.191:6432/dasbor",
		"http://10.15.38.24/login",
		"https://elang-bppbj.jakarta.go.id/",
		"https://bppbj-dev5.jakarta.go.id/dasbor",
	} {
		if err := spec.ValidateTargetURL(blocked, proj.Safety); err == nil {
			t.Fatalf("expected safety block for %q, got nil", blocked)
		}
	}
	for _, allowed := range []string{
		"http://localhost:8082/dasbor",
		"http://127.0.0.1:8082/login",
	} {
		if err := spec.ValidateTargetURL(allowed, proj.Safety); err != nil {
			t.Fatalf("expected %q to pass safety check, got: %v", allowed, err)
		}
	}

	// Start offline simulator implementing authentic E-Lang DOM & JSON contracts.
	srv := newElangSimulatorServer()
	defer srv.Close()

	tmpDir := t.TempDir()
	authDir := filepath.Join(tmpDir, ".auth")
	if err := os.MkdirAll(authDir, 0755); err != nil {
		t.Fatal(err)
	}

	testProj := *proj
	testProj.Dir = tmpDir
	testProj.BaseURL = srv.URL
	testProj.Safety = spec.SafetyConfig{
		AllowedHosts: []string{"127.0.0.1", "localhost"},
		DenyHosts:    append([]string(nil), proj.Safety.DenyHosts...),
	}
	testProj.LogCheck = spec.LogCheckConfig{
		Enabled:      true,
		PathTemplate: filepath.Join(tmpDir, "log-{{date:2006-01-02}}.log"),
		FailPatterns: []string{"CRITICAL", "ERROR"},
	}

	clonedProfiles := make(map[string]spec.AuthProfile, len(proj.AuthProfiles))
	for name, prof := range proj.AuthProfiles {
		p := prof
		p.StorageState = filepath.Join(authDir, name+".json")
		clonedProfiles[name] = p
	}
	testProj.AuthProfiles = clonedProfiles

	var uiCases, apiCases []*spec.TestCaseSpec
	for _, tc := range cases {
		if tc.Type == "api" {
			apiCases = append(apiCases, tc)
		} else {
			uiCases = append(uiCases, tc)
		}
	}
	if len(uiCases) != 36 || len(apiCases) != 4 {
		t.Fatalf("unexpected UI/API split: got %d UI and %d API", len(uiCases), len(apiCases))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	pwRunner := NewNativePlaywrightRunner(PlaywrightOptions{
		Headless:     true,
		ArtifactsDir: filepath.Join(tmpDir, "artifacts"),
		StrictMode:   true,
	})

	// Test bulk RunAllAuthProfiles
	bulkRes := pwRunner.RunAllAuthProfiles(ctx, &testProj)
	if len(bulkRes) != 16 {
		t.Fatalf("expected 16 bulk auth results, got %d", len(bulkRes))
	}
	for profName, pErr := range bulkRes {
		if pErr != nil {
			t.Fatalf("RunAllAuthProfiles(%s) failed: %v", profName, pErr)
		}
	}

	uiRes, err := pwRunner.RunSpecSuite(ctx, &testProj, uiCases)
	if err != nil {
		t.Fatalf("Playwright RunSpecSuite error: %v", err)
	}
	if uiRes.Failed != 0 || uiRes.Passed != len(uiCases) || len(uiRes.GuardViolations) > 0 {
		t.Fatalf("UI suite failed: passed=%d failed=%d failures=%+v guards=%+v",
			uiRes.Passed, uiRes.Failed, uiRes.Failures, uiRes.GuardViolations)
	}

	apiRunner := NewNativeAPIRunner(APIOptions{})
	apiRes, err := apiRunner.RunSpecSuite(ctx, &testProj, apiCases)
	if err != nil {
		t.Fatalf("APIRunner RunSpecSuite error: %v", err)
	}
	if apiRes.Failed != 0 || apiRes.Passed != len(apiCases) {
		t.Fatalf("API suite failed: passed=%d failed=%d failures=%+v",
			apiRes.Passed, apiRes.Failed, apiRes.Failures)
	}
}

func TestSwitchAuthMidCasePreservesVarsAndGuards(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome switch_auth test in short mode")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			u := r.FormValue("u")
			http.SetCookie(w, &http.Cookie{Name: "role", Value: u, Path: "/"})
			http.Redirect(w, r, "/whoami", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<form method="post" action="/login"><input name="u"><button type="submit">Go</button></form>`))
	})
	mux.HandleFunc("/whoami", func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("role")
		role := "anon"
		if err == nil {
			role = c.Value
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<html><body><div id="role">%s</div><div id="pkg">PKT-2027-001</div></body></html>`, role)
	})
	mux.HandleFunc("/console-err", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><div id="ok">err</div><script>console.error("pre-switch boom");</script></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	tmpDir := t.TempDir()
	proj := spec.DefaultProjectConfig("switch-test", srv.URL)
	proj.Dir = tmpDir
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
	proj.AuthProfiles = map[string]spec.AuthProfile{
		"role_a": {
			StorageState:  filepath.Join(tmpDir, "a.json"),
			CheckURL:      "/whoami",
			CheckSelector: "#role",
			Steps: []spec.Step{
				{Action: "goto", URL: "/login"},
				{Action: "fill", Selector: "input[name='u']", Value: "roleA"},
				{Action: "click", Selector: "button[type='submit']"},
				{Action: "assert_text", Selector: "#role", Contains: "roleA"},
			},
		},
		"role_b": {
			StorageState:  filepath.Join(tmpDir, "b.json"),
			CheckURL:      "/whoami",
			CheckSelector: "#role",
			Steps: []spec.Step{
				{Action: "goto", URL: "/login"},
				{Action: "fill", Selector: "input[name='u']", Value: "roleB"},
				{Action: "click", Selector: "button[type='submit']"},
				{Action: "assert_text", Selector: "#role", Contains: "roleB"},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	runner := NewNativePlaywrightRunner(PlaywrightOptions{
		Headless:     true,
		ArtifactsDir: filepath.Join(tmpDir, "artifacts"),
		StrictMode:   true,
	})

	// 1. Positive switch_auth + shared var handoff across cases
	casesOK := []*spec.TestCaseSpec{
		{
			ID:          "switch_ok",
			Name:        "Switch Auth A -> B",
			Type:        "ui",
			AuthProfile: "role_a",
			Steps: []spec.Step{
				{Action: "goto", URL: "/whoami"},
				{Action: "assert_text", Selector: "#role", Contains: "roleA"},
				{Action: "extract_text", Selector: "#pkg", SaveAs: "kode_paket"},
				{Action: "switch_auth", Profile: "role_b"},
				{Action: "goto", URL: "/whoami?ref={{kode_paket}}"},
				{Action: "assert_text", Selector: "#role", Contains: "roleB"},
				{Action: "assert_url", Contains: "PKT-2027-001"},
			},
		},
		{
			ID:          "handoff_next_case",
			Name:        "Cross-case sharedState.vars",
			Type:        "ui",
			AuthProfile: "role_b",
			Steps: []spec.Step{
				{Action: "goto", URL: "/whoami?next={{kode_paket}}"},
				{Action: "assert_url", Contains: "PKT-2027-001"},
			},
		},
	}
	resOK, err := runner.RunSpecSuite(ctx, proj, casesOK)
	if err != nil {
		t.Fatalf("RunSpecSuite error: %v", err)
	}
	if resOK.Failed != 0 || resOK.Passed != 2 {
		t.Fatalf("expected 2 passed cases, got passed=%d failed=%d failures=%+v", resOK.Passed, resOK.Failed, resOK.Failures)
	}

	// 2. Guard violations accumulated BEFORE switch_auth MUST still fail the case
	casesGuard := []*spec.TestCaseSpec{
		{
			ID:          "switch_preserves_guards",
			Name:        "Switch Auth Preserves Guards",
			Type:        "ui",
			AuthProfile: "role_a",
			Steps: []spec.Step{
				{Action: "goto", URL: "/console-err"},
				{Action: "switch_auth", Profile: "role_b"},
				{Action: "goto", URL: "/whoami"},
			},
		},
	}
	resGuard, err := runner.RunSpecSuite(ctx, proj, casesGuard)
	if err != nil {
		t.Fatalf("RunSpecSuite guard test error: %v", err)
	}
	if resGuard.Failed != 1 {
		t.Fatalf("expected guard violation before switch_auth to fail case, got %+v", resGuard)
	}
}

func TestAuthProfileGantiPasswordDetection(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome ganti_password detection test in short mode")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			http.Redirect(w, r, "/akun/akun/ganti_password", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<form method="post" action="/login"><input name="username"><input name="password"><button type="submit">Login</button></form>`))
	})
	mux.HandleFunc("/akun/akun/ganti_password", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><h1>Ganti Password Wajib</h1></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	tmpDir := t.TempDir()
	proj := spec.DefaultProjectConfig("pwd-age-test", srv.URL)
	proj.Dir = tmpDir
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
	proj.AuthProfiles = map[string]spec.AuthProfile{
		"expired_role": {
			StorageState: filepath.Join(tmpDir, "expired.json"),
			Steps: []spec.Step{
				{Action: "goto", URL: "/login"},
				{Action: "fill", Selector: "input[name='username']", Value: "auditor"},
				{Action: "fill", Selector: "input[name='password']", Value: "x"},
				{Action: "click", Selector: "button[type='submit']"},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	runner := NewNativePlaywrightRunner(PlaywrightOptions{
		Headless:     true,
		ArtifactsDir: filepath.Join(tmpDir, "artifacts"),
		StrictMode:   true,
	})
	err := runner.RunAuthProfile(ctx, proj, "expired_role")
	if err == nil || !strings.Contains(err.Error(), "ganti_password") {
		t.Fatalf("expected actionable ganti_password error, got: %v", err)
	}
}

func newElangSimulatorServer() *httptest.Server {
	mux := http.NewServeMux()
	overrideActive := false

	requireSession := func(w http.ResponseWriter, r *http.Request) (string, bool) {
		c, err := r.Cookie("ci_session")
		if err != nil || strings.TrimSpace(c.Value) == "" {
			http.Redirect(w, r, "/login", http.StatusFound)
			return "", false
		}
		return c.Value, true
	}

	hasSatker := func(r *http.Request) bool {
		c, err := r.Cookie("ppk_satker")
		return err == nil && c.Value != ""
	}
	hasAuditorSatker := func(r *http.Request) bool {
		c, err := r.Cookie("auditor_satker")
		return err == nil && c.Value != ""
	}

	roleMetaForUser := func(user string) (string, string, string) {
		switch user {
		case "200090":
			return "super_admin", "semua", "Semua Wilayah"
		case "admin_raja":
			return "admin", "semua", "Semua Wilayah"
		case "kabppbj":
			return "ka_bppbj", "semua", "Semua Wilayah"
		case "timmonev":
			return "tim_monev", "semua", "Semua Wilayah"
		case "120079":
			return "ppk", "satker", "Satker PPK"
		case "kamanev":
			return "kasubbid_monev", "semua", "Semua Wilayah"
		case "kauppbj", "kauppbjjs":
			return "ka_uppbj", "wilayah", "Wilayah UPPBJ"
		case "katuuppbj", "katuuppbjjs":
			return "ka_tu_uppbj", "wilayah", "Wilayah UPPBJ"
		case "200000", "200010":
			return "pokja", "pokja", "Grup Pokja"
		case "188233":
			return "lainnya", "diri", "Diri sendiri"
		case "kappbj":
			return "monev_uppbj", "wilayah", "Wilayah UPPBJ"
		case "pp_balaikota":
			return "pejabat_pengadaan", "pejabat", "Penugasan PP"
		case "auditor", "121212":
			return "auditor", "auditor", "Penugasan Audit"
		default:
			return "lainnya", "diri", "Diri sendiri"
		}
	}

	renderPublic := func(title, heading string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<!DOCTYPE html><html><head><title>%s</title></head><body><h1>%s</h1><p>Portal Pengadaan Barang dan Jasa</p></body></html>`, title, heading)
		}
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		renderPublic("E-Lang | BPPBJ DKI Jakarta", "E-Lang Beranda")(w, r)
	})
	mux.HandleFunc("/profil", renderPublic("Tentang E-Lang", "Profil BPPBJ"))
	mux.HandleFunc("/kontak", renderPublic("Menghubungi Kami", "Kontak"))
	mux.HandleFunc("/home/berita", renderPublic("Pengumuman Terbaru", "Berita & Pengumuman"))
	mux.HandleFunc("/home/pusat_unduhan", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><title>Pusat Unduhan</title></head><body><h1>Pusat Unduhan</h1><table id="tablez" class="tabelku"><tbody><tr><td>Dokumen</td></tr></tbody></table></body></html>`))
	})
	mux.HandleFunc("/faq", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><title>FAQ</title></head><body><h1>FAQ</h1><div class="accordion" id="faqAccordion"><div class="accordion-item">Pertanyaan Umum</div></div></body></html>`))
	})

	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			user := strings.TrimSpace(r.FormValue("username"))
			if user == "" {
				user = "200090"
			}
			http.SetCookie(w, &http.Cookie{Name: "ci_session", Value: user, Path: "/"})
			switch user {
			case "120079":
				http.Redirect(w, r, "/ppk/dasbor", http.StatusFound)
			case "kamanev":
				http.Redirect(w, r, "/evaluasi/pengadaan", http.StatusFound)
			case "kabppbj":
				http.Redirect(w, r, "/bppbj/pengadaan", http.StatusFound)
			case "kauppbj", "kauppbjjs":
				http.Redirect(w, r, "/uppbj/pengadaan", http.StatusFound)
			case "katuuppbj", "katuuppbjjs":
				http.Redirect(w, r, "/uppbj/pengadaan/tu", http.StatusFound)
			case "200000", "200010":
				http.Redirect(w, r, "/pokja/pengadaan", http.StatusFound)
			case "pp_balaikota":
				http.Redirect(w, r, "/pp/pengadaan_nontender", http.StatusFound)
			case "auditor", "121212":
				http.Redirect(w, r, "/auditor/dasbor", http.StatusFound)
			default:
				http.Redirect(w, r, "/dasbor", http.StatusFound)
			}
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html>
<html>
<head><title>Login Administrator</title></head>
<body>
  <div id="PopupModal" class="modal fade show" style="display:block">
    <div class="modal-dialog"><div class="modal-content">
      <div class="modal-header">
        <h5 class="modal-title">Pengumuman E-Lang</h5>
        <button type="button" class="close" onclick="document.getElementById('PopupModal').style.display='none'">&times;</button>
      </div>
    </div></div>
  </div>
  <form method="post" action="/login">
    <input type="text" name="username" placeholder="Username">
    <input type="password" name="password" placeholder="Password">
    <button type="submit">Login</button>
  </form>
</body>
</html>`))
	})

	mux.HandleFunc("/login/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "ci_session", Value: "", Path: "/", MaxAge: -1})
		http.Redirect(w, r, "/login", http.StatusFound)
	})

	mux.HandleFunc("/ppk/dasbor", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			kd := r.FormValue("kd_satker")
			tok := r.FormValue("token_satker")
			if kd != "" && tok != "" {
				http.SetCookie(w, &http.Cookie{Name: "ppk_satker", Value: kd, Path: "/"})
			}
			http.Redirect(w, r, "/ppk/dasbor", http.StatusFound)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		accessCell := `<form method="post" action="/ppk/dasbor">
          <input type="hidden" name="kd_satker" value="1.04.0.00.0.00.01.0000">
          <input type="text" name="token_satker" maxlength="6" required>
          <button type="submit">Login Satker</button>
        </form>`
		if hasSatker(r) {
			accessCell = `<span class="badge bg-success">Akses sudah dibuka</span> <a href="/ppk/dasbor/logout">Keluar</a>`
		}
		fmt.Fprintf(w, `<!DOCTYPE html>
<html>
<head><title>Dasbor Satuan Kerja</title></head>
<body>
  <nav class="main-header"><a href="/login/logout">Logout</a></nav>
  <table class="table table-sm tabelku">
    <tbody>
      <tr><td>1</td><td>Dinas Pendidikan</td><td>1.04.0.00.0.00.01.0000</td><td>%s</td></tr>
    </tbody>
  </table>
</body>
</html>`, accessCell)
	})

	mux.HandleFunc("/dasbor", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html>
<html>
<head><title>Dasbor Pengadaan</title></head>
<body>
  <nav class="main-header"><a href="/login/logout">Logout</a></nav>
  <div class="dsb">
    <h1 id="dsbJudul">Dasbor Pengadaan</h1>
    <span class="dsb-lencana" id="dsbCakupan">Memuat…</span>
    <div class="dsb-jalur" id="dsbJalur"></div>
    <div class="dsb-grid" id="dsbGrid"></div>
    <div class="dsb-kartu" id="dsbStatus"><i class="fas fa-circle-notch fa-spin"></i></div>
  </div>
  <div class="dsb-modal" id="dsbModal" hidden>
    <h4 id="dsbModalJudul">Daftar Paket</h4>
    <div id="dsbModalIsi"></div>
    <button type="button" id="dsbModalTutup">Tutup</button>
  </div>
  <script>
    (async function () {
      const meta = await (await fetch('/dasbor/meta')).json();
      const data = await (await fetch('/dasbor/data')).json();
      document.getElementById('dsbCakupan').textContent = meta.role.cakupan_label;
      document.getElementById('dsbJalur').innerHTML =
        '<button type="button" class="aktif" data-jalur="semua">Semua</button>' +
        '<button type="button" data-jalur="tender">Tender</button>';
      document.getElementById('dsbGrid').innerHTML =
        '<div class="dsb-kpi bisa-klik"><div class="dsb-kpi-lbl">Total Paket RUP</div><div class="dsb-kpi-nilai">' + data.total_rup + '</div></div>';
      document.getElementById('dsbStatus').hidden = true;
      document.querySelector('.dsb-kpi.bisa-klik').addEventListener('click', function () {
        document.getElementById('dsbModalIsi').innerHTML = '<p>128 Paket Terdaftar</p>';
        document.getElementById('dsbModal').hidden = false;
      });
      document.getElementById('dsbModalTutup').addEventListener('click', function () {
        document.getElementById('dsbModal').hidden = true;
      });
    })();
  </script>
</body>
</html>`))
	})

	mux.HandleFunc("/dasbor/meta", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSessionForAPI(r)
		w.Header().Set("Content-Type", "application/json")
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Sesi login tidak ditemukan."})
			return
		}
		kodeRole, cakupan, label := roleMetaForUser(user)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":             true,
			"tahun":          2026,
			"tahun_tersedia": []int{2027, 2026, 2025},
			"role": map[string]any{
				"kode":          kodeRole,
				"cakupan":       cakupan,
				"cakupan_label": label,
			},
			"izin": []string{"kpi_rup", "kpi_proses_elang", "filter"},
		})
	})

	mux.HandleFunc("/dasbor/data", func(w http.ResponseWriter, r *http.Request) {
		_, ok := requireSessionForAPI(r)
		w.Header().Set("Content-Type", "application/json")
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Sesi login tidak ditemukan."})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":        true,
			"total_rup": 128,
		})
	})

	mux.HandleFunc("/admin/dasbor_widget", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		ovrLabel := "0 override"
		checked := ""
		if overrideActive {
			ovrLabel = "1 override"
			checked = " checked"
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!DOCTYPE html>
<html>
<head><title>Pengaturan Widget Dasbor</title></head>
<body>
  <nav class="main-header"><a href="/login/logout">Logout</a></nav>
  <div class="dsw">
    <div id="dswModeTab">
      <button type="button" class="aktif" data-mode="role">Per Role</button>
      <button type="button" data-mode="matriks">Matriks Lengkap</button>
    </div>
    <form method="post" action="/admin/dasbor_widget/simpan" id="dswForm">
      <div id="dswPanelRole">
        <span id="dswRingkasOverride">%s</span>
        <div id="dswRoleList"><div class="dsw-role-card">Super Admin</div></div>
        <div id="dswEditorBody">Editor Sakelar</div>
        <div id="dswPreviewBody">Pratinjau</div>
      </div>
      <div id="dswPanelMatriks" hidden>
        <input type="text" id="dswCariMatriks" placeholder="Cari di matriks...">
        <table id="dswTabel">
          <thead><tr><th>Komponen</th><th>Ka. BPPBJ</th></tr></thead>
          <tbody>
            <tr>
              <td>kpi_masuk</td>
              <td data-td-role="ka_bppbj" data-td-kode="kpi_masuk">
                <div class="custom-control custom-switch">
                  <input type="checkbox" class="custom-control-input dsw-matriks-cb" id="sw_ka_bppbj_kpi_masuk" name="izin[ka_bppbj][kpi_masuk]" value="1"%s>
                  <label class="custom-control-label" for="sw_ka_bppbj_kpi_masuk">&nbsp;</label>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <button type="submit" id="dswBtnSimpan">Simpan Pengaturan</button>
    </form>
    <form method="post" action="/admin/dasbor_widget/reset" onsubmit="return confirm('Kembalikan pengaturan ke default di database?');">
      <select name="kode_role">
        <option value="semua">Semua role</option>
        <option value="ka_bppbj">Ka. BPPBJ</option>
      </select>
      <button type="submit">Reset ke Default</button>
    </form>
  </div>
  <script>
    document.querySelector("#dswModeTab button[data-mode='matriks']").addEventListener('click', function () {
      document.getElementById('dswPanelRole').hidden = true;
      document.getElementById('dswPanelMatriks').hidden = false;
    });
  </script>
</body>
</html>`, ovrLabel, checked)
	})

	mux.HandleFunc("/admin/dasbor_widget/simpan", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			overrideActive = r.FormValue("izin[ka_bppbj][kpi_masuk]") != ""
		}
		http.Redirect(w, r, "/admin/dasbor_widget", http.StatusFound)
	})

	mux.HandleFunc("/admin/dasbor_widget/reset", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		overrideActive = false
		http.Redirect(w, r, "/admin/dasbor_widget", http.StatusFound)
	})

	mux.HandleFunc("/admin/alur_pengadaan", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body>
  <nav class="main-header"><a href="/login/logout">Logout</a></nav>
  <table id="table-alur"><thead><tr><th>Kode Alur</th></tr></thead><tbody><tr><td>EP_POKJA_1</td></tr></tbody></table>
</body></html>`))
	})

	mux.HandleFunc("/ppk/sirup_penyedia_baru", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body>
  <a href="/ppk/dasbor/logout">Logout Satker</a>
  <div class="card"><div class="card-header">Informasi PPK dan Tahun Anggaran</div></div>
  <input type="text" name="keywords" placeholder="Cari...">
</body></html>`))
	})

	mux.HandleFunc("/ppk/pengadaan", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body>
  <a href="/login/logout">Logout</a>
  <table id="tablez" class="tabelku"><tbody><tr><td>Paket Uji</td></tr></tbody></table>
</body></html>`))
	})

	mux.HandleFunc("/auditor/dasbor", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			idPS := r.FormValue("id_pengguna_satker")
			tok := r.FormValue("token_satker")
			if idPS != "" && tok != "" {
				http.SetCookie(w, &http.Cookie{Name: "auditor_satker", Value: idPS, Path: "/"})
			}
			http.Redirect(w, r, "/auditor/dasbor", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		accessCell := `<form method="post" action="/auditor/dasbor">
          <input type="hidden" name="id_pengguna_satker" value="183">
          <input type="text" name="token_satker" maxlength="6" required>
          <button type="submit">Login Audit</button>
        </form>`
		if hasAuditorSatker(r) {
			accessCell = `<span class="badge bg-success">Akses sudah dibuka</span> <a href="/auditor/dasbor/logout">Keluar</a>`
		}
		fmt.Fprintf(w, `<!DOCTYPE html>
<html>
<head><title>Manajemen Akses Auditor</title></head>
<body>
  <nav class="main-header"><a href="/login/logout">Logout</a></nav>
  <table class="table table-sm tabelku">
    <tbody>
      <tr><td>1</td><td>Surat Tugas Audit</td><td>ST-001</td><td>Aktif</td><td>%s</td></tr>
    </tbody>
  </table>
</body>
</html>`, accessCell)
	})

	renderIndexTender := func() http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if _, ok := requireSession(w, r); !ok {
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><a href="/login/logout">Logout</a><select id="mySelect"><option value="2026">2026</option></select><table class="tabelku table-sm mt-2" id="tablez"><tbody><tr><td>Paket A</td></tr></tbody></table></body></html>`))
		}
	}

	mux.HandleFunc("/evaluasi/pengadaan", renderIndexTender())
	mux.HandleFunc("/bppbj/pengadaan", renderIndexTender())
	mux.HandleFunc("/uppbj/pengadaan", renderIndexTender())
	mux.HandleFunc("/uppbj/pengadaan/tu", renderIndexTender())
	mux.HandleFunc("/pokja/pengadaan", renderIndexTender())
	mux.HandleFunc("/pp/pengadaan_nontender", renderIndexTender())
	mux.HandleFunc("/auditor/pengadaan", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		if !hasAuditorSatker(r) {
			http.Redirect(w, r, "/auditor/dasbor", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><a href="/login/logout">Logout</a><form id="searchForm"><input type="text" name="keywords"></form><table class="tabelku table-sm" id="resultsTable"><tbody><tr><td>Paket Audit</td></tr></tbody></table></body></html>`))
	})
	mux.HandleFunc("/timmonev/dasbor/monev", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><a href="/login/logout">Logout</a><select id="inputtahun"><option value="2026">2026</option></select><table class="tabelku table-sm mt-2" id="tablez"><tbody><tr><td>Monev Paket</td></tr></tbody></table></body></html>`))
	})

	// Workflow detail screens for Alur 2027 & Legacy Tender/Non-Tender
	mux.HandleFunc("/bppbj/pengadaan/surat/", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><a href="/login/logout">Logout</a><div class="card"><div class="card-header"><strong>DATA RUP</strong></div></div><form id="formTahapan"><button type="button" class="btn btn-primary">Proses</button></form></body></html>`))
	})
	mux.HandleFunc("/uppbj/pengadaan/pokja/", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><a href="/login/logout">Logout</a><div class="card"><div class="card-header"><strong>DATA RUP</strong></div></div></body></html>`))
	})
	mux.HandleFunc("/pokja/pengadaan/reviu/", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><a href="/login/logout">Logout</a><div class="card"><div class="card-header"><strong>DATA RUP</strong></div></div><div class="card"><div class="card-header"><strong>REVIU PENGADAAN</strong></div></div></body></html>`))
	})
	mux.HandleFunc("/pokja/pengadaan/surat/", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><a href="/login/logout">Logout</a><div class="card"><div class="card-header"><strong>DATA RUP</strong></div></div><div class="card"><div class="card-header"><strong>Surat Permohonan Pengadaan Barang/Jasa</strong></div></div></body></html>`))
	})
	mux.HandleFunc("/pp/pengadaan_nontender/reviu/", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><a href="/login/logout">Logout</a><div class="card"><div class="card-header"><strong>DATA RUP</strong></div></div><div class="card"><div class="card-header"><strong>RIWAYAT REVIU PENGADAAN</strong></div><table class="table-sm tabelku"><tbody><tr><td>Reviu PP</td></tr></tbody></table></div></body></html>`))
	})
	mux.HandleFunc("/auditor/pengadaan/reviu/", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r); !ok {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><a href="/login/logout">Logout</a><div class="card"><div class="card-header"><strong>DATA RUP</strong></div></div><div class="card"><div class="card-header"><strong>REVIU PENGADAAN</strong></div></div></body></html>`))
	})

	mux.HandleFunc("/api/v1/login", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"token": "mock-jwt-elang-token"})
	})

	mux.HandleFunc("/api/v1/services/data_elang", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer mock-jwt-elang-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "Unauthorized"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": "Sukses",
			"data":    []map[string]any{{"kd_rup": "20260001", "nama_paket": "Belanja Modal Simulasi"}},
		})
	})

	mux.HandleFunc("/api/v1/services/riwayat_pengadaan", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer mock-jwt-elang-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "Unauthorized"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": "Sukses",
			"data":    []map[string]any{{"id_pengadaan": 1037, "kode_tahapan": "EP1"}},
		})
	})

	return httptest.NewServer(mux)
}

func requireSessionForAPI(r *http.Request) (string, bool) {
	c, err := r.Cookie("ci_session")
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return "", false
	}
	return c.Value, true
}

func TestAPIRunnerAutoLoginCookieFile(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome auto-login API test in short mode")
	}

	specDir := filepath.Join("..", "..", "specs", "elang")
	proj, err := spec.LoadProject(specDir)
	if err != nil {
		t.Fatalf("LoadProject(%s): %v", specDir, err)
	}
	cases, err := spec.DiscoverCases(specDir)
	if err != nil {
		t.Fatalf("DiscoverCases(%s): %v", specDir, err)
	}
	var targetCase *spec.TestCaseSpec
	for _, tc := range cases {
		if tc.ID == "elang_api_dasbor_super_admin_contract" {
			targetCase = tc
			break
		}
	}
	if targetCase == nil {
		t.Fatal("elang_api_dasbor_super_admin_contract not found")
	}

	srv := newElangSimulatorServer()
	defer srv.Close()

	tmpDir := t.TempDir()
	authDir := filepath.Join(tmpDir, ".auth")
	if err := os.MkdirAll(authDir, 0755); err != nil {
		t.Fatal(err)
	}

	testProj := *proj
	testProj.Dir = tmpDir
	testProj.BaseURL = srv.URL
	testProj.Safety = spec.SafetyConfig{
		AllowedHosts: []string{"127.0.0.1", "localhost"},
	}
	testProj.LogCheck = spec.LogCheckConfig{Enabled: false}
	clonedProfiles := make(map[string]spec.AuthProfile, len(proj.AuthProfiles))
	for name, prof := range proj.AuthProfiles {
		p := prof
		p.StorageState = filepath.Join(authDir, name+".json")
		clonedProfiles[name] = p
	}
	testProj.AuthProfiles = clonedProfiles

	expectedState := filepath.Join(authDir, "super_admin.json")
	if _, err := os.Stat(expectedState); !os.IsNotExist(err) {
		t.Fatalf("expected %s to not exist before API auto-login", expectedState)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	apiRunner := NewNativeAPIRunner(APIOptions{})
	res, err := apiRunner.RunSpecSuite(ctx, &testProj, []*spec.TestCaseSpec{targetCase})
	if err != nil {
		t.Fatalf("APIRunner RunSpecSuite error: %v", err)
	}
	if res.Failed != 0 || res.Passed != 1 {
		t.Fatalf("expected auto-login API test to pass, got passed=%d failed=%d failures=%+v", res.Passed, res.Failed, res.Failures)
	}
	if _, err := os.Stat(expectedState); err != nil {
		t.Fatalf("expected %s to be created by auto-login: %v", expectedState, err)
	}
}

func TestLiveStreamAndRedirectGuard(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome live stream test in short mode")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><h1>Start</h1><form method="post" action="/bounce"><button id="go" type="submit">Go</button></form></body></html>`))
	})
	mux.HandleFunc("/bounce", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(250 * time.Millisecond)
		http.Redirect(w, r, "/done", http.StatusFound)
	})
	mux.HandleFunc("/done", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><div id="ok">Done Redirect</div></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	artDir := t.TempDir()
	proj := spec.DefaultProjectConfig("live-test", srv.URL)
	proj.Dir = t.TempDir()
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}

	var gotCaseCompleted bool
	var gotLiveFrame bool
	runner := NewNativePlaywrightRunner(PlaywrightOptions{
		Headless:     true,
		LiveStream:   true,
		ArtifactsDir: artDir,
		StrictMode:   true,
		OnStepEvent: func(evt StepEvent) {
			if evt.EventKind == "case_completed" && evt.PassedCases == 1 {
				gotCaseCompleted = true
			}
			if evt.LiveFrameTS > 0 {
				gotLiveFrame = true
			}
		},
	})

	cases := []*spec.TestCaseSpec{
		{
			ID:   "live_redirect_case",
			Name: "Live Stream + Delayed Redirect",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/start"},
				{Action: "click", Selector: "#go"},
				{Action: "assert_text", Selector: "#ok", Contains: "Done Redirect"},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := runner.RunSpecSuite(ctx, proj, cases)
	if err != nil {
		t.Fatalf("RunSpecSuite error: %v", err)
	}
	if res.Failed != 0 || res.Passed != 1 || len(res.GuardViolations) > 0 {
		t.Fatalf("expected clean pass on delayed redirect, got passed=%d failed=%d failures=%+v guards=%+v",
			res.Passed, res.Failed, res.Failures, res.GuardViolations)
	}
	if !gotCaseCompleted || !gotLiveFrame {
		t.Fatalf("expected case_completed=%v and live_frame=%v to be true", gotCaseCompleted, gotLiveFrame)
	}
	livePath := filepath.Join(artDir, "_live.jpg")
	if info, err := os.Stat(livePath); err != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty _live.jpg at %s, err=%v", livePath, err)
	}
}

func TestPageErrorIgnoreUploadPattern(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome pageerror filter test in short mode")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/ignored-upload", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><h1>Upload Ignore</h1><script>throw new Error("Failed to load: http://localhost:8082/assets/upload/image/foo.jpg");</script></body></html>`))
	})
	mux.HandleFunc("/real-null-bug", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><h1>Real JS Bug</h1><script>throw new TypeError("Cannot set properties of null");</script></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	proj := spec.DefaultProjectConfig("pageerror-filter-test", srv.URL)
	proj.Dir = t.TempDir()
	proj.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
	proj.Guards.IgnoreURLPatterns = []string{"assets/upload/"}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	runner := NewNativePlaywrightRunner(PlaywrightOptions{
		Headless:     true,
		ArtifactsDir: t.TempDir(),
		StrictMode:   true,
	})

	cases := []*spec.TestCaseSpec{
		{
			ID:   "ignored_failed_to_load",
			Name: "Ignore Failed to load for assets/upload/",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/ignored-upload"},
				{Action: "assert_visible", Selector: "h1"},
			},
		},
		{
			ID:   "real_typeerror_still_fails",
			Name: "Real TypeError must still fail",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/real-null-bug"},
				{Action: "assert_visible", Selector: "h1"},
			},
		},
	}

	res, err := runner.RunSpecSuite(ctx, proj, cases)
	if err != nil {
		t.Fatalf("RunSpecSuite error: %v", err)
	}
	if res.Passed != 1 || res.Failed != 1 {
		t.Fatalf("expected passed=1 failed=1, got passed=%d failed=%d failures=%+v", res.Passed, res.Failed, res.Failures)
	}
	if len(res.GuardViolations) != 1 || res.GuardViolations[0].Category != "page_error" {
		t.Fatalf("expected 1 page_error guard violation for real-null-bug, got %+v", res.GuardViolations)
	}
}

func TestScreenshotEvidenceAndAllStepsModes(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Chrome screenshot modes test in short mode")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/page1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><h1>Page One</h1><button id="btn" onclick="document.getElementById('done').textContent='Clicked OK'">Go</button><div id="done"></div></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// Mode 1: evidence (captures goto + UI state-changing actions like click, deduplicating unchanged _pass_final)
	artEvidence := filepath.Join(t.TempDir(), "evidence")
	proj1 := spec.DefaultProjectConfig("shot-evidence", srv.URL)
	proj1.Dir = t.TempDir()
	proj1.Safety = spec.SafetyConfig{AllowedHosts: []string{"127.0.0.1", "localhost"}}
	runnerEvidence := NewNativePlaywrightRunner(PlaywrightOptions{
		Headless:       true,
		ScreenshotMode: "evidence",
		ArtifactsDir:   artEvidence,
		StrictMode:     true,
	})
	case1 := []*spec.TestCaseSpec{
		{
			ID:   "shot_evidence_interactive",
			Name: "Evidence Mode Interactive Passed",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/page1"},
				{Action: "assert_visible", Selector: "h1"},
				{Action: "click", Selector: "#btn"},
				{Action: "assert_text", Selector: "#done", Contains: "Clicked OK"},
			},
		},
		{
			ID:   "shot_evidence_readonly",
			Name: "Evidence Mode Readonly Deduplicated",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/page1"},
				{Action: "assert_visible", Selector: "h1"},
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	res1, err := runnerEvidence.RunSpecSuite(ctx, proj1, case1)
	if err != nil {
		t.Fatalf("evidence mode error: %v", err)
	}
	if res1.Passed != 2 || res1.Failed != 0 || len(res1.Cases) != 2 {
		t.Fatalf("expected 2 passed cases in evidence mode, got %+v", res1)
	}

	cInteractive := res1.Cases[0]
	if len(cInteractive.Steps) != 4 || cInteractive.Steps[0].Screenshot == "" || cInteractive.Steps[2].Screenshot == "" {
		t.Fatalf("expected step 0 (goto) and step 2 (click) to have screenshots, got steps=%+v", cInteractive.Steps)
	}
	if len(cInteractive.Screenshots) != 2 {
		t.Fatalf("expected exactly 2 unique screenshots (no duplicate _pass_final), got %d: %+v", len(cInteractive.Screenshots), cInteractive.Screenshots)
	}
	shotGotoBytes, err := os.ReadFile(cInteractive.Steps[0].Screenshot)
	if err != nil || len(shotGotoBytes) == 0 {
		t.Fatalf("failed reading goto screenshot: %v", err)
	}
	shotClickBytes, err := os.ReadFile(cInteractive.Steps[2].Screenshot)
	if err != nil || len(shotClickBytes) == 0 {
		t.Fatalf("failed reading click screenshot: %v", err)
	}
	if bytes.Equal(shotGotoBytes, shotClickBytes) {
		t.Fatalf("expected goto and click screenshots to differ visually")
	}

	cReadonly := res1.Cases[1]
	if len(cReadonly.Steps) != 2 || cReadonly.Steps[0].Screenshot == "" {
		t.Fatalf("expected goto step screenshot in readonly case, got %+v", cReadonly.Steps)
	}
	if len(cReadonly.Screenshots) != 1 {
		t.Fatalf("expected exactly 1 deduplicated screenshot for readonly case, got %d: %+v", len(cReadonly.Screenshots), cReadonly.Screenshots)
	}

	// Mode 2: all_steps (captures every single step)
	artAll := filepath.Join(t.TempDir(), "all_steps")
	runnerAll := NewNativePlaywrightRunner(PlaywrightOptions{
		Headless:       true,
		ScreenshotMode: "all_steps",
		ArtifactsDir:   artAll,
		StrictMode:     true,
	})
	case2 := []*spec.TestCaseSpec{
		{
			ID:   "shot_all_steps_case",
			Name: "All Steps Mode Passed",
			Type: "ui",
			Steps: []spec.Step{
				{Action: "goto", URL: "/page1"},
				{Action: "click", Selector: "#btn"},
				{Action: "assert_text", Selector: "#done", Contains: "Clicked OK"},
			},
		},
	}
	res2, err := runnerAll.RunSpecSuite(ctx, proj1, case2)
	if err != nil {
		t.Fatalf("all_steps mode error: %v", err)
	}
	if res2.Passed != 1 || res2.Failed != 0 || len(res2.Cases) != 1 {
		t.Fatalf("expected 1 passed case in all_steps mode, got %+v", res2)
	}
	for i, st := range res2.Cases[0].Steps {
		if st.Screenshot == "" {
			t.Fatalf("expected step %d to have screenshot in all_steps mode", i)
		}
	}
}
