package workspace

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/spec"
)

const (
	RoleOwner  = "owner"
	RoleEditor = "editor"
	RoleViewer = "viewer"
)

var (
	ErrNotFound   = errors.New("workspace resource not found")
	ErrForbidden  = errors.New("workspace operation forbidden")
	ErrValidation = errors.New("workspace validation error")
)

// ProjectRecord merepresentasikan satu workspace project milik user di mode multi-user.
type ProjectRecord struct {
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	OwnerUserID string    `json:"owner_user_id"`
	DirRel      string    `json:"dir_rel"`
	MyRole      string    `json:"my_role,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// MemberRecord merepresentasikan keanggotaan user pada sebuah project.
type MemberRecord struct {
	ProjectID string    `json:"project_id"`
	UserID    string    `json:"user_id"`
	Role      string    `json:"role"`
	AddedBy   string    `json:"added_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// BlockedHostRecord adalah entry host/pattern blokir dinamis yang dikelola admin.
type BlockedHostRecord struct {
	Pattern   string    `json:"pattern"`
	Reason    string    `json:"reason"`
	CreatedBy string    `json:"created_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Store mendefinisikan kontrak persistence untuk project, sharing anggota, dan blocked hosts.
type Store interface {
	CreateProject(ctx context.Context, name, slug, ownerUserID string) (*ProjectRecord, error)
	GetProject(ctx context.Context, projectID string) (*ProjectRecord, error)
	UpdateProjectName(ctx context.Context, projectID, name string) error
	ListProjectsForUser(ctx context.Context, userID string) ([]ProjectRecord, error)
	ListOwnedProjects(ctx context.Context, userID string) ([]ProjectRecord, error)
	DeleteProject(ctx context.Context, projectID string) error

	GetMemberRole(ctx context.Context, projectID, userID string) (string, bool, error)
	ListMembers(ctx context.Context, projectID string) ([]MemberRecord, error)
	UpsertMember(ctx context.Context, projectID, userID, role, addedBy string) error
	RemoveMember(ctx context.Context, projectID, userID string) error
	TransferOwnership(ctx context.Context, projectID, newOwnerUserID string) error
	TransferAllOwnedProjects(ctx context.Context, fromUserID, toUserID string) (int, error)
	DeleteUserProjectsCascade(ctx context.Context, userID string) ([]ProjectRecord, error)

	ListBlockedHosts(ctx context.Context) ([]BlockedHostRecord, error)
	AddBlockedHost(ctx context.Context, pattern, reason, createdBy string) (*BlockedHostRecord, error)
	RemoveBlockedHost(ctx context.Context, pattern string) error
}

// ValidProjectRole memeriksa apakah role project bernilai owner, editor, atau viewer.
func ValidProjectRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case RoleOwner, RoleEditor, RoleViewer:
		return true
	default:
		return false
	}
}

// RoleCanEdit mengembalikan true untuk owner dan editor.
func RoleCanEdit(role string) bool {
	r := strings.ToLower(strings.TrimSpace(role))
	return r == RoleOwner || r == RoleEditor
}

// RoleCanManageMembers mengembalikan true hanya untuk owner.
func RoleCanManageMembers(role string) bool {
	return strings.ToLower(strings.TrimSpace(role)) == RoleOwner
}

var nonSlugRe = regexp.MustCompile(`[^a-z0-9-]+`)

// SanitizeSlug mengubah nama project menjadi slug aman URL/direktori.
func SanitizeSlug(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = nonSlugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	if len(s) > 64 {
		s = strings.TrimRight(s[:64], "-")
	}
	if s == "" {
		return "project"
	}
	return s
}

// ResolveProjectDir menyelesaikan direktori absolut project di dalam projectsBaseDir
// dengan verifikasi anti path-traversal.
func ResolveProjectDir(projectsBaseDir, dirRel string) (string, error) {
	baseAbs, err := filepath.Abs(projectsBaseDir)
	if err != nil {
		return "", err
	}
	rel := strings.TrimSpace(dirRel)
	if rel == "" {
		return "", ErrValidation
	}
	return spec.SafePathWithin(baseAbs, rel, spec.SafePathOptions{})
}
