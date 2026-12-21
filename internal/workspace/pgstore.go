package workspace

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore mengimplementasikan workspace.Store menggunakan PostgreSQL pgxpool.
type PGStore struct {
	pool *pgxpool.Pool
}

// NewPGStore membuat PGStore baru terhubung ke pool PostgreSQL.
func NewPGStore(pool *pgxpool.Pool) *PGStore {
	return &PGStore{pool: pool}
}

func (s *PGStore) CreateProject(ctx context.Context, name, slug, ownerUserID string) (*ProjectRecord, error) {
	name = strings.TrimSpace(name)
	ownerUserID = strings.TrimSpace(ownerUserID)
	if name == "" || ownerUserID == "" {
		return nil, fmt.Errorf("%w: project name and ownerUserID are required", ErrValidation)
	}
	slug = SanitizeSlug(slug)
	if strings.TrimSpace(slug) == "" {
		slug = SanitizeSlug(name)
	}
	id := uuid.New().String()
	now := time.Now()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO lite_projects (id, slug, name, owner_user_id, dir_rel, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		id, slug, name, ownerUserID, id, now, now)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO lite_project_members (project_id, user_id, role, added_by, created_at)
		VALUES ($1,$2,$3,$4,$5)`,
		id, ownerUserID, RoleOwner, ownerUserID, now)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &ProjectRecord{
		ID:          id,
		Slug:        slug,
		Name:        name,
		OwnerUserID: ownerUserID,
		DirRel:      id,
		MyRole:      RoleOwner,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

func (s *PGStore) GetProject(ctx context.Context, projectID string) (*ProjectRecord, error) {
	var rec ProjectRecord
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, slug, name, owner_user_id, dir_rel, created_at, updated_at
		FROM lite_projects
		WHERE id::text = $1`, strings.TrimSpace(projectID)).
		Scan(&rec.ID, &rec.Slug, &rec.Name, &rec.OwnerUserID, &rec.DirRel, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &rec, nil
}

func (s *PGStore) UpdateProjectName(ctx context.Context, projectID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%w: name cannot be empty", ErrValidation)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE lite_projects SET name = $2, updated_at = NOW() WHERE id::text = $1`,
		strings.TrimSpace(projectID), name)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) ListProjectsForUser(ctx context.Context, userID string) ([]ProjectRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.id::text, p.slug, p.name, p.owner_user_id, p.dir_rel, m.role, p.created_at, p.updated_at
		FROM lite_projects p
		JOIN lite_project_members m ON m.project_id = p.id
		WHERE m.user_id = $1
		ORDER BY p.name ASC, p.id ASC`, strings.TrimSpace(userID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProjectRecord
	for rows.Next() {
		var rec ProjectRecord
		if err := rows.Scan(&rec.ID, &rec.Slug, &rec.Name, &rec.OwnerUserID, &rec.DirRel, &rec.MyRole, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *PGStore) ListOwnedProjects(ctx context.Context, userID string) ([]ProjectRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, slug, name, owner_user_id, dir_rel, created_at, updated_at
		FROM lite_projects
		WHERE owner_user_id = $1
		ORDER BY name ASC`, strings.TrimSpace(userID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProjectRecord
	for rows.Next() {
		var rec ProjectRecord
		if err := rows.Scan(&rec.ID, &rec.Slug, &rec.Name, &rec.OwnerUserID, &rec.DirRel, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
			return nil, err
		}
		rec.MyRole = RoleOwner
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *PGStore) DeleteProject(ctx context.Context, projectID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM lite_projects WHERE id::text = $1`, strings.TrimSpace(projectID))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) GetMemberRole(ctx context.Context, projectID, userID string) (string, bool, error) {
	var role string
	err := s.pool.QueryRow(ctx, `
		SELECT role FROM lite_project_members WHERE project_id::text = $1 AND user_id = $2`,
		strings.TrimSpace(projectID), strings.TrimSpace(userID)).Scan(&role)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, nil
		}
		return "", false, err
	}
	return role, true, nil
}

func (s *PGStore) ListMembers(ctx context.Context, projectID string) ([]MemberRecord, error) {
	if _, err := s.GetProject(ctx, projectID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT project_id::text, user_id, role, COALESCE(added_by,''), created_at
		FROM lite_project_members
		WHERE project_id::text = $1
		ORDER BY created_at ASC`, strings.TrimSpace(projectID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MemberRecord
	for rows.Next() {
		var mem MemberRecord
		if err := rows.Scan(&mem.ProjectID, &mem.UserID, &mem.Role, &mem.AddedBy, &mem.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, mem)
	}
	return out, rows.Err()
}

func (s *PGStore) UpsertMember(ctx context.Context, projectID, userID, role, addedBy string) error {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)
	role = strings.ToLower(strings.TrimSpace(role))
	if !ValidProjectRole(role) || role == RoleOwner {
		return fmt.Errorf("%w: member role must be editor or viewer", ErrValidation)
	}
	rec, err := s.GetProject(ctx, projectID)
	if err != nil {
		return err
	}
	if rec.OwnerUserID == userID {
		return fmt.Errorf("%w: cannot demote project owner via upsert; use transfer ownership", ErrValidation)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO lite_project_members (project_id, user_id, role, added_by, created_at)
		VALUES ($1,$2,$3,$4,NOW())
		ON CONFLICT (project_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		projectID, userID, role, addedBy)
	return err
}

func (s *PGStore) RemoveMember(ctx context.Context, projectID, userID string) error {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)
	rec, err := s.GetProject(ctx, projectID)
	if err != nil {
		return err
	}
	if rec.OwnerUserID == userID {
		return fmt.Errorf("%w: cannot remove project owner", ErrForbidden)
	}
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM lite_project_members WHERE project_id::text = $1 AND user_id = $2`,
		projectID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) TransferOwnership(ctx context.Context, projectID, newOwnerUserID string) error {
	projectID = strings.TrimSpace(projectID)
	newOwnerUserID = strings.TrimSpace(newOwnerUserID)
	if newOwnerUserID == "" {
		return fmt.Errorf("%w: newOwnerUserID is required", ErrValidation)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var oldOwner string
	err = tx.QueryRow(ctx, `SELECT owner_user_id FROM lite_projects WHERE id::text = $1 FOR UPDATE`, projectID).Scan(&oldOwner)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if oldOwner == newOwnerUserID {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE lite_projects SET owner_user_id = $2, updated_at = NOW() WHERE id::text = $1`, projectID, newOwnerUserID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE lite_project_members SET role = $3 WHERE project_id::text = $1 AND user_id = $2`, projectID, oldOwner, RoleEditor); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO lite_project_members (project_id, user_id, role, added_by, created_at)
		VALUES ($1,$2,$3,$4,NOW())
		ON CONFLICT (project_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		projectID, newOwnerUserID, RoleOwner, oldOwner); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PGStore) TransferAllOwnedProjects(ctx context.Context, fromUserID, toUserID string) (int, error) {
	fromUserID = strings.TrimSpace(fromUserID)
	toUserID = strings.TrimSpace(toUserID)
	if fromUserID == "" || toUserID == "" || fromUserID == toUserID {
		return 0, fmt.Errorf("%w: valid distinct source and target users required", ErrValidation)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `SELECT id::text FROM lite_projects WHERE owner_user_id = $1 FOR UPDATE`, fromUserID)
	if err != nil {
		return 0, err
	}
	var pids []string
	for rows.Next() {
		var pid string
		if err := rows.Scan(&pid); err != nil {
			rows.Close()
			return 0, err
		}
		pids = append(pids, pid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	for _, pid := range pids {
		if _, err := tx.Exec(ctx, `UPDATE lite_projects SET owner_user_id = $2, updated_at = NOW() WHERE id::text = $1`, pid, toUserID); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO lite_project_members (project_id, user_id, role, added_by, created_at)
			VALUES ($1,$2,$3,$4,NOW())
			ON CONFLICT (project_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
			pid, toUserID, RoleOwner, toUserID); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM lite_project_members WHERE user_id = $1`, fromUserID); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(pids), nil
}

func (s *PGStore) DeleteUserProjectsCascade(ctx context.Context, userID string) ([]ProjectRecord, error) {
	userID = strings.TrimSpace(userID)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		DELETE FROM lite_projects
		WHERE owner_user_id = $1
		RETURNING id::text, slug, name, owner_user_id, dir_rel, created_at, updated_at`, userID)
	if err != nil {
		return nil, err
	}
	var deleted []ProjectRecord
	for rows.Next() {
		var rec ProjectRecord
		if err := rows.Scan(&rec.ID, &rec.Slug, &rec.Name, &rec.OwnerUserID, &rec.DirRel, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		deleted = append(deleted, rec)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM lite_project_members WHERE user_id = $1`, userID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return deleted, nil
}

func (s *PGStore) ListBlockedHosts(ctx context.Context) ([]BlockedHostRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT pattern, reason, COALESCE(created_by,''), created_at
		FROM lite_blocked_hosts
		ORDER BY pattern ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BlockedHostRecord
	for rows.Next() {
		var rec BlockedHostRecord
		if err := rows.Scan(&rec.Pattern, &rec.Reason, &rec.CreatedBy, &rec.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *PGStore) AddBlockedHost(ctx context.Context, pattern, reason, createdBy string) (*BlockedHostRecord, error) {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	if pattern == "" {
		return nil, fmt.Errorf("%w: pattern is required", ErrValidation)
	}
	now := time.Now()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO lite_blocked_hosts (pattern, reason, created_by, created_at)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (pattern) DO UPDATE SET reason = EXCLUDED.reason, created_by = EXCLUDED.created_by`,
		pattern, strings.TrimSpace(reason), strings.TrimSpace(createdBy), now)
	if err != nil {
		return nil, err
	}
	return &BlockedHostRecord{
		Pattern:   pattern,
		Reason:    strings.TrimSpace(reason),
		CreatedBy: strings.TrimSpace(createdBy),
		CreatedAt: now,
	}, nil
}

func (s *PGStore) RemoveBlockedHost(ctx context.Context, pattern string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM lite_blocked_hosts WHERE pattern = $1`, strings.ToLower(strings.TrimSpace(pattern)))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
