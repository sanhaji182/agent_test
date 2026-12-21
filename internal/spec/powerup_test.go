package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVaultUpsertLoadAndPasswordSteps(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env.local")

	if err := UpsertEnvLocal(envPath, "REC_PASS_LOGIN", `s3cr3t"pass\n!`); err != nil {
		t.Fatalf("UpsertEnvLocal 1: %v", err)
	}
	specialVal, _ := LoadEnvFile(envPath)
	if specialVal["REC_PASS_LOGIN"] != `s3cr3t"pass\n!` {
		t.Fatalf("expected literal backslash-n + quote round-trip, got %q", specialVal["REC_PASS_LOGIN"])
	}
	if err := UpsertEnvLocal(envPath, "OTHER_VAR", "keep_me"); err != nil {
		t.Fatalf("UpsertEnvLocal 2: %v", err)
	}
	if err := UpsertEnvLocal(envPath, "REC_PASS_LOGIN", "updated_secret_99"); err != nil {
		t.Fatalf("UpsertEnvLocal update: %v", err)
	}

	info, err := os.Stat(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("expected 0600 permissions on .env.local, got %o", info.Mode().Perm())
	}

	loaded, err := LoadEnvFile(envPath)
	if err != nil {
		t.Fatalf("LoadEnvFile: %v", err)
	}
	if loaded["REC_PASS_LOGIN"] != "updated_secret_99" || loaded["OTHER_VAR"] != "keep_me" {
		t.Fatalf("unexpected parsed env map: %+v", loaded)
	}

	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("REC_PASS_LOGIN=from_env\nBASE_ONLY=yes\n"), 0600); err != nil {
		t.Fatal(err)
	}
	projEnv := LoadProjectEnv(dir)
	if projEnv["REC_PASS_LOGIN"] != "updated_secret_99" {
		t.Fatalf("expected .env.local to override .env, got %q", projEnv["REC_PASS_LOGIN"])
	}
	if projEnv["BASE_ONLY"] != "yes" {
		t.Fatalf("expected BASE_ONLY=yes, got %q", projEnv["BASE_ONLY"])
	}

	steps := []Step{
		{Name: "Fill Username", Action: "fill", Selector: "#user", Value: "admin"},
		{Name: "Fill Password", Action: "fill", Selector: "#pass", Value: "rahasia_lokal", Secret: true},
		{Name: "Fill Pin", Action: "fill", Selector: "#pin", Value: "pin_rahasia", Secret: true},
	}
	vaulted, keys, outEnv, err := VaultPasswordSteps(dir, "test-login", steps)
	if err != nil {
		t.Fatalf("VaultPasswordSteps: %v", err)
	}
	if len(keys) != 2 || keys[0] != "REC_PASS_TEST_LOGIN" || keys[1] != "REC_PASS_TEST_LOGIN_2" {
		t.Fatalf("unexpected vaulted keys: %+v", keys)
	}
	if vaulted[0].Value != "admin" {
		t.Fatalf("username modified unexpectedly: %q", vaulted[0].Value)
	}
	if vaulted[1].Value != "${REC_PASS_TEST_LOGIN}" || vaulted[1].Secret {
		t.Fatalf("expected placeholder and Secret=false, got %+v", vaulted[1])
	}
	if vaulted[2].Value != "${REC_PASS_TEST_LOGIN_2}" || vaulted[2].Secret {
		t.Fatalf("expected placeholder 2 and Secret=false, got %+v", vaulted[2])
	}
	afterVault, _ := LoadEnvFile(outEnv)
	if afterVault["REC_PASS_TEST_LOGIN"] != "rahasia_lokal" || afterVault["REC_PASS_TEST_LOGIN_2"] != "pin_rahasia" {
		t.Fatalf("vault file missing secrets: %+v", afterVault)
	}
}

func TestAnnotationsAndSelectCasesInOrder(t *testing.T) {
	smoke := &TestCaseSpec{
		ID: "smoke_1",
		Type: "ui",
		Steps: []Step{
			{Action: "goto", URL: "/"},
			{Action: "assert_no_dom_errors"},
			{Action: "fill", Selector: "#exampleInputPassword", Value: "plaintext123"},
		},
	}
	AnnotateCaseSpec(smoke)
	if smoke.AssertionCount != 0 {
		t.Fatalf("expected 0 business assertions (assert_no_dom_errors excluded), got %d", smoke.AssertionCount)
	}
	if !smoke.HasLiteralSecret {
		t.Fatalf("expected HasLiteralSecret=true for plaintext password fill")
	}

	verified := &TestCaseSpec{
		ID:   "verified_1",
		Type: "ui",
		Steps: []Step{
			{Action: "goto", URL: "/"},
			{Action: "fill", Selector: "#exampleInputPassword", Value: "${REC_PASS_VERIFIED_1}"},
			{Action: "assert_text", Selector: "h1", Contains: "Dashboard"},
			{Action: "assert_visible", Selector: "#chart"},
		},
	}
	AnnotateCaseSpec(verified)
	if verified.AssertionCount != 2 {
		t.Fatalf("expected 2 business assertions, got %d", verified.AssertionCount)
	}
	if verified.HasLiteralSecret {
		t.Fatalf("expected HasLiteralSecret=false when using ${VAR}")
	}

	selected := SelectCasesInOrder([]*TestCaseSpec{smoke, verified}, []string{"verified_1__row1", "verified_1__row2", "smoke_1"})
	if len(selected) != 2 || selected[0].ID != "verified_1" || selected[1].ID != "smoke_1" {
		t.Fatalf("unexpected SelectCasesInOrder result: %+v", selected)
	}
}

func TestExpandCasesForRun_DatasetsAndCallCase(t *testing.T) {
	projDir := t.TempDir()
	proj := DefaultProjectConfig("expand-test", "http://127.0.0.1:9999")
	proj.Dir = projDir

	csvPath := filepath.Join(projDir, "rows.csv")
	if err := os.WriteFile(csvPath, []byte("_name,username,role\nAdmin Valid,200090,ppk\nPokja Valid,200091,pokja\n"), 0644); err != nil {
		t.Fatal(err)
	}

	helper := &TestCaseSpec{
		ID:   "helper_open",
		Type: "ui",
		Steps: []Step{
			{Name: "Open home", Action: "goto", URL: "/"},
		},
	}
	mainCase := &TestCaseSpec{
		ID:          "main_dd",
		Name:        "Main Flow",
		Type:        "ui",
		DatasetFile: "rows.csv",
		Steps: []Step{
			{Action: "call_case", Call: "helper_open"},
			{Name: "Check role", Action: "assert_text", Selector: "#r", Contains: "{{role}}"},
		},
	}
	expanded, err := ExpandCasesForRun(proj, []*TestCaseSpec{helper, mainCase}, []*TestCaseSpec{mainCase})
	if err != nil {
		t.Fatalf("ExpandCasesForRun: %v", err)
	}
	if len(expanded) != 2 {
		t.Fatalf("expected 2 expanded rows, got %d", len(expanded))
	}
	if expanded[0].ID != "main_dd__row1" || expanded[0].Name != "Main Flow [Admin Valid]" || expanded[0].DatasetVars["username"] != "200090" {
		t.Fatalf("unexpected row1: %+v", expanded[0])
	}
	if expanded[1].ID != "main_dd__row2" || expanded[1].DatasetVars["role"] != "pokja" {
		t.Fatalf("unexpected row2: %+v", expanded[1])
	}
	if len(expanded[0].Steps) != 2 || expanded[0].Steps[0].Action != "goto" || !strings.HasPrefix(expanded[0].Steps[0].Name, "[helper_open]") {
		t.Fatalf("call_case did not inline steps properly: %+v", expanded[0].Steps)
	}

	// Path traversal check
	badDS := &TestCaseSpec{ID: "bad_ds", Name: "Bad", Type: "ui", DatasetFile: "../../etc/passwd"}
	if _, err := ExpandCasesForRun(proj, nil, []*TestCaseSpec{badDS}); err == nil || !strings.Contains(err.Error(), "escapes project directory") {
		t.Fatalf("expected dataset traversal error, got %v", err)
	}

	// Cycle check
	cycA := &TestCaseSpec{ID: "cyc_a", Type: "ui", Steps: []Step{{Action: "call_case", Call: "cyc_b"}}}
	cycB := &TestCaseSpec{ID: "cyc_b", Type: "ui", Steps: []Step{{Action: "call_case", Call: "cyc_a"}}}
	if _, err := ExpandCasesForRun(proj, []*TestCaseSpec{cycA, cycB}, []*TestCaseSpec{cycA}); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("expected call_case cycle error, got %v", err)
	}
}
