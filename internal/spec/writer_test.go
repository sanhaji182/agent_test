package spec

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupTestProject(t *testing.T) string {
	t.Helper()
	projDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(projDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	projYAML := "name: demo\nbase_url: http://127.0.0.1:8080\n"
	if err := os.WriteFile(filepath.Join(projDir, "project.yaml"), []byte(projYAML), 0644); err != nil {
		t.Fatal(err)
	}
	return projDir
}

func TestSaveCaseToFile_SingleAndMultiCase(t *testing.T) {
	projDir := setupTestProject(t)

	// 1. Single-case file update & ID rename
	singlePath := filepath.Join(projDir, "cases", "01_single.yaml")
	singleYAML := `id: single_login
name: Login Awal
module: auth
type: ui
auth_profile: admin
expected_result: Masuk dasbor
guards:
  allow_http_statuses: [404]
steps:
  - { name: "Buka login", action: goto, url: "/login", capture: true }
  - { name: "Klik masuk", action: click, selector: "text=Masuk" }
`
	if err := os.WriteFile(singlePath, []byte(singleYAML), 0644); err != nil {
		t.Fatal(err)
	}

	// 2. Multi-case file with 3 cases & advanced fields
	multiPath := filepath.Join(projDir, "cases", "02_multi.yaml")
	multiYAML := `cases:
  - id: multi_a
    name: Alur A
    module: ep2027
    type: ui
    steps:
      - name: Buka A
        action: goto
        url: /a
        expect_dialog:
          action: accept
          message_contains: Yakin?
  - id: multi_b
    name: Alur B
    module: ep2027
    type: ui
    auth_profile: ppk
    steps:
      - { name: "Buka B", action: goto, url: "/b" }
      - { name: "Ganti ke Pokja", action: switch_auth, profile: pokja }
      - { name: "Cek teks", action: assert_text, selector: "body", contains: "OK" }
  - id: multi_api
    name: API Check
    module: api
    type: api
    requests:
      - name: GET status
        method: GET
        url: /api/status
        assert:
          status: 200
`
	if err := os.WriteFile(multiPath, []byte(multiYAML), 0644); err != nil {
		t.Fatal(err)
	}

	// Update multi_b (middle case) while preserving multi_a and multi_api
	cases, err := DiscoverCases(projDir)
	if err != nil {
		t.Fatal(err)
	}
	var multiB *TestCaseSpec
	for _, c := range cases {
		if c.ID == "multi_b" {
			multiB = c
		}
	}
	if multiB == nil {
		t.Fatal("multi_b not discovered")
	}
	multiB.Name = "Alur B Terupdate"
	multiB.Steps = append(multiB.Steps, Step{
		Name:     "Screenshot Akhir",
		Action:   "screenshot",
		Capture:  true,
	})
	savedPath, err := SaveCaseToFile(projDir, "multi_b", multiB)
	if err != nil {
		t.Fatalf("SaveCaseToFile multi_b failed: %v", err)
	}
	if savedPath != multiPath {
		t.Fatalf("expected path %s, got %s", multiPath, savedPath)
	}

	// Reload all cases and verify sibling cases + updated case intact
	reloaded, err := DiscoverCases(projDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded) != 4 {
		t.Fatalf("expected 4 total cases, got %d", len(reloaded))
	}
	var gotA, gotB, gotAPI *TestCaseSpec
	for _, c := range reloaded {
		switch c.ID {
		case "multi_a":
			gotA = c
		case "multi_b":
			gotB = c
		case "multi_api":
			gotAPI = c
		}
	}
	if gotA == nil || gotA.Steps[0].ExpectDialog == nil || gotA.Steps[0].ExpectDialog.Action != "accept" {
		t.Fatalf("multi_a expect_dialog corrupted: %+v", gotA)
	}
	if gotB == nil || gotB.Name != "Alur B Terupdate" || len(gotB.Steps) != 4 || gotB.Steps[1].Profile != "pokja" {
		t.Fatalf("multi_b update mismatch: %+v", gotB)
	}
	if gotAPI == nil || len(gotAPI.Requests) != 1 || gotAPI.Requests[0].Assert.Status == nil || *gotAPI.Requests[0].Assert.Status != 200 {
		t.Fatalf("multi_api corrupted: %+v", gotAPI)
	}

	// Duplicate ID conflict rejection on SaveCaseToFile
	var singleCase *TestCaseSpec
	for _, c := range reloaded {
		if c.ID == "single_login" {
			singleCase = c
		}
	}
	singleCase.ID = "multi_a"
	if _, err := SaveCaseToFile(projDir, "single_login", singleCase); !errors.Is(err, ErrCaseConflict) {
		t.Fatalf("expected ErrCaseConflict on duplicate ID rename, got %v", err)
	}

	// Valid single-case update preserving guards
	singleCase.ID = "single_login_v2"
	singleCase.Name = "Login v2"
	if _, err := SaveCaseToFile(projDir, "single_login", singleCase); err != nil {
		t.Fatalf("SaveCaseToFile rename failed: %v", err)
	}
	reloaded2, err := DiscoverCases(projDir)
	if err != nil {
		t.Fatal(err)
	}
	var gotSingle *TestCaseSpec
	for _, c := range reloaded2 {
		if c.ID == "single_login_v2" {
			gotSingle = c
		}
	}
	if gotSingle == nil || gotSingle.Guards == nil || len(gotSingle.Guards.AllowHTTPStatuses) != 1 || gotSingle.Guards.AllowHTTPStatuses[0] != 404 {
		t.Fatalf("single_login_v2 guards lost: %+v", gotSingle)
	}
}

func TestCreateDuplicateDeleteCase(t *testing.T) {
	projDir := setupTestProject(t)

	// Create new UI case
	newCase := &TestCaseSpec{
		ID:             "uat_baru",
		Name:           "Cek Halaman Baru",
		Module:         "publik",
		Type:           "ui",
		ExpectedResult: "Halaman tampil normal",
		Steps: []Step{
			{Name: "Buka halaman", Action: "goto", URL: "/", Capture: true},
		},
	}
	p, err := CreateCaseInProject(projDir, "", newCase)
	if err != nil {
		t.Fatalf("CreateCaseInProject failed: %v", err)
	}
	if !strings.HasSuffix(p, filepath.Join("cases", "uat_baru.yaml")) {
		t.Fatalf("unexpected file path %s", p)
	}

	// Reject duplicate ID create
	if _, err := CreateCaseInProject(projDir, "other.yaml", newCase); !errors.Is(err, ErrCaseConflict) {
		t.Fatalf("expected ErrCaseConflict, got %v", err)
	}

	// Duplicate case
	cloned, err := DuplicateCaseInProject(projDir, "uat_baru", "", "")
	if err != nil {
		t.Fatalf("DuplicateCaseInProject failed: %v", err)
	}
	if cloned.ID != "uat_baru_copy" || cloned.Name != "Cek Halaman Baru (Copy)" {
		t.Fatalf("unexpected cloned metadata: %+v", cloned)
	}

	// Multi-case partial delete preserves file & remaining case
	multiPath := filepath.Join(projDir, "cases", "bundle.yaml")
	multiYAML := `cases:
  - id: keep_me
    name: Keep Me
    type: ui
    steps: [{ action: goto, url: /keep }]
  - id: drop_me
    name: Drop Me
    type: ui
    steps: [{ action: goto, url: /drop }]
`
	if err := os.WriteFile(multiPath, []byte(multiYAML), 0644); err != nil {
		t.Fatal(err)
	}

	delPath, fileDeleted, err := DeleteCaseInProject(projDir, "drop_me")
	if err != nil {
		t.Fatalf("DeleteCaseInProject multi failed: %v", err)
	}
	if fileDeleted || delPath != multiPath {
		t.Fatalf("expected multi-case file kept, got fileDeleted=%v path=%s", fileDeleted, delPath)
	}
	remaining, err := DiscoverCases(projDir)
	if err != nil {
		t.Fatal(err)
	}
	if findCaseByID(remaining, "keep_me") == nil || findCaseByID(remaining, "drop_me") != nil {
		t.Fatalf("expected keep_me present and drop_me removed")
	}

	// Delete remaining case removes the file itself
	delPath2, fileDeleted2, err := DeleteCaseInProject(projDir, "keep_me")
	if err != nil {
		t.Fatalf("DeleteCaseInProject single failed: %v", err)
	}
	if !fileDeleted2 || delPath2 != multiPath {
		t.Fatalf("expected fileDeleted=true, got %v", fileDeleted2)
	}
	if _, err := os.Stat(multiPath); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be deleted", multiPath)
	}
}

func TestLoadProject_SessionReady_AndCleanEmptySlices(t *testing.T) {
	projDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(projDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(projDir, ".auth"), 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(projDir, ".auth", "ppk.json"), []byte(`{"cookies":[{"name":"sid","value":"1"}]}`), 0644)

	projYAML := `name: demo_auth
base_url: http://127.0.0.1:8080
auth_profiles:
  ppk:
    storage_state: .auth/ppk.json
    check_url: /ppk
    steps: []
  pokja:
    storage_state: .auth/pokja.json
    check_url: /pokja
    steps: []
`
	if err := os.WriteFile(filepath.Join(projDir, "project.yaml"), []byte(projYAML), 0644); err != nil {
		t.Fatal(err)
	}
	proj, err := LoadProject(projDir)
	if err != nil {
		t.Fatalf("LoadProject failed: %v", err)
	}
	if !proj.AuthProfiles["ppk"].SessionReady || proj.AuthProfiles["ppk"].SessionUpdatedAt == "" {
		t.Fatalf("expected ppk SessionReady=true, got %+v", proj.AuthProfiles["ppk"])
	}
	if proj.AuthProfiles["pokja"].SessionReady {
		t.Fatalf("expected pokja SessionReady=false when file missing, got %+v", proj.AuthProfiles["pokja"])
	}

	c := &TestCaseSpec{
		ID:         "clean_yaml",
		Name:       "Clean Empty Slices",
		Type:       "ui",
		Tags:       []string{},
		ExportVars: []string{},
		Steps: []Step{
			{Name: "Buka", Action: "goto", URL: "/", Files: []string{}, PopupSteps: []Step{}},
		},
	}
	savedPath, err := CreateCaseInProject(projDir, "", c)
	if err != nil {
		t.Fatalf("CreateCaseInProject failed: %v", err)
	}
	rawBytes, err := os.ReadFile(savedPath)
	if err != nil {
		t.Fatal(err)
	}
	raw := string(rawBytes)
	if strings.Contains(raw, "files: []") || strings.Contains(raw, "tags: []") || strings.Contains(raw, "popup_steps: []") {
		t.Fatalf("expected empty slices omitted from saved YAML, got:\n%s", raw)
	}
}
