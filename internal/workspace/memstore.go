package workspace

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// MemStore mengimplementasikan workspace.Store di memori (untuk unit/integration test tanpa PostgreSQL).
type MemStore struct {
	mu           sync.RWMutex
	projects     map[string]*ProjectRecord
	members      map[string]map[string]*MemberRecord // projectID -> userID -> record
	blockedHosts map[string]*BlockedHostRecord
}

// NewMemStore membuat MemStore kosong.
func NewMemStore() *MemStore {
	return &MemStore{
		projects:     make(map[string]*ProjectRecord),
		members:      make(map[string]map[string]*MemberRecord),
		blockedHosts: make(map[string]*BlockedHostRecord),
	}
}

func (m *MemStore) CreateProject(_ context.Context, name, slug, ownerUserID string) (*ProjectRecord, error) {
	name = strings.TrimSpace(name)
	ownerUserID = strings.TrimSpace(ownerUserID)
	if name == "" || ownerUserID == "" {
		return nil, fmt.Errorf("%w: project name and ownerUserID are required", ErrValidation)
	}
	if strings.TrimSpace(slug) == "" {
		slug = SanitizeSlug(name)
	} else {
		slug = SanitizeSlug(slug)
	}

	now := time.Now()
	id := uuid.New().String()
	rec := &ProjectRecord{
		ID:          id,
		Slug:        slug,
		Name:        name,
		OwnerUserID: ownerUserID,
		DirRel:      id,
		MyRole:      RoleOwner,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.projects[id] = rec
	m.members[id] = map[string]*MemberRecord{
		ownerUserID: {
			ProjectID: id,
			UserID:    ownerUserID,
			Role:      RoleOwner,
			AddedBy:   ownerUserID,
			CreatedAt: now,
		},
	}
	cp := *rec
	return &cp, nil
}

func (m *MemStore) GetProject(_ context.Context, projectID string) (*ProjectRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, ok := m.projects[strings.TrimSpace(projectID)]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *rec
	return &cp, nil
}

func (m *MemStore) UpdateProjectName(_ context.Context, projectID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%w: name cannot be empty", ErrValidation)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.projects[strings.TrimSpace(projectID)]
	if !ok {
		return ErrNotFound
	}
	rec.Name = name
	rec.UpdatedAt = time.Now()
	return nil
}

func (m *MemStore) ListProjectsForUser(_ context.Context, userID string) ([]ProjectRecord, error) {
	userID = strings.TrimSpace(userID)
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []ProjectRecord
	for pid, rec := range m.projects {
		if mems, ok := m.members[pid]; ok {
			if mem, ok := mems[userID]; ok {
				cp := *rec
				cp.MyRole = mem.Role
				out = append(out, cp)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name == out[j].Name {
			return out[i].ID < out[j].ID
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (m *MemStore) ListOwnedProjects(_ context.Context, userID string) ([]ProjectRecord, error) {
	userID = strings.TrimSpace(userID)
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []ProjectRecord
	for _, rec := range m.projects {
		if rec.OwnerUserID == userID {
			cp := *rec
			cp.MyRole = RoleOwner
			out = append(out, cp)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (m *MemStore) DeleteProject(_ context.Context, projectID string) error {
	projectID = strings.TrimSpace(projectID)
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.projects[projectID]; !ok {
		return ErrNotFound
	}
	delete(m.projects, projectID)
	delete(m.members, projectID)
	return nil
}

func (m *MemStore) GetMemberRole(_ context.Context, projectID, userID string) (string, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	mems, ok := m.members[strings.TrimSpace(projectID)]
	if !ok {
		return "", false, nil
	}
	mem, ok := mems[strings.TrimSpace(userID)]
	if !ok {
		return "", false, nil
	}
	return mem.Role, true, nil
}

func (m *MemStore) ListMembers(_ context.Context, projectID string) ([]MemberRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, ok := m.projects[strings.TrimSpace(projectID)]; !ok {
		return nil, ErrNotFound
	}
	mems := m.members[strings.TrimSpace(projectID)]
	out := make([]MemberRecord, 0, len(mems))
	for _, mem := range mems {
		out = append(out, *mem)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UserID < out[j].UserID
	})
	return out, nil
}

func (m *MemStore) UpsertMember(_ context.Context, projectID, userID, role, addedBy string) error {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)
	role = strings.ToLower(strings.TrimSpace(role))
	if !ValidProjectRole(role) || role == RoleOwner {
		return fmt.Errorf("%w: member role must be editor or viewer", ErrValidation)
	}
	if userID == "" {
		return fmt.Errorf("%w: userID is required", ErrValidation)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.projects[projectID]
	if !ok {
		return ErrNotFound
	}
	if rec.OwnerUserID == userID {
		return fmt.Errorf("%w: cannot demote project owner via upsert; use transfer ownership", ErrValidation)
	}
	if m.members[projectID] == nil {
		m.members[projectID] = make(map[string]*MemberRecord)
	}
	if existing, exists := m.members[projectID][userID]; exists {
		existing.Role = role
		return nil
	}
	m.members[projectID][userID] = &MemberRecord{
		ProjectID: projectID,
		UserID:    userID,
		Role:      role,
		AddedBy:   addedBy,
		CreatedAt: time.Now(),
	}
	return nil
}

func (m *MemStore) RemoveMember(_ context.Context, projectID, userID string) error {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.projects[projectID]
	if !ok {
		return ErrNotFound
	}
	if rec.OwnerUserID == userID {
		return fmt.Errorf("%w: cannot remove project owner", ErrForbidden)
	}
	mems := m.members[projectID]
	if _, exists := mems[userID]; !exists {
		return ErrNotFound
	}
	delete(mems, userID)
	return nil
}

func (m *MemStore) TransferOwnership(_ context.Context, projectID, newOwnerUserID string) error {
	projectID = strings.TrimSpace(projectID)
	newOwnerUserID = strings.TrimSpace(newOwnerUserID)
	if newOwnerUserID == "" {
		return fmt.Errorf("%w: newOwnerUserID is required", ErrValidation)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.projects[projectID]
	if !ok {
		return ErrNotFound
	}
	oldOwner := rec.OwnerUserID
	if oldOwner == newOwnerUserID {
		return nil
	}
	if m.members[projectID] == nil {
		m.members[projectID] = make(map[string]*MemberRecord)
	}
	if oldMem, exists := m.members[projectID][oldOwner]; exists {
		oldMem.Role = RoleEditor
	}
	if newMem, exists := m.members[projectID][newOwnerUserID]; exists {
		newMem.Role = RoleOwner
	} else {
		m.members[projectID][newOwnerUserID] = &MemberRecord{
			ProjectID: projectID,
			UserID:    newOwnerUserID,
			Role:      RoleOwner,
			AddedBy:   oldOwner,
			CreatedAt: time.Now(),
		}
	}
	rec.OwnerUserID = newOwnerUserID
	rec.UpdatedAt = time.Now()
	return nil
}

func (m *MemStore) TransferAllOwnedProjects(_ context.Context, fromUserID, toUserID string) (int, error) {
	fromUserID = strings.TrimSpace(fromUserID)
	toUserID = strings.TrimSpace(toUserID)
	if fromUserID == "" || toUserID == "" || fromUserID == toUserID {
		return 0, fmt.Errorf("%w: valid distinct source and target users required", ErrValidation)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for pid, rec := range m.projects {
		if rec.OwnerUserID != fromUserID {
			continue
		}
		if m.members[pid] != nil {
			delete(m.members[pid], fromUserID)
			if newMem, exists := m.members[pid][toUserID]; exists {
				newMem.Role = RoleOwner
			} else {
				m.members[pid][toUserID] = &MemberRecord{
					ProjectID: pid,
					UserID:    toUserID,
					Role:      RoleOwner,
					AddedBy:   toUserID,
					CreatedAt: time.Now(),
				}
			}
		}
		rec.OwnerUserID = toUserID
		rec.UpdatedAt = time.Now()
		count++
	}
	// Remove leftover memberships from deleted user in other projects.
	for _, mems := range m.members {
		delete(mems, fromUserID)
	}
	return count, nil
}

func (m *MemStore) DeleteUserProjectsCascade(_ context.Context, userID string) ([]ProjectRecord, error) {
	userID = strings.TrimSpace(userID)
	m.mu.Lock()
	defer m.mu.Unlock()
	var deleted []ProjectRecord
	for pid, rec := range m.projects {
		if rec.OwnerUserID == userID {
			deleted = append(deleted, *rec)
			delete(m.projects, pid)
			delete(m.members, pid)
		} else if mems, ok := m.members[pid]; ok {
			delete(mems, userID)
		}
	}
	return deleted, nil
}

func (m *MemStore) ListBlockedHosts(_ context.Context) ([]BlockedHostRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]BlockedHostRecord, 0, len(m.blockedHosts))
	for _, rec := range m.blockedHosts {
		out = append(out, *rec)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Pattern < out[j].Pattern
	})
	return out, nil
}

func (m *MemStore) AddBlockedHost(_ context.Context, pattern, reason, createdBy string) (*BlockedHostRecord, error) {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	if pattern == "" {
		return nil, fmt.Errorf("%w: pattern is required", ErrValidation)
	}
	rec := &BlockedHostRecord{
		Pattern:   pattern,
		Reason:    strings.TrimSpace(reason),
		CreatedBy: strings.TrimSpace(createdBy),
		CreatedAt: time.Now(),
	}
	m.mu.Lock()
	m.blockedHosts[pattern] = rec
	m.mu.Unlock()
	cp := *rec
	return &cp, nil
}

func (m *MemStore) RemoveBlockedHost(_ context.Context, pattern string) error {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.blockedHosts[pattern]; !ok {
		return ErrNotFound
	}
	delete(m.blockedHosts, pattern)
	return nil
}
