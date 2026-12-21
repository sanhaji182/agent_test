package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/auth"
	"github.com/go-go-golems/gotest-agent/internal/runstore"
	"github.com/go-go-golems/gotest-agent/internal/workspace"
)

func setupMultiUserWebUI(t *testing.T, tweak func(*Options)) (*Handler, *auth.UserStore, *auth.KeyStore, *workspace.MemStore, string) {
	t.Helper()
	us := auth.NewUserStore()
	ks := auth.NewKeyStore()
	ws := workspace.NewMemStore()
	pDir := t.TempDir()
	rs, err := runstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := us.CreateWithOptions("admin@team.local", "AdminStrong!123", "Admin", auth.RoleAdmin, false); err != nil {
		t.Fatal(err)
	}
	opts := Options{
		MultiUser:         true,
		Workspace:         ws,
		ProjectsDir:       pDir,
		UserStore:         us,
		KeyStore:          ks,
		LockChromePath:    true,
		SandboxFiles:      true,
		MaxConcurrentRuns: 2,
		MaxQueuedRuns:     10,
		MaxRunsPerProject: 50,
	}
	if tweak != nil {
		tweak(&opts)
	}
	h, err := NewHandlerWithOptions(t.TempDir(), rs, nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	return h, us, ks, ws, pDir
}

func loginCookie(t *testing.T, h *Handler, email, password string) *http.Cookie {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req := httptest.NewRequest(http.MethodPost, "/api/lite/session/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s failed (%d): %s", email, rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected cookie for %s", email)
	}
	return cookies[0]
}

func doCookieReq(h *Handler, c *http.Cookie, method, path, body string) *httptest.ResponseRecorder {
	var rBody *strings.Reader
	if body != "" {
		rBody = strings.NewReader(body)
	} else {
		rBody = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, rBody)
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMultiUser_ForcePasswordGate_TokenRevocation_TenantIsolation_And_SharingRBAC(t *testing.T) {
	h, _, _, _, pDir := setupMultiUserWebUI(t, nil)
	defer h.Shutdown()

	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer targetSrv.Close()

	altSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer altSrv.Close()

	admC := loginCookie(t, h, "admin@team.local", "AdminStrong!123")

	// Admin creates Owner, Editor, Viewer (all start with must_change_password=true)
	for _, u := range []string{
		`{"email":"owner@team.local","name":"Owner","password":"TempPass!123","role":"member"}`,
		`{"email":"editor@team.local","name":"Editor","password":"TempPass!123","role":"member"}`,
		`{"email":"viewer@team.local","name":"Viewer","password":"TempPass!123","role":"member"}`,
	} {
		rec := doCookieReq(h, admC, http.MethodPost, "/api/lite/admin/users", u)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create user failed: %d %s", rec.Code, rec.Body.String())
		}
	}

	ownerOldC := loginCookie(t, h, "owner@team.local", "TempPass!123")

	// Mandatory password change gate blocks /api/lite/projects with 403 password_change_required
	if rec := doCookieReq(h, ownerOldC, http.MethodGet, "/api/lite/projects", ""); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "password_change_required") {
		t.Fatalf("expected 403 password_change_required, got %d: %s", rec.Code, rec.Body.String())
	}

	// Owner changes password -> gets new cookie & old cookie revoked immediately
	pwRec := doCookieReq(h, ownerOldC, http.MethodPost, "/api/lite/account/password", `{"current_password":"TempPass!123","new_password":"OwnerPass!999"}`)
	if pwRec.Code != http.StatusOK {
		t.Fatalf("change password failed: %d %s", pwRec.Code, pwRec.Body.String())
	}
	ownerC := pwRec.Result().Cookies()[0]
	if oldCheck := doCookieReq(h, ownerOldC, http.MethodGet, "/api/lite/projects", ""); oldCheck.Code != http.StatusUnauthorized {
		t.Fatalf("expected old JWT rejected (401) after password change, got %d", oldCheck.Code)
	}

	// Change editor & viewer passwords cleanly
	edOld := loginCookie(t, h, "editor@team.local", "TempPass!123")
	editorC := doCookieReq(h, edOld, http.MethodPost, "/api/lite/account/password", `{"current_password":"TempPass!123","new_password":"EditorPass!999"}`).Result().Cookies()[0]
	vwOld := loginCookie(t, h, "viewer@team.local", "TempPass!123")
	viewerC := doCookieReq(h, vwOld, http.MethodPost, "/api/lite/account/password", `{"current_password":"TempPass!123","new_password":"ViewerPass!999"}`).Result().Cookies()[0]

	// Owner starts with empty projects
	if listRec := doCookieReq(h, ownerC, http.MethodGet, "/api/lite/projects", ""); listRec.Code != http.StatusOK || strings.TrimSpace(listRec.Body.String()) != "[]" {
		t.Fatalf("expected empty project list [], got %d: %s", listRec.Code, listRec.Body.String())
	}

	// Owner creates project
	createProjRec := doCookieReq(h, ownerC, http.MethodPost, "/api/lite/projects", `{"name":"Private QA","base_url":"`+targetSrv.URL+`"}`)
	if createProjRec.Code != http.StatusCreated {
		t.Fatalf("create project failed: %d %s", createProjRec.Code, createProjRec.Body.String())
	}
	var projResp struct {
		ID  string `json:"id"`
		Dir string `json:"dir"`
	}
	_ = json.Unmarshal(createProjRec.Body.Bytes(), &projResp)
	if projResp.ID == "" || projResp.Dir != "" {
		t.Fatalf("expected UUID and scrubbed empty dir, got %+v", projResp)
	}

	// Tenant isolation: admin (non-member) & viewer (before share) get 404 on owner's private project
	for _, ck := range []*http.Cookie{admC, viewerC} {
		if r := doCookieReq(h, ck, http.MethodGet, "/api/lite/projects/"+projResp.ID+"/cases", ""); r.Code != http.StatusNotFound {
			t.Fatalf("expected 404 on non-member private project, got %d", r.Code)
		}
	}

	// Owner imports API case YAML & stores write-only secret
	importBody := `{"files":[{"filename":"api_ping.yaml","content":"id: api_ping\nname: Ping\ntype: api\nrequests:\n  - method: GET\n    url: /\n    headers:\n      X-Tok: ${MY_SECRET}\n    assert:\n      status: 200\n"}]}`
	if impRec := doCookieReq(h, ownerC, http.MethodPost, "/api/lite/projects/"+projResp.ID+"/import", importBody); impRec.Code != http.StatusOK {
		t.Fatalf("import yaml failed: %d %s", impRec.Code, impRec.Body.String())
	}
	if secPut := doCookieReq(h, ownerC, http.MethodPut, "/api/lite/projects/"+projResp.ID+"/secrets", `{"key":"MY_SECRET","value":"TopSecretValue!"}`); secPut.Code != http.StatusOK {
		t.Fatalf("set secret failed: %d %s", secPut.Code, secPut.Body.String())
	}
	secList := doCookieReq(h, ownerC, http.MethodGet, "/api/lite/projects/"+projResp.ID+"/secrets", "")
	if secList.Code != http.StatusOK || !strings.Contains(secList.Body.String(), "MY_SECRET") || strings.Contains(secList.Body.String(), "TopSecretValue!") {
		t.Fatalf("secrets endpoint leaked value or missing key: %d %s", secList.Code, secList.Body.String())
	}

	// Share project: viewer=viewer, editor=editor
	if sh1 := doCookieReq(h, ownerC, http.MethodPost, "/api/lite/projects/"+projResp.ID+"/members", `{"email":"viewer@team.local","role":"viewer"}`); sh1.Code != http.StatusOK {
		t.Fatalf("share viewer failed: %d %s", sh1.Code, sh1.Body.String())
	}
	if sh2 := doCookieReq(h, ownerC, http.MethodPost, "/api/lite/projects/"+projResp.ID+"/members", `{"email":"editor@team.local","role":"editor"}`); sh2.Code != http.StatusOK {
		t.Fatalf("share editor failed: %d %s", sh2.Code, sh2.Body.String())
	}

	// Viewer permissions: forbidden to edit secrets, import, delete cases, manage members, or override base_url
	for _, check := range []struct {
		method, path, body string
	}{
		{http.MethodGet, "/api/lite/projects/" + projResp.ID + "/secrets", ""},
		{http.MethodPut, "/api/lite/projects/" + projResp.ID + "/secrets", `{"key":"X","value":"Y"}`},
		{http.MethodPost, "/api/lite/projects/" + projResp.ID + "/import", importBody},
		{http.MethodPost, "/api/lite/projects/" + projResp.ID + "/members", `{"email":"admin@team.local","role":"viewer"}`},
		{http.MethodDelete, "/api/lite/projects/" + projResp.ID, ""},
		{http.MethodPost, "/api/lite/run", `{"project":"` + projResp.ID + `","case_id":"api_ping","base_url":"` + altSrv.URL + `"}`},
	} {
		if r := doCookieReq(h, viewerC, check.method, check.path, check.body); r.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for viewer on %s %s, got %d: %s", check.method, check.path, r.Code, r.Body.String())
		}
	}

	// Viewer CAN export project.yaml & trigger default base_url run
	if expRec := doCookieReq(h, viewerC, http.MethodGet, "/api/lite/projects/"+projResp.ID+"/export?kind=project", ""); expRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on viewer export, got %d", expRec.Code)
	}
	vwRunRec := doCookieReq(h, viewerC, http.MethodPost, "/api/lite/run", `{"project":"`+projResp.ID+`","case_id":"api_ping"}`)
	if vwRunRec.Code != http.StatusAccepted {
		t.Fatalf("expected viewer default run 202, got %d: %s", vwRunRec.Code, vwRunRec.Body.String())
	}
	var vwRunOut struct {
		RunID string `json:"run_id"`
	}
	_ = json.Unmarshal(vwRunRec.Body.Bytes(), &vwRunOut)

	// Wait for run completion & confirm non-member admin gets 404 on run
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r := doCookieReq(h, viewerC, http.MethodGet, "/api/lite/runs/"+vwRunOut.RunID, "")
		if strings.Contains(r.Body.String(), `"state":"done"`) {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if admRun := doCookieReq(h, admC, http.MethodGet, "/api/lite/runs/"+vwRunOut.RunID, ""); admRun.Code != http.StatusNotFound {
		t.Fatalf("expected non-member admin 404 on private run, got %d", admRun.Code)
	}

	// Editor CAN override base_url on run, CANNOT manage members or delete project
	edRun := doCookieReq(h, editorC, http.MethodPost, "/api/lite/run", `{"project":"`+projResp.ID+`","case_id":"api_ping","base_url":"`+altSrv.URL+`"}`)
	if edRun.Code != http.StatusAccepted {
		t.Fatalf("expected editor base_url override 202, got %d: %s", edRun.Code, edRun.Body.String())
	}
	var edRunOut struct {
		RunID string `json:"run_id"`
	}
	_ = json.Unmarshal(edRun.Body.Bytes(), &edRunOut)
	if mForb := doCookieReq(h, editorC, http.MethodDelete, "/api/lite/projects/"+projResp.ID, ""); mForb.Code != http.StatusForbidden {
		t.Fatalf("expected editor 403 deleting project, got %d", mForb.Code)
	}

	// Wait for editor run completion, then verify viewer rerun WITHOUT base_url does NOT inherit editor's altSrv.URL!
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r := doCookieReq(h, editorC, http.MethodGet, "/api/lite/runs/"+edRunOut.RunID, "")
		if strings.Contains(r.Body.String(), `"state":"done"`) {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	vwRerun := doCookieReq(h, viewerC, http.MethodPost, "/api/lite/rerun/"+edRunOut.RunID, `{}`)
	if vwRerun.Code != http.StatusAccepted {
		t.Fatalf("expected viewer rerun 202, got %d", vwRerun.Code)
	}
	var vwRerunOut struct {
		RunID string `json:"run_id"`
	}
	_ = json.Unmarshal(vwRerun.Body.Bytes(), &vwRerunOut)
	rrRec := doCookieReq(h, viewerC, http.MethodGet, "/api/lite/runs/"+vwRerunOut.RunID, "")
	if !strings.Contains(rrRec.Body.String(), targetSrv.URL) || strings.Contains(rrRec.Body.String(), altSrv.URL) {
		t.Fatalf("viewer rerun inherited overridden base_url instead of project default: %s", rrRec.Body.String())
	}

	// Viewer cannot delete run (403); owner can delete project (removes disk dir & runs)
	if delForb := doCookieReq(h, viewerC, http.MethodDelete, "/api/lite/runs/"+vwRunOut.RunID, ""); delForb.Code != http.StatusForbidden {
		t.Fatalf("expected viewer 403 deleting run, got %d", delForb.Code)
	}
	// Wait briefly so viewer rerun settles before project delete
	time.Sleep(150 * time.Millisecond)
	if delProj := doCookieReq(h, ownerC, http.MethodDelete, "/api/lite/projects/"+projResp.ID, ""); delProj.Code != http.StatusOK {
		t.Fatalf("expected owner 200 deleting project, got %d: %s", delProj.Code, delProj.Body.String())
	}
	if _, err := os.Stat(filepath.Join(pDir, projResp.ID)); !os.IsNotExist(err) {
		t.Fatalf("expected project directory to be deleted on disk, got err=%v", err)
	}
}

func TestMultiUser_FIFOQueue_CancelQueued_Prune_DynamicBlockedHosts_And_AdminDeleteUser(t *testing.T) {
	// LIFO trap guard: declare srv AFTER queue channel setup? Even cleaner: register defer srv.Close() BEFORE defer close(release) and defer h.Shutdown()!
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		w.WriteHeader(http.StatusOK)
	}))
	var releaseOnce sync.Once
	closeRelease := func() { releaseOnce.Do(func() { close(release) }) }
	defer slowSrv.Close()
	defer closeRelease()

	fastSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer fastSrv.Close()

	h, _, _, _, _ := setupMultiUserWebUI(t, func(o *Options) {
		o.MaxConcurrentRuns = 1
		o.MaxQueuedRuns = 1
		o.MaxRunsPerProject = 2
	})
	defer h.Shutdown()

	admC := loginCookie(t, h, "admin@team.local", "AdminStrong!123")
	_ = doCookieReq(h, admC, http.MethodPost, "/api/lite/admin/users", `{"email":"qa@team.local","name":"QA","password":"TempPass!123","role":"member"}`)
	qaOld := loginCookie(t, h, "qa@team.local", "TempPass!123")
	qaC := doCookieReq(h, qaOld, http.MethodPost, "/api/lite/account/password", `{"current_password":"TempPass!123","new_password":"QaStrong!999"}`).Result().Cookies()[0]

	// Personal gta_ API key lifecycle
	keyCreate := doCookieReq(h, qaC, http.MethodPost, "/api/lite/account/keys", `{"label":"My CLI"}`)
	if keyCreate.Code != http.StatusCreated {
		t.Fatalf("create personal key failed: %d %s", keyCreate.Code, keyCreate.Body.String())
	}
	var keyResp struct {
		ID  string `json:"id"`
		Key string `json:"key"`
	}
	_ = json.Unmarshal(keyCreate.Body.Bytes(), &keyResp)
	if !strings.HasPrefix(keyResp.Key, "gta_") {
		t.Fatalf("expected gta_ key, got %q", keyResp.Key)
	}
	// Personal key works to create project
	pReq := httptest.NewRequest(http.MethodPost, "/api/lite/projects", strings.NewReader(`{"name":"QueueProj","base_url":"`+slowSrv.URL+`"}`))
	pReq.Header.Set("X-Api-Key", keyResp.Key)
	pRec := httptest.NewRecorder()
	h.ServeHTTP(pRec, pReq)
	if pRec.Code != http.StatusCreated {
		t.Fatalf("personal key project create failed: %d %s", pRec.Code, pRec.Body.String())
	}
	var pOut struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(pRec.Body.Bytes(), &pOut)

	// Import slow & fast cases
	imp := `{"files":[` +
		`{"filename":"slow.yaml","content":"id: slow_api\nname: Slow\ntype: api\nrequests:\n  - method: GET\n    url: /\n    assert: { status: 200 }\n"},` +
		`{"filename":"fast.yaml","content":"id: fast_api\nname: Fast\ntype: api\nrequests:\n  - method: GET\n    url: /\n    assert: { status: 200 }\n"}]}`
	_ = doCookieReq(h, qaC, http.MethodPost, "/api/lite/projects/"+pOut.ID+"/import", imp)

	// Run 1 starts -> running; Run 2 queues -> queued; Run 3 -> 429
	r1 := doCookieReq(h, qaC, http.MethodPost, "/api/lite/run", `{"project":"`+pOut.ID+`","case_id":"slow_api"}`)
	if r1.Code != http.StatusAccepted || !strings.Contains(r1.Body.String(), `"running"`) {
		t.Fatalf("expected run1 running, got %d %s", r1.Code, r1.Body.String())
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("run1 did not hit server")
	}

	r2 := doCookieReq(h, qaC, http.MethodPost, "/api/lite/run", `{"project":"`+pOut.ID+`","case_id":"fast_api","base_url":"`+fastSrv.URL+`"}`)
	if r2.Code != http.StatusAccepted || !strings.Contains(r2.Body.String(), `"queued"`) {
		t.Fatalf("expected run2 queued, got %d %s", r2.Code, r2.Body.String())
	}
	var r2Out struct {
		RunID string `json:"run_id"`
	}
	_ = json.Unmarshal(r2.Body.Bytes(), &r2Out)

	r3 := doCookieReq(h, qaC, http.MethodPost, "/api/lite/run", `{"project":"`+pOut.ID+`","case_id":"fast_api"}`)
	if r3.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when queue full, got %d %s", r3.Code, r3.Body.String())
	}

	// Cancel queued run2 -> transitions immediately to cancelled, opening queue slot
	if canR2 := doCookieReq(h, qaC, http.MethodPost, "/api/lite/runs/"+r2Out.RunID+"/cancel", ""); canR2.Code != http.StatusOK {
		t.Fatalf("cancel queued failed: %d %s", canR2.Code, canR2.Body.String())
	}
	r2Get := doCookieReq(h, qaC, http.MethodGet, "/api/lite/runs/"+r2Out.RunID, "")
	if !strings.Contains(r2Get.Body.String(), string(agent.StateCancelled)) {
		t.Fatalf("expected cancelled state for run2, got %s", r2Get.Body.String())
	}

	// Release slow run1 & wait for completion
	closeRelease()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		list := doCookieReq(h, qaC, http.MethodGet, "/api/lite/runs?project="+pOut.ID, "")
		if strings.Contains(list.Body.String(), `"state":"done"`) {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	// Dynamic blocked host: admin blocks 127.0.0.1 -> API run fails with safety block -> admin removes -> run passes!
	if bhAdd := doCookieReq(h, admC, http.MethodPost, "/api/lite/admin/blocked-hosts", `{"pattern":"127.0.0.1","reason":"temp block"}`); bhAdd.Code != http.StatusCreated {
		t.Fatalf("add blocked host failed: %d %s", bhAdd.Code, bhAdd.Body.String())
	}
	blockedRun := doCookieReq(h, qaC, http.MethodPost, "/api/lite/run", `{"project":"`+pOut.ID+`","case_id":"fast_api","base_url":"`+fastSrv.URL+`"}`)
	var bOut struct {
		RunID string `json:"run_id"`
	}
	_ = json.Unmarshal(blockedRun.Body.Bytes(), &bOut)
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		gr := doCookieReq(h, qaC, http.MethodGet, "/api/lite/runs/"+bOut.RunID, "")
		if strings.Contains(gr.Body.String(), `"state":"failed"`) {
			if !strings.Contains(gr.Body.String(), "safety block") {
				t.Fatalf("expected safety block error on blocked host run, got %s", gr.Body.String())
			}
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	if bhDel := doCookieReq(h, admC, http.MethodDelete, "/api/lite/admin/blocked-hosts?pattern=127.0.0.1", ""); bhDel.Code != http.StatusOK {
		t.Fatalf("remove blocked host failed: %d %s", bhDel.Code, bhDel.Body.String())
	}

	// Run 3 fast runs to verify MaxRunsPerProject=2 auto-prune retains at most 2 completed runs
	for i := 0; i < 3; i++ {
		fr := doCookieReq(h, qaC, http.MethodPost, "/api/lite/run", `{"project":"`+pOut.ID+`","case_id":"fast_api","base_url":"`+fastSrv.URL+`"}`)
		var fOut struct {
			RunID string `json:"run_id"`
		}
		_ = json.Unmarshal(fr.Body.Bytes(), &fOut)
		deadline = time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			gr := doCookieReq(h, qaC, http.MethodGet, "/api/lite/runs/"+fOut.RunID, "")
			if strings.Contains(gr.Body.String(), `"state":"done"`) {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	allRunsRec := doCookieReq(h, qaC, http.MethodGet, "/api/lite/runs?project="+pOut.ID, "")
	var listed []runstore.RunRecord
	_ = json.Unmarshal(allRunsRec.Body.Bytes(), &listed)
	if len(listed) > 2 {
		t.Fatalf("expected prune to retain <= 2 completed runs, got %d", len(listed))
	}

	// Admin delete QA user returns 409 without transfer/delete_owned, then succeeds with delete_owned=true and rejects old personal key
	usersRec := doCookieReq(h, admC, http.MethodGet, "/api/lite/admin/users", "")
	var users []struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	_ = json.Unmarshal(usersRec.Body.Bytes(), &users)
	var qaUID string
	for _, u := range users {
		if u.Email == "qa@team.local" {
			qaUID = u.ID
			break
		}
	}
	if qaUID == "" {
		t.Fatal("failed to find qa user ID")
	}
	if del409 := doCookieReq(h, admC, http.MethodDelete, "/api/lite/admin/users/"+qaUID, ""); del409.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting user owning projects, got %d: %s", del409.Code, del409.Body.String())
	}
	if delOK := doCookieReq(h, admC, http.MethodDelete, "/api/lite/admin/users/"+qaUID+"?delete_owned=true", ""); delOK.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting user with delete_owned=true, got %d: %s", delOK.Code, delOK.Body.String())
	}
	deadKeyReq := httptest.NewRequest(http.MethodGet, "/api/lite/projects", nil)
	deadKeyReq.Header.Set("X-Api-Key", keyResp.Key)
	deadKeyRec := httptest.NewRecorder()
	h.ServeHTTP(deadKeyRec, deadKeyReq)
	if deadKeyRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected deleted user's personal key rejected with 401, got %d", deadKeyRec.Code)
	}
}
