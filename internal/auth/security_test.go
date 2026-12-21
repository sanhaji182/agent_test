package auth_test

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/auth"
	"golang.org/x/crypto/bcrypt"
)

func TestSeedDefaultAdmin_NoWeakFallback(t *testing.T) {
	us := auth.NewUserStore()
	if u := us.SeedDefaultAdmin("admin@gotest.local", "", "Admin"); u != nil {
		t.Fatalf("expected nil when password is empty (no admin123 fallback), got %+v", u)
	}
	if us.Count() != 0 {
		t.Fatalf("expected 0 users, got %d", us.Count())
	}
	if _, err := us.Authenticate("admin@gotest.local", "admin123"); err == nil {
		t.Fatal("must reject weak fallback password admin123")
	}
	if u := us.SeedDefaultAdmin("admin@gotest.local", "short", "Admin"); u != nil {
		t.Fatal("expected nil for < 8 char admin seed password")
	}
}

func TestSeedDefaultAdminHash_Authenticate(t *testing.T) {
	pw := "StrongPass!9876"
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	us := auth.NewUserStore()
	if bad := us.SeedDefaultAdminHash("admin@gotest.local", "not-a-bcrypt-hash", "Admin"); bad != nil {
		t.Fatal("expected nil for malformed bcrypt hash")
	}
	u := us.SeedDefaultAdminHash("admin@gotest.local", string(hash), "Admin")
	if u == nil {
		t.Fatal("expected seeded user from valid bcrypt hash")
	}
	got, err := us.Authenticate("ADMIN@gotest.local", pw)
	if err != nil || got == nil || got.Role != auth.RoleAdmin {
		t.Fatalf("expected successful auth, got user=%v err=%v", got, err)
	}
	if _, err := us.Authenticate("admin@gotest.local", "wrong-pass"); err == nil {
		t.Fatal("expected error for wrong password")
	}
}

func TestConstantTimeEqual(t *testing.T) {
	if auth.ConstantTimeEqual("", "") {
		t.Fatal("empty strings must return false")
	}
	if auth.ConstantTimeEqual("abc", "abd") {
		t.Fatal("mismatched strings must return false")
	}
	if !auth.ConstantTimeEqual("secret-token-123", "secret-token-123") {
		t.Fatal("matching strings must return true")
	}
}

func TestIsSecureRequest(t *testing.T) {
	rPlain := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	if auth.IsSecureRequest(rPlain) {
		t.Fatal("plain HTTP should not be secure")
	}

	rXFP := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	rXFP.Header.Set("X-Forwarded-Proto", "https, http")
	if !auth.IsSecureRequest(rXFP) {
		t.Fatal("X-Forwarded-Proto: https should be detected as secure")
	}

	rTLS := httptest.NewRequest(http.MethodGet, "https://example.com/", nil)
	rTLS.TLS = &tls.ConnectionState{}
	if !auth.IsSecureRequest(rTLS) {
		t.Fatal("TLS connection should be secure")
	}
}

func TestRateLimiter_And_ClientIP(t *testing.T) {
	rl := auth.NewRateLimiter(3, time.Minute)
	for i := 0; i < 3; i++ {
		if !rl.Allow("1.2.3.4") {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
	}
	if rl.Allow("1.2.3.4") {
		t.Fatal("4th attempt should be rate-limited")
	}
	if !rl.Allow("5.6.7.8") {
		t.Fatal("different IP should be allowed")
	}

	// Spoofed X-Forwarded-For from public IP must be ignored when TRUST_PROXY is unset
	reqPub := httptest.NewRequest(http.MethodPost, "/", nil)
	reqPub.RemoteAddr = "198.51.100.7:4321"
	reqPub.Header.Set("X-Forwarded-For", "203.0.113.99")
	if ip := auth.ClientIP(reqPub); ip != "198.51.100.7" {
		t.Fatalf("expected RemoteAddr IP 198.51.100.7, got %q", ip)
	}

	// Loopback reverse proxy X-Forwarded-For should be honored
	reqLocal := httptest.NewRequest(http.MethodPost, "/", nil)
	reqLocal.RemoteAddr = "127.0.0.1:54321"
	reqLocal.Header.Set("X-Forwarded-For", "203.0.113.42, 127.0.0.1")
	if ip := auth.ClientIP(reqLocal); ip != "203.0.113.42" {
		t.Fatalf("expected forwarded IP 203.0.113.42 from loopback proxy, got %q", ip)
	}
}

func TestRequireAnyRole_StopsOnForbidden(t *testing.T) {
	called := false
	mw := auth.RequireAnyRole(auth.RoleAdmin, auth.RoleReviewer)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(auth.WithClaims(req.Context(), &auth.Claims{UserID: "u1", Email: "u1@test", Role: string(auth.RoleMember)}))
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
	if called {
		t.Fatal("downstream handler must not be called when RequireAnyRole denies access")
	}
}

func TestUserStore_MustChangePassword_TokenVersion_And_PersonalKeys(t *testing.T) {
	us := auth.NewUserStore()
	u, err := us.CreateWithOptions("dev@team.local", "TempPass!123", "Dev", auth.RoleMember, true)
	if err != nil {
		t.Fatalf("CreateWithOptions: %v", err)
	}
	if !u.MustChangePassword || u.TokenVersion != 1 {
		t.Fatalf("expected must_change_password=true and token_version=1, got %+v", u)
	}

	u2, err := us.ChangePassword(u.ID, "TempPass!123", "NewStrong!456")
	if err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if u2.MustChangePassword || u2.TokenVersion != 2 {
		t.Fatalf("expected must_change_password=false and token_version=2, got %+v", u2)
	}

	u3, err := us.AdminResetPassword(u.ID, "ResetPass!789", true)
	if err != nil || !u3.MustChangePassword || u3.TokenVersion != 3 {
		t.Fatalf("unexpected AdminResetPassword state: %+v err=%v", u3, err)
	}

	u4, err := us.Update(u.ID, "Dev", auth.RoleMember, false, "")
	if err != nil || u4.IsActive || u4.TokenVersion != 4 {
		t.Fatalf("expected deactivation to bump TokenVersion to 4, got %+v err=%v", u4, err)
	}

	ks := auth.NewKeyStore()
	k1, err := ks.CreateForUser("Dev Key", auth.RoleMember, u.Email, u.ID)
	if err != nil {
		t.Fatalf("CreateForUser: %v", err)
	}
	if full, ok := ks.ValidateFull(k1.Key); !ok || full.OwnerUserID != u.ID {
		t.Fatalf("expected ValidateFull to return owner %q, got %+v ok=%v", u.ID, full, ok)
	}
	if _, err := ks.CreateForUser("Other Key", auth.RoleAdmin, "a@test", "other-id"); err != nil {
		t.Fatalf("CreateForUser 2: %v", err)
	}
	if mine := ks.ListByOwner(u.ID); len(mine) != 1 || mine[0].ID != k1.ID {
		t.Fatalf("expected 1 key for %s, got %+v", u.ID, mine)
	}
}
