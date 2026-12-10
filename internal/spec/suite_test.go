package spec

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSuiteCRUDAndIsolationFromDiscoverCases(t *testing.T) {
	projDir := setupTestProject(t)

	// Add a real test case inside cases/
	if err := os.WriteFile(filepath.Join(projDir, "cases", "01_a.yaml"), []byte("id: case_a\nname: Case A\ntype: ui\nsteps:\n  - { action: goto, url: /a }\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Empty project returns empty suites cleanly
	initial, err := DiscoverSuites(projDir)
	if err != nil || len(initial) != 0 {
		t.Fatalf("expected 0 initial suites, got %d err=%v", len(initial), err)
	}

	// Create suite with custom order
	s1 := &TestSuiteSpec{
		ID:          "estafet_uat",
		Name:        "Estafet UAT Lengkap",
		Description: "Gabungan alur berurutan",
		FailFast:    true,
		CaseIDs:     []string{"case_b", "case_a", "case_c"},
	}
	p1, err := CreateSuiteInProject(projDir, s1)
	if err != nil {
		t.Fatalf("CreateSuiteInProject failed: %v", err)
	}
	if p1 == "" {
		t.Fatal("expected non-empty suite path")
	}

	// Duplicate ID must conflict
	if _, err := CreateSuiteInProject(projDir, s1); !errors.Is(err, ErrSuiteConflict) {
		t.Fatalf("expected ErrSuiteConflict, got %v", err)
	}

	// DiscoverSuites returns ordered CaseIDs; DiscoverCases must ignore suites/
	suites, err := DiscoverSuites(projDir)
	if err != nil || len(suites) != 1 {
		t.Fatalf("expected 1 suite, got %d err=%v", len(suites), err)
	}
	if !reflect.DeepEqual(suites[0].CaseIDs, []string{"case_b", "case_a", "case_c"}) || !suites[0].FailFast {
		t.Fatalf("unexpected suite data: %+v", suites[0])
	}
	cases, err := DiscoverCases(projDir)
	if err != nil || len(cases) != 1 || cases[0].ID != "case_a" {
		t.Fatalf("DiscoverCases must ignore suites/, got %+v err=%v", cases, err)
	}

	// Update suite order & rename ID
	s1.ID = "estafet_uat_v2"
	s1.CaseIDs = []string{"case_a", "case_b"}
	s1.FailFast = false
	if _, err := SaveSuiteToFile(projDir, "estafet_uat", s1); err != nil {
		t.Fatalf("SaveSuiteToFile failed: %v", err)
	}
	reloaded, err := DiscoverSuites(projDir)
	if err != nil || len(reloaded) != 1 || reloaded[0].ID != "estafet_uat_v2" || !reflect.DeepEqual(reloaded[0].CaseIDs, []string{"case_a", "case_b"}) {
		t.Fatalf("unexpected reloaded suite: %+v err=%v", reloaded, err)
	}

	// Delete suite
	if _, err := DeleteSuiteInProject(projDir, "estafet_uat_v2"); err != nil {
		t.Fatalf("DeleteSuiteInProject failed: %v", err)
	}
	afterDel, err := DiscoverSuites(projDir)
	if err != nil || len(afterDel) != 0 {
		t.Fatalf("expected 0 suites after delete, got %d err=%v", len(afterDel), err)
	}
}
