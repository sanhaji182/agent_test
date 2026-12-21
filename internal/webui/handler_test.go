package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/runstore"
)

func TestWebUIHandler_EmbeddedSPA_Specs_Run_SSE_Report(t *testing.T) {
	// Target dummy API & auth server
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case "/login":
			http.SetCookie(w, &http.Cookie{Name: "demo_sess", Value: "ok", Path: "/"})
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><body><a id="ok">OK</a></body></html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer targetSrv.Close()

	specsDir := t.TempDir()
	projDir := filepath.Join(specsDir, "demo")
	if err := os.MkdirAll(filepath.Join(projDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	projYAML := "name: demo\nbase_url: " + targetSrv.URL + "\nsafety:\n  allowed_hosts: [\"127.0.0.1\", \"localhost\"]\nauth_profiles:\n  admin:\n    storage_state: .auth/admin.json\n    check_url: /login\n    check_selector: \"#ok\"\n    steps:\n      - { action: goto, url: /login }\n      - { action: assert_visible, selector: \"#ok\" }\n"
	if err := os.WriteFile(filepath.Join(projDir, "project.yaml"), []byte(projYAML), 0644); err != nil {
		t.Fatal(err)
	}
	caseYAML := `
id: api_health
name: Health API Check
module: core
type: api
requests:
  - name: GET /health
    method: GET
    url: /health
    assert:
      status: 200
      json:
        - { path: "status", equals: "ok" }
`
	casePath := filepath.Join(projDir, "cases", "01_health.yaml")
	if err := os.WriteFile(casePath, []byte(caseYAML), 0644); err != nil {
		t.Fatal(err)
	}

	rs, err := runstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(specsDir, rs, nil)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Embedded SPA HTML, CSS, JS
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "GoTest") {
		t.Fatalf("unexpected SPA response: %d", w.Code)
	}
	wCSS := httptest.NewRecorder()
	h.ServeHTTP(wCSS, httptest.NewRequest(http.MethodGet, "/assets/styles.css", nil))
	if wCSS.Code != 200 || !strings.Contains(wCSS.Body.String(), "--bg-app") || !strings.Contains(wCSS.Body.String(), "case-chip-strip") {
		t.Fatalf("unexpected CSS response or missing case-chip-strip: %d", wCSS.Code)
	}
	wJS := httptest.NewRecorder()
	h.ServeHTTP(wJS, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if wJS.Code != 200 || !strings.Contains(wJS.Body.String(), "proj-auth-login-all") || !strings.Contains(wJS.Body.String(), "rd-live-img") || !strings.Contains(wJS.Body.String(), "rd-cancel") || !strings.Contains(wJS.Body.String(), "case-switcher") || !strings.Contains(wJS.Body.String(), "rd-case-search") || !strings.Contains(wJS.Body.String(), "sw-capture-all") || !strings.Contains(wJS.Body.String(), "screenshot_mode") {
		t.Fatalf("expected app.js to expose proj-auth-login-all, rd-live-img, rd-cancel, case-switcher, rd-case-search, sw-capture-all, and screenshot_mode, got %d", wJS.Code)
	}

	wAuthAll := httptest.NewRecorder()
	h.ServeHTTP(wAuthAll, httptest.NewRequest(http.MethodPost, "/api/lite/auth/login", bytes.NewBufferString(`{"project":"demo","all":true}`)))
	if wAuthAll.Code != 200 || !strings.Contains(wAuthAll.Body.String(), `"status":"saved"`) {
		t.Fatalf("expected 200 auth login all saved, got %d %s", wAuthAll.Code, wAuthAll.Body.String())
	}

	// 2. Projects & Cases discovery + Create Project & Create Case
	wProj := httptest.NewRecorder()
	h.ServeHTTP(wProj, httptest.NewRequest(http.MethodGet, "/api/lite/projects", nil))
	if wProj.Code != 200 || !strings.Contains(wProj.Body.String(), "demo") {
		t.Fatalf("unexpected projects response: %d %s", wProj.Code, wProj.Body.String())
	}

	wCreateProj := httptest.NewRecorder()
	h.ServeHTTP(wCreateProj, httptest.NewRequest(http.MethodPost, "/api/lite/projects", bytes.NewBufferString(`{"name":"Sandbox App","base_url":"http://127.0.0.1:9999"}`)))
	if wCreateProj.Code != 201 || !strings.Contains(wCreateProj.Body.String(), "Sandbox App") {
		t.Fatalf("expected 201 create project, got %d %s", wCreateProj.Code, wCreateProj.Body.String())
	}

	wCreateCase := httptest.NewRecorder()
	h.ServeHTTP(wCreateCase, httptest.NewRequest(http.MethodPost, "/api/lite/specs/case", bytes.NewBufferString(`{"project":"Sandbox App","filename":"02_extra.yaml","content":"id: extra_1\nname: Extra\ntype: ui\nsteps:\n  - { action: goto, url: / }\n"}`)))
	if wCreateCase.Code != 201 {
		t.Fatalf("expected 201 create case, got %d %s", wCreateCase.Code, wCreateCase.Body.String())
	}

	// 3. Path traversal rejection on /api/lite/specs/file and /api/lite/specs/case
	wTrav := httptest.NewRecorder()
	h.ServeHTTP(wTrav, httptest.NewRequest(http.MethodGet, "/api/lite/specs/file?path=../../etc/passwd", nil))
	if wTrav.Code != 400 {
		t.Fatalf("expected 400 for path traversal, got %d", wTrav.Code)
	}

	// 4. Valid spec file read
	wRead := httptest.NewRecorder()
	h.ServeHTTP(wRead, httptest.NewRequest(http.MethodGet, "/api/lite/specs/file?path="+casePath, nil))
	if wRead.Code != 200 || !strings.Contains(wRead.Body.String(), "api_health") {
		t.Fatalf("expected 200 spec read, got %d %s", wRead.Code, wRead.Body.String())
	}

	// 5. Global SSE stream handshake check (context cancelled cleanly)
	ctxSSE, cancelSSE := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancelSSE()
	wSSE := httptest.NewRecorder()
	h.ServeHTTP(wSSE, httptest.NewRequest(http.MethodGet, "/api/lite/stream", nil).WithContext(ctxSSE))
	if wSSE.Code != 200 || !strings.Contains(wSSE.Body.String(), ": connected") {
		t.Fatalf("expected SSE connected handshake, got %d %q", wSSE.Code, wSSE.Body.String())
	}

	// 6. Trigger real API run, poll until done, check events & report
	wRun := httptest.NewRecorder()
	h.ServeHTTP(wRun, httptest.NewRequest(http.MethodPost, "/api/lite/run", bytes.NewBufferString(`{"project":"demo","case_id":"api_health"}`)))
	if wRun.Code != 202 {
		t.Fatalf("expected 202 run accepted, got %d %s", wRun.Code, wRun.Body.String())
	}
	var runResp map[string]string
	_ = json.NewDecoder(wRun.Body).Decode(&runResp)
	runID := runResp["run_id"]
	if runID == "" {
		t.Fatal("missing run_id")
	}

	deadline := time.Now().Add(5 * time.Second)
	var done bool
	for time.Now().Before(deadline) {
		wg := httptest.NewRecorder()
		h.ServeHTTP(wg, httptest.NewRequest(http.MethodGet, "/api/lite/runs/"+runID, nil))
		if strings.Contains(wg.Body.String(), `"state":"done"`) {
			done = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !done {
		t.Fatal("run did not finish as done within timeout")
	}

	wEvts := httptest.NewRecorder()
	h.ServeHTTP(wEvts, httptest.NewRequest(http.MethodGet, "/api/lite/runs/"+runID+"/events", nil))
	if wEvts.Code != 200 || !strings.Contains(wEvts.Body.String(), "run_completed") {
		t.Fatalf("expected run events with run_completed, got %d %s", wEvts.Code, wEvts.Body.String())
	}

	wRep := httptest.NewRecorder()
	h.ServeHTTP(wRep, httptest.NewRequest(http.MethodGet, "/api/lite/runs/"+runID+"/report", nil))
	if wRep.Code != 200 || !strings.Contains(wRep.Body.String(), "Health API Check") {
		t.Fatalf("expected UAT HTML report, got %d", wRep.Code)
	}

	// 7. Cancel endpoint checks (409 on finished run, 404 on unknown) & _live.jpg no-store header
	wCancelDone := httptest.NewRecorder()
	h.ServeHTTP(wCancelDone, httptest.NewRequest(http.MethodPost, "/api/lite/runs/"+runID+"/cancel", nil))
	if wCancelDone.Code != http.StatusConflict {
		t.Fatalf("expected 409 on cancelling finished run, got %d", wCancelDone.Code)
	}
	wCancelMissing := httptest.NewRecorder()
	h.ServeHTTP(wCancelMissing, httptest.NewRequest(http.MethodPost, "/api/lite/runs/nonexistent-id/cancel", nil))
	if wCancelMissing.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cancelling missing run, got %d", wCancelMissing.Code)
	}

	// 8. Delete run checks (200 on finished run, 404 on missing, 409 on active run)
	wDelDone := httptest.NewRecorder()
	h.ServeHTTP(wDelDone, httptest.NewRequest(http.MethodDelete, "/api/lite/runs/"+runID, nil))
	if wDelDone.Code != http.StatusOK || !strings.Contains(wDelDone.Body.String(), `"status":"deleted"`) {
		t.Fatalf("expected 200 deleting finished run, got %d %s", wDelDone.Code, wDelDone.Body.String())
	}
	wDelMissing := httptest.NewRecorder()
	h.ServeHTTP(wDelMissing, httptest.NewRequest(http.MethodDelete, "/api/lite/runs/"+runID, nil))
	if wDelMissing.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting already deleted run, got %d", wDelMissing.Code)
	}
	h.activeMu.Lock()
	h.activeCancels["active-run-1"] = func() {}
	h.activeMu.Unlock()
	wDelActive := httptest.NewRecorder()
	h.ServeHTTP(wDelActive, httptest.NewRequest(http.MethodDelete, "/api/lite/runs/active-run-1", nil))
	h.activeMu.Lock()
	delete(h.activeCancels, "active-run-1")
	h.activeMu.Unlock()
	if wDelActive.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting active run, got %d", wDelActive.Code)
	}

	// Prepare another run for _live.jpg artifact check
	if err := rs.Save(&runstore.RunRecord{
		ID:          "run-live-shot",
		ProjectName: "demo",
		Mode:        "headless",
	}); err != nil {
		t.Fatal(err)
	}
	artDir, err := rs.ArtifactsDir("run-live-shot")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(artDir, "_live.jpg"), []byte("jpeg"), 0644); err != nil {
		t.Fatal(err)
	}
	wLive := httptest.NewRecorder()
	h.ServeHTTP(wLive, httptest.NewRequest(http.MethodGet, "/api/lite/artifacts/run-live-shot/_live.jpg", nil))
	if wLive.Code != 200 || !strings.Contains(wLive.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("expected 200 with Cache-Control no-store on _live.jpg, got %d header=%q", wLive.Code, wLive.Header().Get("Cache-Control"))
	}

	wFlowCSS := httptest.NewRecorder()
	h.ServeHTTP(wFlowCSS, httptest.NewRequest(http.MethodGet, "/assets/flow.css", nil))
	if wFlowCSS.Code != 200 || !strings.Contains(wFlowCSS.Body.String(), "flow-canvas") {
		t.Fatalf("expected /assets/flow.css with flow-canvas, got %d", wFlowCSS.Code)
	}
	wFlowJS := httptest.NewRecorder()
	h.ServeHTTP(wFlowJS, httptest.NewRequest(http.MethodGet, "/assets/flow.js", nil))
	if wFlowJS.Code != 200 || !strings.Contains(wFlowJS.Body.String(), "GoTestFlow") || !strings.Contains(wFlowJS.Body.String(), "flow-inspector") {
		t.Fatalf("expected /assets/flow.js with GoTestFlow & flow-inspector, got %d", wFlowJS.Code)
	}
}

func TestWebUIHandler_StructuredCaseCRUD(t *testing.T) {
	specsDir := t.TempDir()
	projDir := filepath.Join(specsDir, "demo")
	if err := os.MkdirAll(filepath.Join(projDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "project.yaml"), []byte("name: demo\nbase_url: http://127.0.0.1:8080\n"), 0644); err != nil {
		t.Fatal(err)
	}
	multiYAML := `cases:
  - id: m_first
    name: Multi Pertama
    type: ui
    steps: [{ name: Buka 1, action: goto, url: /1 }]
  - id: m_second
    name: Multi Kedua
    type: ui
    steps: [{ name: Buka 2, action: goto, url: /2 }]
`
	multiPath := filepath.Join(projDir, "cases", "01_multi.yaml")
	if err := os.WriteFile(multiPath, []byte(multiYAML), 0644); err != nil {
		t.Fatal(err)
	}

	rs, err := runstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(specsDir, rs, nil)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Create new UI flow via POST /api/lite/projects/demo/cases
	wCreate := httptest.NewRecorder()
	createPayload := `{"case":{"id":"flow_new","name":"Alur Baru QA","module":"uat","type":"ui","expected_result":"Tampil","steps":[{"name":"Buka home","action":"goto","url":"/","capture":true}]}}`
	h.ServeHTTP(wCreate, httptest.NewRequest(http.MethodPost, "/api/lite/projects/demo/cases", bytes.NewBufferString(createPayload)))
	if wCreate.Code != http.StatusCreated || !strings.Contains(wCreate.Body.String(), `"id":"flow_new"`) {
		t.Fatalf("expected 201 create flow_new, got %d %s", wCreate.Code, wCreate.Body.String())
	}

	// 2. Update single-case flow via PUT /api/lite/projects/demo/cases/flow_new
	wUpdate := httptest.NewRecorder()
	updatePayload := `{"id":"flow_new","name":"Alur Baru QA v2","module":"uat","type":"ui","steps":[{"name":"Buka home","action":"goto","url":"/"},{"name":"Klik simpan","action":"click","selector":"text=Simpan"}]}`
	h.ServeHTTP(wUpdate, httptest.NewRequest(http.MethodPut, "/api/lite/projects/demo/cases/flow_new", bytes.NewBufferString(updatePayload)))
	if wUpdate.Code != http.StatusOK || !strings.Contains(wUpdate.Body.String(), "Alur Baru QA v2") {
		t.Fatalf("expected 200 update flow_new, got %d %s", wUpdate.Code, wUpdate.Body.String())
	}

	// 3. Update one case inside multi-case file while keeping sibling intact
	wUpdateMulti := httptest.NewRecorder()
	updateMultiPayload := `{"id":"m_second","name":"Multi Kedua Edit","type":"ui","steps":[{"name":"Buka 2b","action":"goto","url":"/2b"}]}`
	h.ServeHTTP(wUpdateMulti, httptest.NewRequest(http.MethodPut, "/api/lite/projects/demo/cases/m_second", bytes.NewBufferString(updateMultiPayload)))
	if wUpdateMulti.Code != http.StatusOK || !strings.Contains(wUpdateMulti.Body.String(), "Multi Kedua Edit") {
		t.Fatalf("expected 200 update m_second, got %d %s", wUpdateMulti.Code, wUpdateMulti.Body.String())
	}

	// 4. Duplicate flow_new
	wDup := httptest.NewRecorder()
	h.ServeHTTP(wDup, httptest.NewRequest(http.MethodPost, "/api/lite/projects/demo/cases/flow_new/duplicate", bytes.NewBufferString(`{}`)))
	if wDup.Code != http.StatusCreated || !strings.Contains(wDup.Body.String(), `"id":"flow_new_copy"`) {
		t.Fatalf("expected 201 duplicate flow_new, got %d %s", wDup.Code, wDup.Body.String())
	}

	// 5. Delete m_first from multi-case file (should keep 01_multi.yaml & m_second)
	wDelMulti := httptest.NewRecorder()
	h.ServeHTTP(wDelMulti, httptest.NewRequest(http.MethodDelete, "/api/lite/projects/demo/cases/m_first", nil))
	if wDelMulti.Code != http.StatusOK || !strings.Contains(wDelMulti.Body.String(), `"file_deleted":false`) {
		t.Fatalf("expected 200 partial delete m_first, got %d %s", wDelMulti.Code, wDelMulti.Body.String())
	}

	// 6. Delete single-case flow_new_copy (should delete file)
	wDelSingle := httptest.NewRecorder()
	h.ServeHTTP(wDelSingle, httptest.NewRequest(http.MethodDelete, "/api/lite/projects/demo/cases/flow_new_copy", nil))
	if wDelSingle.Code != http.StatusOK || !strings.Contains(wDelSingle.Body.String(), `"file_deleted":true`) {
		t.Fatalf("expected 200 full delete flow_new_copy, got %d %s", wDelSingle.Code, wDelSingle.Body.String())
	}

	// 7. Verify remaining discoverable cases
	wCases := httptest.NewRecorder()
	h.ServeHTTP(wCases, httptest.NewRequest(http.MethodGet, "/api/lite/projects/demo/cases", nil))
	if wCases.Code != http.StatusOK || !strings.Contains(wCases.Body.String(), "flow_new") || !strings.Contains(wCases.Body.String(), "Multi Kedua Edit") || strings.Contains(wCases.Body.String(), "m_first") {
		t.Fatalf("unexpected remaining cases: %d %s", wCases.Code, wCases.Body.String())
	}
}

func TestWebUIHandler_SuitesCRUD_And_OrderedExecution(t *testing.T) {
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/a":
			_, _ = w.Write([]byte(`{"step":"first"}`))
		case "/b":
			_, _ = w.Write([]byte(`{"step":"second"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer targetSrv.Close()

	specsDir := t.TempDir()
	projDir := filepath.Join(specsDir, "demo")
	if err := os.MkdirAll(filepath.Join(projDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "project.yaml"), []byte("name: demo\nbase_url: "+targetSrv.URL+"\nsafety:\n  allowed_hosts: [\"127.0.0.1\", \"localhost\"]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(projDir, "cases", "01_a.yaml"), []byte("id: api_first\nname: First\ntype: api\nrequests:\n  - { name: GET /a, method: GET, url: /a, assert: { status: 200 } }\n"), 0644)
	_ = os.WriteFile(filepath.Join(projDir, "cases", "02_b.yaml"), []byte("id: api_second\nname: Second\ntype: api\nrequests:\n  - { name: GET /b, method: GET, url: /b, assert: { status: 200 } }\n"), 0644)

	rs, err := runstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(specsDir, rs, nil)
	if err != nil {
		t.Fatal(err)
	}

	wSuitesJS := httptest.NewRecorder()
	h.ServeHTTP(wSuitesJS, httptest.NewRequest(http.MethodGet, "/assets/suites.js", nil))
	if wSuitesJS.Code != http.StatusOK || !strings.Contains(wSuitesJS.Body.String(), "GoTestSuites") {
		t.Fatalf("expected 200 /assets/suites.js with GoTestSuites, got %d", wSuitesJS.Code)
	}

	// 1. Create suite with reversed order [api_second, api_first]
	wCreate := httptest.NewRecorder()
	h.ServeHTTP(wCreate, httptest.NewRequest(http.MethodPost, "/api/lite/projects/demo/suites", bytes.NewBufferString(`{"id":"kombinasi_1","name":"Kombinasi Balik","fail_fast":true,"case_ids":["api_second","api_first"]}`)))
	if wCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 create suite, got %d %s", wCreate.Code, wCreate.Body.String())
	}

	// 2. List & update suite
	wList := httptest.NewRecorder()
	h.ServeHTTP(wList, httptest.NewRequest(http.MethodGet, "/api/lite/projects/demo/suites", nil))
	if wList.Code != http.StatusOK || !strings.Contains(wList.Body.String(), "kombinasi_1") {
		t.Fatalf("expected 200 list suites, got %d %s", wList.Code, wList.Body.String())
	}

	wUpdate := httptest.NewRecorder()
	h.ServeHTTP(wUpdate, httptest.NewRequest(http.MethodPut, "/api/lite/projects/demo/suites/kombinasi_1", bytes.NewBufferString(`{"id":"kombinasi_1","name":"Kombinasi Balik v2","fail_fast":false,"case_ids":["api_second","api_first"]}`)))
	if wUpdate.Code != http.StatusOK || !strings.Contains(wUpdate.Body.String(), "Kombinasi Balik v2") {
		t.Fatalf("expected 200 update suite, got %d %s", wUpdate.Code, wUpdate.Body.String())
	}

	// 3. Run suite and verify exact custom order [api_second, api_first]
	wRun := httptest.NewRecorder()
	h.ServeHTTP(wRun, httptest.NewRequest(http.MethodPost, "/api/lite/run", bytes.NewBufferString(`{"project":"demo","suite_id":"kombinasi_1"}`)))
	if wRun.Code != http.StatusAccepted {
		t.Fatalf("expected 202 run suite, got %d %s", wRun.Code, wRun.Body.String())
	}
	var runResp map[string]string
	_ = json.NewDecoder(wRun.Body).Decode(&runResp)
	runID := runResp["run_id"]
	if runID == "" {
		t.Fatal("missing run_id")
	}

	var rec runstore.RunRecord
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		wg := httptest.NewRecorder()
		h.ServeHTTP(wg, httptest.NewRequest(http.MethodGet, "/api/lite/runs/"+runID, nil))
		_ = json.NewDecoder(wg.Body).Decode(&rec)
		if rec.State == "done" || rec.State == "failed" {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if rec.State != "done" || rec.Result == nil || len(rec.Result.Cases) != 2 {
		t.Fatalf("expected done run with 2 cases, got state=%s err=%s res=%+v", rec.State, rec.Error, rec.Result)
	}
	if rec.SuiteID != "kombinasi_1" || rec.SuiteName != "Kombinasi Balik v2" {
		t.Fatalf("expected suite metadata saved on run, got %q / %q", rec.SuiteID, rec.SuiteName)
	}
	if rec.Result.Cases[0].ID != "api_second" || rec.Result.Cases[1].ID != "api_first" {
		t.Fatalf("expected exact custom suite execution order [api_second, api_first], got [%s, %s]", rec.Result.Cases[0].ID, rec.Result.Cases[1].ID)
	}

	// 4. Delete suite
	wDel := httptest.NewRecorder()
	h.ServeHTTP(wDel, httptest.NewRequest(http.MethodDelete, "/api/lite/projects/demo/suites/kombinasi_1", nil))
	if wDel.Code != http.StatusOK || !strings.Contains(wDel.Body.String(), `"status":"deleted"`) {
		t.Fatalf("expected 200 delete suite, got %d %s", wDel.Code, wDel.Body.String())
	}
}

func TestWebUIHandler_PowerUpEndpoints_Compare_JUnit_And_CaseAnnotations(t *testing.T) {
	specsDir := t.TempDir()
	projDir := filepath.Join(specsDir, "elang-pilot")
	if err := os.MkdirAll(filepath.Join(projDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "project.yaml"), []byte("name: elang-pilot\nbase_url: http://127.0.0.1:9999\n"), 0644); err != nil {
		t.Fatal(err)
	}
	caseYAML := `id: dsb_check
name: Cek Dasbor
module: dasbor
requirement_id: REQ-01
type: ui
steps:
  - { action: goto, url: /dasbor }
  - { action: assert_visible, selector: "#chart" }
`
	if err := os.WriteFile(filepath.Join(projDir, "cases", "01_dsb.yaml"), []byte(caseYAML), 0644); err != nil {
		t.Fatal(err)
	}

	rs, err := runstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := rs.Save(&runstore.RunRecord{
		ID:          "run-base-1",
		ProjectName: "elang-pilot",
		BaseURL:     "http://127.0.0.1:9999",
		Mode:        "headless",
		State:       "done",
		CreatedAt:   now.Add(-2 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if err := rs.Save(&runstore.RunRecord{
		ID:          "run-target-2",
		ProjectName: "elang-pilot",
		BaseURL:     "http://127.0.0.1:9999",
		Mode:        "headless",
		State:       "failed",
		CreatedAt:   now,
	}); err != nil {
		t.Fatal(err)
	}

	h, err := NewHandler(specsDir, rs, nil)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Case list includes requirement_id & assertion_count
	wCases := httptest.NewRecorder()
	h.ServeHTTP(wCases, httptest.NewRequest(http.MethodGet, "/api/lite/projects/elang-pilot/cases", nil))
	if wCases.Code != 200 {
		t.Fatalf("expected 200 cases, got %d %s", wCases.Code, wCases.Body.String())
	}
	var gotCases []map[string]any
	if err := json.Unmarshal(wCases.Body.Bytes(), &gotCases); err != nil || len(gotCases) != 1 {
		t.Fatalf("unexpected cases JSON: %v %s", err, wCases.Body.String())
	}
	if gotCases[0]["requirement_id"] != "REQ-01" || gotCases[0]["assertion_count"] != float64(1) {
		t.Fatalf("expected requirement_id=REQ-01 and assertion_count=1, got %+v", gotCases[0])
	}

	// 2. Run JUnit XML endpoint
	wJUnit := httptest.NewRecorder()
	h.ServeHTTP(wJUnit, httptest.NewRequest(http.MethodGet, "/api/lite/runs/run-target-2/junit", nil))
	if wJUnit.Code != 200 || !strings.Contains(wJUnit.Body.String(), "<testsuites") {
		t.Fatalf("expected 200 JUnit XML, got %d %s", wJUnit.Code, wJUnit.Body.String())
	}

	// 3. Compare endpoint auto-picks baseline and computes diff
	wCmp := httptest.NewRecorder()
	h.ServeHTTP(wCmp, httptest.NewRequest(http.MethodGet, "/api/lite/runs/compare?target=run-target-2", nil))
	if wCmp.Code != 200 || !strings.Contains(wCmp.Body.String(), `"run_a":"run-base-1"`) {
		t.Fatalf("expected 200 compare with run-base-1, got %d %s", wCmp.Code, wCmp.Body.String())
	}
}
