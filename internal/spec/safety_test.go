package spec_test

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-go-golems/gotest-agent/internal/spec"
	"gopkg.in/yaml.v3"
)

func TestSafety_ValidateTargetURL_And_ResolveURL(t *testing.T) {
	allowExample := spec.SafetyConfig{AllowedHosts: []string{"app.example.com", "localhost", "127.0.0.1"}}

	blocked := []string{
		"//169.254.169.254/latest/meta-data",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"http://169.254.169.254/latest/meta-data/",
		"http://[::ffff:169.254.169.254]/latest/meta-data/",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://[fe80::1]/",
		"http://0.0.0.0/",
		"https://evil.example.net/",
	}
	for _, u := range blocked {
		if err := spec.ValidateTargetURL(u, allowExample); err == nil {
			t.Errorf("expected ValidateTargetURL(%q) to fail, got nil", u)
		}
		if _, err := spec.ResolveURL("https://app.example.com", u, allowExample); err == nil {
			t.Errorf("expected ResolveURL(..., %q) to fail, got nil", u)
		}
	}

	// Trailing dot normalization against deny_hosts
	denyLocal := spec.SafetyConfig{DenyHosts: []string{"localhost", "10.0.0.0/8", "::1"}}
	for _, u := range []string{"http://localhost./secret", "http://10.20.30.40/admin", "http://[::1]:3000/"} {
		if err := spec.ValidateTargetURL(u, denyLocal); err == nil {
			t.Errorf("expected %q to be denied by CIDR/normalized host check", u)
		}
	}

	// Allowed URLs still succeed
	for _, u := range []string{"https://app.example.com/dashboard", "/login", "?tab=1"} {
		if err := spec.ValidateTargetURL(u, allowExample); err != nil {
			t.Errorf("expected ValidateTargetURL(%q) to pass, got %v", u, err)
		}
	}
}

func TestSafety_ApplyGlobalSafety_CannotBeLoosenedByYAML(t *testing.T) {
	yamlData := `
allowed_hosts: ["*"]
deny_hosts: []
enforced_deny_hosts: []
enforced_allowed_hosts: []
`
	var parsed spec.SafetyConfig
	if err := yaml.Unmarshal([]byte(yamlData), &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.EnforcedDenyHosts) != 0 || len(parsed.EnforcedAllowedHosts) != 0 {
		t.Fatal("YAML must never populate enforced_* fields")
	}

	eff := spec.ApplyGlobalSafety(parsed, []string{"127.0.0.1", "10.0.0.0/8"}, []string{"asisten.digital", "*.asisten.digital"})
	if err := spec.ValidateTargetURL("https://pos.asisten.digital/pos", eff); err != nil {
		t.Fatalf("expected pos.asisten.digital to be allowed: %v", err)
	}
	if err := spec.ValidateTargetURL("http://127.0.0.1:3100/", eff); err == nil {
		t.Fatal("expected 127.0.0.1 to be blocked by GOTEST_DENY_HOSTS even with allowed_hosts: [*]")
	}
	if err := spec.ValidateTargetURL("http://10.20.30.40/", eff); err == nil {
		t.Fatal("expected 10.0.0.0/8 to be blocked by GOTEST_DENY_HOSTS")
	}
	if err := spec.ValidateTargetURL("https://evil.com/", eff); err == nil {
		t.Fatal("expected non-allowlisted domain to be blocked by GOTEST_ALLOWED_HOSTS")
	}
}

func TestSafety_SafePathWithin_BlocksDotfilesLocalYAMLAndSymlinks(t *testing.T) {
	root := t.TempDir()
	projDir := filepath.Join(root, "demo")
	outsideDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(projDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(projDir, ".auth"), 0755); err != nil {
		t.Fatal(err)
	}

	validCase := filepath.Join(projDir, "cases", "01.yaml")
	_ = os.WriteFile(validCase, []byte("id: c1\n"), 0644)
	_ = os.WriteFile(filepath.Join(projDir, ".env.local"), []byte("SECRET=1\n"), 0600)
	_ = os.WriteFile(filepath.Join(projDir, ".auth", "admin.json"), []byte("{}"), 0600)
	_ = os.WriteFile(filepath.Join(projDir, "cases", "override.local.yaml"), []byte("id: local\n"), 0644)
	outsideSecret := filepath.Join(outsideDir, "secret.yaml")
	_ = os.WriteFile(outsideSecret, []byte("leak"), 0600)

	// Symlink escaping root and symlink pointing to dotfile inside root
	_ = os.Symlink(outsideSecret, filepath.Join(projDir, "cases", "escape.yaml"))
	_ = os.Symlink(filepath.Join(projDir, ".env.local"), filepath.Join(projDir, "cases", "env_link.yaml"))

	opts := spec.SafePathOptions{
		DenyDotfiles:  true,
		DenyLocalYAML: true,
		AllowedExts:   []string{".yaml", ".yml"},
	}

	if got, err := spec.SafePathWithin(root, "demo/cases/01.yaml", opts); err != nil || !strings.HasSuffix(got, "01.yaml") {
		t.Fatalf("expected valid case to succeed, got %q err=%v", got, err)
	}

	badPaths := []string{
		"",
		"../secret.yaml",
		"demo/.env.local",
		"demo/.auth/admin.json",
		"demo/cases/override.local.yaml",
		"demo/cases/escape.yaml",
		"demo/cases/env_link.yaml",
		"demo/notes.txt",
		"bad\x00.yaml",
	}
	for _, p := range badPaths {
		if _, err := spec.SafePathWithin(root, p, opts); err == nil {
			t.Errorf("expected SafePathWithin(%q) to be rejected", p)
		}
	}
}

func TestVars_IsReservedServerEnv_BlocksSecretInterpolation(t *testing.T) {
	t.Setenv("JWT_SECRET", "top-secret-jwt-value")
	t.Setenv("REC_PASS_DEMO", "demo-user-pass")

	if got := spec.Interpolate("tok=${JWT_SECRET}", nil); got != "tok=" {
		t.Fatalf("expected reserved server env JWT_SECRET to be redacted from os.LookupEnv, got %q", got)
	}
	// Explicit case vars still work if spec provides its own local variable
	if got := spec.Interpolate("tok=${JWT_SECRET}", map[string]string{"JWT_SECRET": "local-var"}); got != "tok=local-var" {
		t.Fatalf("expected local vars fallback to still work, got %q", got)
	}
	// Normal .env.local test password vars still work
	if got := spec.Interpolate("pw=${REC_PASS_DEMO}", nil); got != "pw=demo-user-pass" {
		t.Fatalf("expected REC_PASS_DEMO to interpolate normally, got %q", got)
	}
}

func TestSafety_ValidateHostIP_And_DNSRebinding(t *testing.T) {
	safety := spec.SafetyConfig{
		EnforcedDenyHosts: []string{"10.20.30.0/24", "169.254.0.0/16"},
	}
	fakeLookup := func(ip string) func(context.Context, string) ([]net.IPAddr, error) {
		return func(_ context.Context, _ string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP(ip)}}, nil
		}
	}

	// DNS resolving external hostname to loopback (e.g. *.nip.io) must be blocked
	if err := spec.ValidateTargetURLWithDNS(context.Background(), "http://127.0.0.1.nip.io/admin", safety, fakeLookup("127.0.0.1")); err == nil {
		t.Fatal("expected DNS rebinding to 127.0.0.1 via nip.io to be blocked")
	}
	// DNS resolving to cloud metadata must be blocked
	if err := spec.ValidateTargetURLWithDNS(context.Background(), "http://meta.evil.test/latest", safety, fakeLookup("169.254.169.254")); err == nil {
		t.Fatal("expected DNS resolution to 169.254.169.254 to be blocked")
	}
	// DNS resolving to denied CIDR must be blocked
	if err := spec.ValidateTargetURLWithDNS(context.Background(), "http://db.evil.test/", safety, fakeLookup("10.20.30.40")); err == nil {
		t.Fatal("expected DNS resolution to 10.20.30.40 to be blocked")
	}
	// Public IP passes when not denied
	if err := spec.ValidateTargetURLWithDNS(context.Background(), "https://app.example.com/", safety, fakeLookup("93.184.216.34")); err != nil {
		t.Fatalf("expected public IP to pass, got %v", err)
	}
	// localhost resolves to 127.0.0.1 cleanly when localhost is not denied
	if err := spec.ValidateTargetURLWithDNS(context.Background(), "http://localhost:8090/", safety, fakeLookup("127.0.0.1")); err != nil {
		t.Fatalf("expected localhost to be allowed when not denied, got %v", err)
	}
}

func TestVault_LoadProjectEnvOnly_ListAndDeleteKeys(t *testing.T) {
	cwdDir := t.TempDir()
	projDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(cwdDir, ".env.local"), []byte("LEAKED_CWD=hostsecret\n"), 0600)

	oldWd, _ := os.Getwd()
	_ = os.Chdir(cwdDir)
	defer func() { _ = os.Chdir(oldWd) }()

	envPath := filepath.Join(projDir, ".env.local")
	if err := spec.UpsertEnvLocal(envPath, "APP_PASS", "s3cr3t"); err != nil {
		t.Fatalf("UpsertEnvLocal APP_PASS: %v", err)
	}
	if err := spec.UpsertEnvLocal(envPath, "API_TOKEN", "tok-9"); err != nil {
		t.Fatalf("UpsertEnvLocal API_TOKEN: %v", err)
	}

	isolated := spec.LoadProjectEnvOnly(projDir)
	if _, leaked := isolated["LEAKED_CWD"]; leaked {
		t.Fatal("LoadProjectEnvOnly must never inherit cwd .env.local secrets")
	}
	if isolated["APP_PASS"] != "s3cr3t" || isolated["API_TOKEN"] != "tok-9" {
		t.Fatalf("unexpected project env values: %+v", isolated)
	}

	keys, err := spec.ListEnvLocalKeys(envPath)
	if err != nil || len(keys) != 2 || keys[0] != "API_TOKEN" || keys[1] != "APP_PASS" {
		t.Fatalf("expected sorted keys [API_TOKEN APP_PASS], got %v err=%v", keys, err)
	}
	if err := spec.DeleteEnvLocalKey(envPath, "APP_PASS"); err != nil {
		t.Fatalf("DeleteEnvLocalKey: %v", err)
	}
	keys2, _ := spec.ListEnvLocalKeys(envPath)
	if len(keys2) != 1 || keys2[0] != "API_TOKEN" {
		t.Fatalf("expected only API_TOKEN remaining, got %v", keys2)
	}
}
