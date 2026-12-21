// Package auth menyediakan autentikasi JWT dan manajemen API key
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ErrUnauthorized dikembalikan saat token tidak valid
var ErrUnauthorized = errors.New("unauthorized")

// Claims adalah payload JWT yang berisi info user

type Claims struct {
	UserID             string `json:"user_id"`
	Email              string `json:"email"`
	Role               string `json:"role,omitempty"`
	TokenVersion       int    `json:"tv,omitempty"`
	MustChangePassword bool   `json:"mcp,omitempty"`
	jwt.RegisteredClaims
}

// Auth mengelola JWT token generation dan validation
type Auth struct {
	jwtSecret []byte
}

// New membuat Auth baru dengan secret key
func New(secret string) *Auth {
	return &Auth{jwtSecret: []byte(secret)}
}

// GenerateToken membuat JWT token baru untuk user (berlaku 24 jam)
func (a *Auth) GenerateToken(userID, email, role string) (string, error) {
	return a.GenerateTokenWithMeta(userID, email, role, 1, false)
}

// GenerateTokenWithMeta issues a signed JWT carrying token_version and must_change_password claims.
func (a *Auth) GenerateTokenWithMeta(userID, email, role string, tokenVersion int, mustChangePassword bool) (string, error) {
	if tokenVersion <= 0 {
		tokenVersion = 1
	}
	claims := Claims{
		UserID:             userID,
		Email:              email,
		Role:               role,
		TokenVersion:       tokenVersion,
		MustChangePassword: mustChangePassword,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(a.jwtSecret)
}

// ValidateToken memvalidasi JWT token dan mengembalikan claims
func (a *Auth) ValidateToken(tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return a.jwtSecret, nil
	})
	if err != nil {
		return nil, ErrUnauthorized
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, ErrUnauthorized
	}
	return claims, nil
}

// Middleware adalah HTTP middleware yang memvalidasi Bearer token
func (a *Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if !strings.HasPrefix(authHeader, "Bearer ") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
		claims, err := a.ValidateToken(tokenStr)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), claimsKey{}, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type claimsKey struct{}

// GetClaims mengambil claims dari context (setelah melewati middleware)
func GetClaims(ctx context.Context) *Claims {
	c, _ := ctx.Value(claimsKey{}).(*Claims)
	return c
}

// WithClaims mengembalikan context yang membawa claims, agar middleware
// RequireRole di downstream dapat membaca role user dari context.
func WithClaims(ctx context.Context, claims *Claims) context.Context {
	return context.WithValue(ctx, claimsKey{}, claims)
}

// --- Manajemen API Key ---

// GenerateAPIKey membuat API key baru (plain + hash untuk disimpan di DB)
func GenerateAPIKey() (plain string, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	plain = "gta_" + hex.EncodeToString(b) // Prefix "gta_" untuk identifikasi
	hash = HashAPIKey(plain)
	return plain, hash, nil
}

// HashAPIKey menghasilkan SHA-256 hash dari API key
func HashAPIKey(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}

// GenerateJWTSecret menghasilkan JWT secret acak untuk cookie auth
func GenerateJWTSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("auth: crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// ConstantTimeEqual membandingkan dua secret string secara constant-time (selalu false jika kosong).
func ConstantTimeEqual(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// IsSecureRequest mendeteksi apakah request masuk melalui HTTPS (langsung atau via reverse proxy).
func IsSecureRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
	if idx := strings.IndexByte(proto, ','); idx >= 0 {
		proto = strings.TrimSpace(proto[:idx])
	}
	return strings.EqualFold(proto, "https")
}

// CookieName adalah nama cookie yang digunakan untuk menyimpan JWT token dashboard
const CookieName = "gotest_token"

// SetTokenCookie menyetel JWT token sebagai httpOnly cookie
func SetTokenCookie(w http.ResponseWriter, token string) {
	SetTokenCookieForRequest(w, nil, token)
}

// SetTokenCookieForRequest menyetel JWT token sebagai httpOnly cookie dengan flag Secure mengikuti skema request.
func SetTokenCookieForRequest(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   IsSecureRequest(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   86400, // 24 hours
	})
}

// ClearTokenCookie menghapus cookie JWT
func ClearTokenCookie(w http.ResponseWriter) {
	ClearTokenCookieForRequest(w, nil)
}

// ClearTokenCookieForRequest menghapus cookie JWT dengan atribut konsisten terhadap request.
func ClearTokenCookieForRequest(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   IsSecureRequest(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

// GetTokenFromRequest mengekstrak JWT token dari cookie, lalu fallback ke Authorization header, lalu query param
func GetTokenFromRequest(r *http.Request) string {
	// Try cookie first (browser dashboard)
	if cookie, err := r.Cookie(CookieName); err == nil && cookie.Value != "" {
		return cookie.Value
	}
	// Try Authorization header (API clients)
	if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
		return strings.TrimPrefix(authHeader, "Bearer ")
	}
	// Try query param (SSE EventSource)
	return r.URL.Query().Get("token")
}
