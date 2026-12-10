package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSafetyValidateTargetURL(t *testing.T) {
	safety := SafetyConfig{
		AllowedHosts: []string{"localhost", "127.0.0.1", "*.local.test"},
		DenyHosts:    []string{"10.15.36.191", "prod.elang.go.id"},
	}

	cases := []struct {
		url     string
		wantErr bool
	}{
		{"/dashboard", false},
		{"about:blank", false},
		{"http://localhost:8082/login", false},
		{"http://127.0.0.1:9000/api", false},
		{"https://app.local.test/items", false},
		{"http://10.15.36.191:6432/query", true},
		{"https://prod.elang.go.id/login", true},
		{"https://evil.example.com/phish", true},
	}

	for _, tc := range cases {
		err := ValidateTargetURL(tc.url, safety)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateTargetURL(%q) err=%v, wantErr=%v", tc.url, err, tc.wantErr)
		}
	}
}

func TestResolveURL(t *testing.T) {
	safety := SafetyConfig{AllowedHosts: []string{"localhost"}}
	got, err := ResolveURL("http://localhost:8082/", "usulan/create", safety)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "http://localhost:8082/usulan/create" {
		t.Fatalf("got %q", got)
	}

	if _, err := ResolveURL("http://localhost:8082", "http://10.15.36.191/admin", safety); err == nil {
		t.Fatal("expected safety error for external host")
	}
}

func TestInterpolate(t *testing.T) {
	t.Setenv("TEST_ENV_USER", "budi")
	vars := map[string]string{"token": "abc-123"}

	got := Interpolate("user=${TEST_ENV_USER} fallback=${MISSING_ENV:-guest} tok={{token}} date={{date:2006-01-02}} ts={{timestamp}}", vars)
	today := time.Now().Format("2006-01-02")

	if !strings.Contains(got, "user=budi") {
		t.Fatalf("env interpolation failed: %q", got)
	}
	if !strings.Contains(got, "fallback=guest") {
		t.Fatalf("default env interpolation failed: %q", got)
	}
	if !strings.Contains(got, "tok=abc-123") {
		t.Fatalf("var interpolation failed: %q", got)
	}
	if !strings.Contains(got, "date="+today) {
		t.Fatalf("date interpolation failed: %q", got)
	}
	if strings.Contains(got, "{{timestamp}}") {
		t.Fatalf("timestamp not interpolated: %q", got)
	}
}

func TestLoadProjectAndDiscoverCases(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	projectYAML := `
name: sample-app
base_url: http://localhost:9999
safety:
  allowed_hosts: ["localhost"]
  deny_hosts: ["10.15.36.191"]
auth_profiles:
  admin:
    storage_state: .auth/admin.json
    steps:
      - { action: goto, url: /login }
`
	if err := os.WriteFile(filepath.Join(dir, "project.yaml"), []byte(projectYAML), 0644); err != nil {
		t.Fatal(err)
	}

	caseYAML := `
id: tc_01
name: Login page smoke
module: auth
tags: [smoke, uat]
expected_result: Dashboard loads cleanly
steps:
  - { action: goto, url: /login, capture: true }
  - { action: assert_visible, selector: "form" }
`
	if err := os.WriteFile(filepath.Join(dir, "cases", "01_login.yaml"), []byte(caseYAML), 0644); err != nil {
		t.Fatal(err)
	}

	multiYAML := `
cases:
  - id: tc_api_1
    name: Health API
    module: api
    tags: [api]
    requests:
      - method: GET
        url: /health
`
	if err := os.WriteFile(filepath.Join(dir, "cases", "02_api.yaml"), []byte(multiYAML), 0644); err != nil {
		t.Fatal(err)
	}

	proj, err := LoadProject(dir)
	if err != nil {
		t.Fatalf("LoadProject failed: %v", err)
	}
	if proj.Name != "sample-app" || proj.Guards.HTTPErrorMinStatus != 400 {
		t.Fatalf("unexpected project defaults: %+v", proj)
	}
	if !filepath.IsAbs(proj.AuthProfiles["admin"].StorageState) {
		t.Fatalf("expected absolute storage_state path, got %q", proj.AuthProfiles["admin"].StorageState)
	}

	cases, err := DiscoverCases(dir)
	if err != nil {
		t.Fatalf("DiscoverCases failed: %v", err)
	}
	if len(cases) != 2 {
		t.Fatalf("expected 2 cases, got %d", len(cases))
	}
	if cases[0].Type != "ui" || cases[1].Type != "api" {
		t.Fatalf("unexpected inferred types: %s, %s", cases[0].Type, cases[1].Type)
	}
	if cases[0].Strict == nil || !*cases[0].Strict {
		t.Fatal("expected strict=true by default")
	}

	filtered := FilterCases(cases, "", "api", "api", "api")
	if len(filtered) != 1 || filtered[0].ID != "tc_api_1" {
		t.Fatalf("unexpected filter result: %+v", filtered)
	}
}
