package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// User merepresentasikan satu user dashboard (login email+password).
type User struct {
	ID                 string    `json:"id"`
	Email              string    `json:"email"`
	PasswordHash       string    `json:"-"` // tidak pernah di-expose ke JSON
	Name               string    `json:"name"`
	Role               Role      `json:"role"`
	IsActive           bool      `json:"is_active"`
	MustChangePassword bool      `json:"must_change_password"`
	TokenVersion       int       `json:"token_version"`
	CreatedAt          time.Time `json:"created_at"`
}

// UserStore mengelola user dashboard dengan persistence PostgreSQL.
type UserStore struct {
	mu      sync.RWMutex
	users   map[string]*User // keyed by ID
	byEmail map[string]*User // keyed by lowercase email
	dbPool  *pgxpool.Pool
}

// NewUserStore membuat store user in-memory kosong.
func NewUserStore() *UserStore {
	return &UserStore{
		users:   make(map[string]*User),
		byEmail: make(map[string]*User),
	}
}

// EnableDB mengaktifkan persistence PostgreSQL dan memuat user yang tersimpan.
func (s *UserStore) EnableDB(pool *pgxpool.Pool) {
	s.dbPool = pool
	if err := s.loadDB(); err != nil {
		slog.Warn("userstore: gagal memuat user dari DB", "error", err)
	}
}

// Create membuat user baru dengan password ter-hash bcrypt.
func (s *UserStore) Create(email, password, name string, role Role) (*User, error) {
	return s.CreateWithOptions(email, password, name, role, false)
}

// CreateWithOptions membuat user baru dengan opsi mustChangePassword.
func (s *UserStore) CreateWithOptions(email, password, name string, role Role, mustChangePassword bool) (*User, error) {
	email = normalizeEmail(email)
	if email == "" {
		return nil, errors.New("email is required")
	}
	if len(password) < 6 {
		return nil, errors.New("password must be at least 6 characters")
	}
	if !ValidRoles[role] {
		return nil, errors.New("invalid role: " + string(role))
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	user := &User{
		ID:                 uuid.New().String(),
		Email:              email,
		PasswordHash:       string(hash),
		Name:               name,
		Role:               role,
		IsActive:           true,
		MustChangePassword: mustChangePassword,
		TokenVersion:       1,
		CreatedAt:          time.Now(),
	}

	s.mu.Lock()
	if _, exists := s.byEmail[email]; exists {
		s.mu.Unlock()
		return nil, errors.New("email already registered")
	}
	s.users[user.ID] = user
	s.byEmail[email] = user
	s.mu.Unlock()

	if s.dbPool != nil {
		if err := s.persistDB(user); err != nil {
			s.mu.Lock()
			delete(s.users, user.ID)
			delete(s.byEmail, email)
			s.mu.Unlock()
			return nil, fmt.Errorf("persist user: %w", err)
		}
	}
	cp := *user
	return &cp, nil
}

// Authenticate memverifikasi email+password. Return user jika valid & aktif.
func (s *UserStore) Authenticate(email, password string) (*User, error) {
	email = normalizeEmail(email)
	s.mu.RLock()
	user, ok := s.byEmail[email]
	s.mu.RUnlock()
	if !ok || !user.IsActive {
		// Lakukan verifikasi bcrypt dummy agar timing miss/inactive mendekati verify normal.
		_ = bcrypt.CompareHashAndPassword(getDummyBcryptHash(), []byte(password))
		return nil, errors.New("invalid email or password")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errors.New("invalid email or password")
	}
	return user, nil
}

// List mengembalikan semua user (password hash tidak ikut, via json:"-").
func (s *UserStore) List() []User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]User, 0, len(s.users))
	for _, u := range s.users {
		result = append(result, *u)
	}
	return result
}

// Get mengembalikan user by ID.
func (s *UserStore) Get(id string) (*User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[id]
	if !ok {
		return nil, false
	}
	cp := *u
	return &cp, true
}

// GetByEmail mengembalikan user berdasarkan email (case-insensitive).
func (s *UserStore) GetByEmail(email string) (*User, bool) {
	email = normalizeEmail(email)
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.byEmail[email]
	if !ok {
		return nil, false
	}
	cp := *u
	return &cp, true
}

// Update memperbarui name/role/active. newPassword kosong = password tidak diubah.
func (s *UserStore) Update(id, name string, role Role, isActive bool, newPassword string) (*User, error) {
	s.mu.Lock()
	user, ok := s.users[id]
	if !ok {
		s.mu.Unlock()
		return nil, errors.New("user not found")
	}
	bumpToken := false
	if name != "" {
		user.Name = name
	}
	if ValidRoles[role] && role != user.Role {
		user.Role = role
		bumpToken = true
	}
	if user.IsActive != isActive {
		user.IsActive = isActive
		bumpToken = true
	}
	if newPassword != "" {
		if len(newPassword) < 6 {
			s.mu.Unlock()
			return nil, errors.New("password must be at least 6 characters")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
		if err != nil {
			s.mu.Unlock()
			return nil, err
		}
		user.PasswordHash = string(hash)
		bumpToken = true
	}
	if user.TokenVersion <= 0 {
		user.TokenVersion = 1
	}
	if bumpToken {
		user.TokenVersion++
	}
	s.mu.Unlock()

	if s.dbPool != nil {
		if err := s.persistDB(user); err != nil {
			slog.Warn("userstore: gagal persist update", "error", err)
		}
	}
	cp := *user
	return &cp, nil
}

// ChangePassword memverifikasi password lama, mengganti password baru (>= 8 char),
// menghapus flag must_change_password, dan menaikkan token_version agar sesi lama dicabut.
func (s *UserStore) ChangePassword(id, currentPassword, newPassword string) (*User, error) {
	if len(newPassword) < 8 {
		return nil, errors.New("new password must be at least 8 characters")
	}
	s.mu.Lock()
	user, ok := s.users[id]
	if !ok {
		s.mu.Unlock()
		return nil, errors.New("user not found")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(currentPassword)); err != nil {
		s.mu.Unlock()
		return nil, errors.New("current password is incorrect")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	prevHash, prevMCP, prevTV := user.PasswordHash, user.MustChangePassword, user.TokenVersion
	user.PasswordHash = string(hash)
	user.MustChangePassword = false
	if user.TokenVersion <= 0 {
		user.TokenVersion = 1
	}
	user.TokenVersion++
	cp := *user
	s.mu.Unlock()

	if s.dbPool != nil {
		if err := s.persistDB(&cp); err != nil {
			s.mu.Lock()
			if cur, exists := s.users[id]; exists {
				cur.PasswordHash = prevHash
				cur.MustChangePassword = prevMCP
				cur.TokenVersion = prevTV
			}
			s.mu.Unlock()
			return nil, fmt.Errorf("persist password change: %w", err)
		}
	}
	return &cp, nil
}

// AdminResetPassword menyetel password sementara oleh admin dan menaikkan token_version.
func (s *UserStore) AdminResetPassword(id, newPassword string, forceChange bool) (*User, error) {
	if len(newPassword) < 8 {
		return nil, errors.New("new password must be at least 8 characters")
	}
	s.mu.Lock()
	user, ok := s.users[id]
	if !ok {
		s.mu.Unlock()
		return nil, errors.New("user not found")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	prevHash, prevMCP, prevTV := user.PasswordHash, user.MustChangePassword, user.TokenVersion
	user.PasswordHash = string(hash)
	user.MustChangePassword = forceChange
	if user.TokenVersion <= 0 {
		user.TokenVersion = 1
	}
	user.TokenVersion++
	cp := *user
	s.mu.Unlock()

	if s.dbPool != nil {
		if err := s.persistDB(&cp); err != nil {
			s.mu.Lock()
			if cur, exists := s.users[id]; exists {
				cur.PasswordHash = prevHash
				cur.MustChangePassword = prevMCP
				cur.TokenVersion = prevTV
			}
			s.mu.Unlock()
			return nil, fmt.Errorf("persist password reset: %w", err)
		}
	}
	return &cp, nil
}

// Delete menghapus user.
func (s *UserStore) Delete(id string) bool {
	return s.DeleteWithError(id) == nil
}

// DeleteWithError menghapus user dan mengembalikan error jika user tidak ditemukan atau DB gagal.
func (s *UserStore) DeleteWithError(id string) error {
	s.mu.Lock()
	user, ok := s.users[id]
	if !ok {
		s.mu.Unlock()
		return errors.New("user not found")
	}
	delete(s.users, id)
	delete(s.byEmail, user.Email)
	s.mu.Unlock()

	if s.dbPool != nil {
		if err := s.deleteDB(id); err != nil {
			s.mu.Lock()
			s.users[id] = user
			s.byEmail[user.Email] = user
			s.mu.Unlock()
			return fmt.Errorf("delete user: %w", err)
		}
	}
	return nil
}

// Count mengembalikan jumlah user.
func (s *UserStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.users)
}

// SeedDefaultAdmin membuat admin default jika belum ada user sama sekali dan password eksplisit diberikan (>= 8 karakter).
func (s *UserStore) SeedDefaultAdmin(email, password, name string) *User {
	if s.Count() > 0 {
		return nil
	}
	if strings.TrimSpace(password) == "" {
		return nil
	}
	if len(password) < 8 {
		slog.Warn("userstore: menolak seed admin karena password kurang dari 8 karakter")
		return nil
	}
	if strings.TrimSpace(email) == "" {
		email = "admin@gotest.local"
	}
	if name == "" {
		name = "Administrator"
	}
	user, err := s.Create(email, password, name, RoleAdmin)
	if err != nil {
		slog.Warn("userstore: gagal seed admin default", "error", err)
		return nil
	}
	slog.Info("userstore: admin default dibuat (first-run)", "email", user.Email)
	return user
}

// SeedDefaultAdminHash membuat admin default langsung dari bcrypt hash pre-computed (tanpa menyimpan plaintext password di env).
func (s *UserStore) SeedDefaultAdminHash(email, passwordHash, name string) *User {
	if s.Count() > 0 {
		return nil
	}
	passwordHash = strings.TrimSpace(passwordHash)
	if passwordHash == "" {
		return nil
	}
	if _, err := bcrypt.Cost([]byte(passwordHash)); err != nil {
		slog.Warn("userstore: bcrypt hash admin tidak valid", "error", err)
		return nil
	}
	email = normalizeEmail(email)
	if email == "" {
		email = "admin@gotest.local"
	}
	if strings.TrimSpace(name) == "" {
		name = "Administrator"
	}
	user := &User{
		ID:                 uuid.New().String(),
		Email:              email,
		PasswordHash:       passwordHash,
		Name:               name,
		Role:               RoleAdmin,
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
		CreatedAt:          time.Now(),
	}

	s.mu.Lock()
	if len(s.users) > 0 {
		s.mu.Unlock()
		return nil
	}
	s.users[user.ID] = user
	s.byEmail[user.Email] = user
	s.mu.Unlock()

	if s.dbPool != nil {
		if err := s.persistDB(user); err != nil {
			slog.Warn("userstore: gagal persist admin hash", "error", err)
		}
	}
	slog.Info("userstore: admin default dibuat dari bcrypt hash", "email", user.Email)
	return user
}

var (
	dummyHashOnce sync.Once
	dummyHashVal  []byte
)

func getDummyBcryptHash() []byte {
	dummyHashOnce.Do(func() {
		h, err := bcrypt.GenerateFromPassword([]byte("gotest-timing-pad-do-not-use"), bcrypt.DefaultCost)
		if err == nil {
			dummyHashVal = h
		} else {
			dummyHashVal = []byte("$2a$10$abcdefghijklmnopqrstuvABCDEFGHIJKLMNOPQRSTUVWXYZ01234")
		}
	})
	return dummyHashVal
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ─── PostgreSQL persistence ─────────────────────────────────────────────

func (s *UserStore) persistDB(u *User) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	tv := u.TokenVersion
	if tv <= 0 {
		tv = 1
	}
	_, err := s.dbPool.Exec(ctx, `
		INSERT INTO users (id, email, password_hash, name, role, is_active, must_change_password, token_version, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			email = EXCLUDED.email,
			password_hash = EXCLUDED.password_hash,
			name = EXCLUDED.name,
			role = EXCLUDED.role,
			is_active = EXCLUDED.is_active,
			must_change_password = EXCLUDED.must_change_password,
			token_version = EXCLUDED.token_version`,
		u.ID, u.Email, u.PasswordHash, u.Name, string(u.Role), u.IsActive, u.MustChangePassword, tv, u.CreatedAt)
	return err
}

func (s *UserStore) deleteDB(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := s.dbPool.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	return err
}

func (s *UserStore) loadDB() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rows, err := s.dbPool.Query(ctx, `
		SELECT id, email, password_hash, name, role, is_active, must_change_password, token_version, created_at FROM users`)
	if err != nil {
		return err
	}
	defer rows.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	for rows.Next() {
		var u User
		var role string
		if err := rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &role, &u.IsActive, &u.MustChangePassword, &u.TokenVersion, &u.CreatedAt); err != nil {
			return err
		}
		if u.TokenVersion <= 0 {
			u.TokenVersion = 1
		}
		u.Role = Role(role)
		s.users[u.ID] = &u
		s.byEmail[u.Email] = &u
	}
	return rows.Err()
}
