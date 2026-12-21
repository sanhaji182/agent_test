package api

import (
	"encoding/json"
	"net/http"

	"github.com/go-go-golems/gotest-agent/internal/audit"
	"github.com/go-go-golems/gotest-agent/internal/auth"
)

func (s *Server) requireAdminIfMultiUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg == nil || !s.cfg.MultiUser {
			next.ServeHTTP(w, r)
			return
		}
		claims := auth.GetClaims(r.Context())
		if claims == nil || auth.Role(claims.Role) != auth.RoleAdmin {
			writeJSONError(w, http.StatusForbidden, "admin role required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) apiKeyAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authEnabled := (s.cfg != nil && (s.cfg.HasAuthCredentials() || s.cfg.MultiUser)) ||
			(s.userStore != nil && s.userStore.Count() > 0)
		if !authEnabled {
			next.ServeHTTP(w, r)
			return
		}
		// Try JWT token via cookie (dashboard), header, or query param (SSE)
		if token := auth.GetTokenFromRequest(r); token != "" {
			if claims, err := s.jwtAuth.ValidateToken(token); err == nil {
				if s.userStore != nil && claims.UserID != "" && claims.UserID != "api-key" && claims.UserID != "dashboard" {
					u, exists := s.userStore.Get(claims.UserID)
					if !exists || !u.IsActive {
						writeJSONError(w, http.StatusUnauthorized, "unauthorized")
						return
					}
					clTV := claims.TokenVersion
					if clTV <= 0 {
						clTV = 1
					}
					uTV := u.TokenVersion
					if uTV <= 0 {
						uTV = 1
					}
					if clTV != uTV {
						writeJSONError(w, http.StatusUnauthorized, "unauthorized")
						return
					}
					claims.Role = string(u.Role)
					claims.Email = u.Email
					claims.MustChangePassword = u.MustChangePassword
				}
				ctx := auth.WithClaims(r.Context(), claims)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
		}
		// Fallback: X-Api-Key header for API clients
		key := r.Header.Get("X-Api-Key")
		if s.cfg != nil && auth.ConstantTimeEqual(key, s.cfg.APIKey) {
			ctx := auth.WithClaims(r.Context(), &auth.Claims{UserID: "api-key", Email: "api-key", Role: string(auth.RoleAdmin)})
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		if key != "" && s.keyStore != nil {
			if entry, ok := s.keyStore.ValidateFull(key); ok {
				if entry.OwnerUserID != "" && s.userStore != nil {
					u, exists := s.userStore.Get(entry.OwnerUserID)
					if !exists || !u.IsActive {
						writeJSONError(w, http.StatusUnauthorized, "unauthorized")
						return
					}
					ctx := auth.WithClaims(r.Context(), &auth.Claims{
						UserID:             u.ID,
						Email:              u.Email,
						Role:               string(u.Role),
						MustChangePassword: u.MustChangePassword,
					})
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
				ctx := auth.WithClaims(r.Context(), &auth.Claims{UserID: entry.ID, Email: entry.Label, Role: string(entry.Role)})
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
		}
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
	})
}

// handleLogin authenticates with API key and returns a JWT cookie for dashboard use.
// This endpoint is outside the normal apiKeyAuth middleware so the browser can
// exchange its API key for a cookie-capable session.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		APIKey   string `json:"api_key"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid body")
		return
	}

	userID := "dashboard"
	email := "dashboard"
	role := string(auth.RoleAdmin)
	label := "default"
	tokenVersion := 1
	mustChangePassword := false

	switch {
	// Priority 1: email+password (user dashboard)
	case req.Email != "" && req.Password != "":
		user, err := s.userStore.Authenticate(req.Email, req.Password)
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "invalid email or password")
			return
		}
		userID = user.ID
		email = user.Email
		role = string(user.Role)
		label = user.Name
		tokenVersion = user.TokenVersion
		mustChangePassword = user.MustChangePassword
	// Priority 2: API key (key store atau global API_KEY)
	case req.APIKey != "":
		if entry, ok := s.keyStore.ValidateFull(req.APIKey); ok {
			if entry.OwnerUserID != "" && s.userStore != nil {
				u, exists := s.userStore.Get(entry.OwnerUserID)
				if !exists || !u.IsActive {
					writeJSONError(w, http.StatusUnauthorized, "invalid api key")
					return
				}
				userID = u.ID
				email = u.Email
				role = string(u.Role)
				label = u.Name
				tokenVersion = u.TokenVersion
				mustChangePassword = u.MustChangePassword
			} else {
				userID = entry.ID
				email = entry.Label
				role = string(entry.Role)
				label = entry.Label
			}
		} else if s.cfg != nil && auth.ConstantTimeEqual(req.APIKey, s.cfg.APIKey) {
			// fallback ke global API key (admin) — backward compatibility
		} else {
			writeJSONError(w, http.StatusUnauthorized, "invalid api key")
			return
		}
	default:
		writeJSONError(w, http.StatusBadRequest, "provide email+password or api_key")
		return
	}

	token, err := s.jwtAuth.GenerateTokenWithMeta(userID, email, role, tokenVersion, mustChangePassword)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "token generation failed")
		return
	}
	auth.SetTokenCookieForRequest(w, r, token)
	s.recordAudit(r, audit.ActionLogin, audit.ResourceSettings, "auth", label+" login")
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "role": role})
}

// handleLogout clears the JWT cookie session.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	auth.ClearTokenCookieForRequest(w, r)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
