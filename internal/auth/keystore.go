package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// APIKeyEntry represents a single API key with its associated role and metadata.
type APIKeyEntry struct {
	ID          string    `json:"id"`
	Key         string    `json:"key"`    // plain key (only returned on creation)
	KeyHash     string    `json:"-"`      // SHA-256 hash for storage
	Label       string    `json:"label"`  // human-readable name (e.g., "John's Key", "CI Pipeline")
	Role        Role      `json:"role"`   // admin, member, reviewer, viewer, api_client
	Active      bool      `json:"active"` // can be disabled without deleting
	CreatedAt   time.Time `json:"created_at"`
	CreatedBy   string    `json:"created_by,omitempty"`
	OwnerUserID string    `json:"owner_user_id,omitempty"`
}

// KeyStore manages multiple API keys with role assignments.
type KeyStore struct {
	mu     sync.RWMutex
	keys   map[string]*APIKeyEntry // keyed by key hash
	byID   map[string]*APIKeyEntry // keyed by entry ID
	dbPool *pgxpool.Pool           // optional PostgreSQL persistence
}

// NewKeyStore creates a new in-memory key store.
func NewKeyStore() *KeyStore {
	return &KeyStore{
		keys: make(map[string]*APIKeyEntry),
		byID: make(map[string]*APIKeyEntry),
	}
}

// EnableDB mengaktifkan persistence PostgreSQL dan memuat key yang tersimpan,
// supaya API key tidak hilang saat backend restart.
func (ks *KeyStore) EnableDB(pool *pgxpool.Pool) {
	ks.dbPool = pool
	if err := ks.loadDB(); err != nil {
		slog.Warn("keystore: gagal memuat API key dari DB", "error", err)
	}
}

// Validate checks whether an API key is valid and returns the associated role, label, and ID.
func (ks *KeyStore) Validate(key string) (Role, string, string, bool) {
	entry, ok := ks.ValidateFull(key)
	if !ok {
		return "", "", "", false
	}
	return entry.Role, entry.Label, entry.ID, true
}

// ValidateFull checks whether an API key is valid and returns a copy of the full entry (without KeyHash/plain Key).
func (ks *KeyStore) ValidateFull(key string) (*APIKeyEntry, bool) {
	hash := hashKey(key)

	ks.mu.RLock()
	defer ks.mu.RUnlock()

	entry, ok := ks.keys[hash]
	if !ok || !entry.Active {
		return nil, false
	}
	cp := *entry
	cp.Key = ""
	return &cp, true
}

// Create generates a new API key with the given label and role.
// Returns the full entry including the plain key (only time it's visible).
func (ks *KeyStore) Create(label string, role Role, createdBy string) (*APIKeyEntry, error) {
	return ks.CreateForUser(label, role, createdBy, "")
}

// CreateForUser generates a new API key optionally bound to an ownerUserID.
func (ks *KeyStore) CreateForUser(label string, role Role, createdBy, ownerUserID string) (*APIKeyEntry, error) {
	if label == "" {
		return nil, fmt.Errorf("label is required")
	}
	if !ValidRoles[role] {
		return nil, fmt.Errorf("invalid role: %s", role)
	}

	plain, _, err := GenerateAPIKey()
	if err != nil {
		return nil, fmt.Errorf("generate key: %w", err)
	}
	hash := hashKey(plain)

	entry := &APIKeyEntry{
		ID:          uuid.New().String(),
		Key:         plain,
		KeyHash:     hash,
		Label:       label,
		Role:        role,
		Active:      true,
		CreatedAt:   time.Now(),
		CreatedBy:   createdBy,
		OwnerUserID: strings.TrimSpace(ownerUserID),
	}

	ks.mu.Lock()
	ks.keys[hash] = entry
	ks.byID[entry.ID] = entry
	ks.mu.Unlock()

	if ks.dbPool != nil {
		if err := ks.persistDB(entry); err != nil {
			ks.mu.Lock()
			delete(ks.keys, hash)
			delete(ks.byID, entry.ID)
			ks.mu.Unlock()
			return nil, fmt.Errorf("persist api key: %w", err)
		}
	}

	return entry, nil
}

// ListByOwner returns all API keys belonging to ownerUserID (without plain keys).
func (ks *KeyStore) ListByOwner(ownerUserID string) []APIKeyEntry {
	ownerUserID = strings.TrimSpace(ownerUserID)
	ks.mu.RLock()
	defer ks.mu.RUnlock()
	var result []APIKeyEntry
	for _, entry := range ks.byID {
		if ownerUserID == "" || entry.OwnerUserID != ownerUserID {
			continue
		}
		cp := *entry
		cp.Key = ""
		result = append(result, cp)
	}
	return result
}

// List returns all API key entries (without plain keys).
func (ks *KeyStore) List() []APIKeyEntry {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	result := make([]APIKeyEntry, 0, len(ks.byID))
	for _, entry := range ks.byID {
		// Don't expose the plain key
		safe := *entry
		safe.Key = ""
		result = append(result, safe)
	}
	return result
}

// Get returns a specific entry by ID (without plain key).
func (ks *KeyStore) Get(id string) (*APIKeyEntry, bool) {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	entry, ok := ks.byID[id]
	if !ok {
		return nil, false
	}
	safe := *entry
	safe.Key = ""
	return &safe, true
}

// Revoke disables (or enables) a key by ID.
func (ks *KeyStore) Revoke(id string, active bool) bool {
	ks.mu.Lock()
	entry, ok := ks.byID[id]
	if !ok {
		ks.mu.Unlock()
		return false
	}
	entry.Active = active
	ks.mu.Unlock()

	if ks.dbPool != nil {
		if err := ks.setActiveDB(id, active); err != nil {
			slog.Warn("keystore: gagal persist revoke", "error", err)
		}
	}
	return true
}

// Delete removes a key permanently.
func (ks *KeyStore) Delete(id string) bool {
	ks.mu.Lock()
	entry, ok := ks.byID[id]
	if !ok {
		ks.mu.Unlock()
		return false
	}
	delete(ks.keys, entry.KeyHash)
	delete(ks.byID, id)
	ks.mu.Unlock()

	if ks.dbPool != nil {
		if err := ks.deleteDB(id); err != nil {
			slog.Warn("keystore: gagal persist delete", "error", err)
		}
	}
	return true
}

// Count returns the number of active keys.
func (ks *KeyStore) Count() int {
	ks.mu.RLock()
	defer ks.mu.RUnlock()
	return len(ks.byID)
}

// SeedDefaultKey creates a default admin key if no keys exist.
// This ensures backward compatibility — the first startup creates an admin key.
func (ks *KeyStore) SeedDefaultKey() *APIKeyEntry {
	if ks.Count() > 0 {
		return nil
	}
	entry, err := ks.Create("Default Admin Key", RoleAdmin, "system")
	if err != nil {
		return nil
	}
	return entry
}

func hashKey(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}

// ─── PostgreSQL persistence ─────────────────────────────────────────────

func (ks *KeyStore) persistDB(e *APIKeyEntry) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var owner *string
	if strings.TrimSpace(e.OwnerUserID) != "" {
		v := strings.TrimSpace(e.OwnerUserID)
		owner = &v
	}
	_, err := ks.dbPool.Exec(ctx, `
		INSERT INTO api_keys (id, key_hash, name, role, active, created_by, owner_user_id, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			role = EXCLUDED.role,
			active = EXCLUDED.active,
			created_by = EXCLUDED.created_by,
			owner_user_id = EXCLUDED.owner_user_id`,
		e.ID, e.KeyHash, e.Label, string(e.Role), e.Active, e.CreatedBy, owner, e.CreatedAt)
	return err
}

func (ks *KeyStore) setActiveDB(id string, active bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := ks.dbPool.Exec(ctx, `UPDATE api_keys SET active = $2 WHERE id = $1`, id, active)
	return err
}

func (ks *KeyStore) deleteDB(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := ks.dbPool.Exec(ctx, `DELETE FROM api_keys WHERE id = $1`, id)
	return err
}

func (ks *KeyStore) loadDB() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rows, err := ks.dbPool.Query(ctx, `
		SELECT id::text, key_hash, COALESCE(name,''), role, active, COALESCE(created_by,''), COALESCE(owner_user_id,''), created_at
		FROM api_keys`)
	if err != nil {
		return err
	}
	defer rows.Close()
	ks.mu.Lock()
	defer ks.mu.Unlock()
	for rows.Next() {
		var e APIKeyEntry
		var role string
		if err := rows.Scan(&e.ID, &e.KeyHash, &e.Label, &role, &e.Active, &e.CreatedBy, &e.OwnerUserID, &e.CreatedAt); err != nil {
			return err
		}
		e.Role = Role(role)
		ks.keys[e.KeyHash] = &e
		ks.byID[e.ID] = &e
	}
	return rows.Err()
}
