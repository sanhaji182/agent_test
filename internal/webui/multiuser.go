package webui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-go-golems/gotest-agent/internal/auth"
	"github.com/go-go-golems/gotest-agent/internal/runstore"
	"github.com/go-go-golems/gotest-agent/internal/spec"
	"github.com/go-go-golems/gotest-agent/internal/workspace"
	"gopkg.in/yaml.v3"
)

type resolvedProject struct {
	Record *workspace.ProjectRecord
	Config *spec.ProjectConfig
	Dir    string
	Role   string
	Slug   string
}

type projectView struct {
	*spec.ProjectConfig
	ID          string `json:"id,omitempty"`
	Slug        string `json:"slug,omitempty"`
	OwnerUserID string `json:"owner_user_id,omitempty"`
	MyRole      string `json:"my_role,omitempty"`
}

func (h *Handler) toProjectView(rp *resolvedProject) projectView {
	cfgCopy := *rp.Config
	if h.multiUser {
		cfgCopy.Dir = ""
		if len(cfgCopy.AuthProfiles) > 0 {
			scrubbed := make(map[string]spec.AuthProfile, len(cfgCopy.AuthProfiles))
			for k, prof := range cfgCopy.AuthProfiles {
				if strings.TrimSpace(prof.StorageState) != "" {
					prof.StorageState = filepath.Base(prof.StorageState)
				}
				scrubbed[k] = prof
			}
			cfgCopy.AuthProfiles = scrubbed
		}
	}
	v := projectView{
		ProjectConfig: &cfgCopy,
	}
	if rp.Record != nil {
		v.ID = rp.Record.ID
		v.Slug = rp.Record.Slug
		v.OwnerUserID = rp.Record.OwnerUserID
		v.MyRole = rp.Role
	} else {
		v.Slug = rp.Slug
		v.MyRole = rp.Role
	}
	return v
}

func (h *Handler) scrubRunForResponse(rec *runstore.RunRecord) *runstore.RunRecord {
	if !h.multiUser || rec == nil {
		return rec
	}
	cp := *rec
	cp.ProjectDir = ""
	cp.ArtifactsDir = ""
	if cp.ReportPath != "" {
		cp.ReportPath = "report.html"
	}
	if rec.Result != nil {
		resCopy := *rec.Result
		if resCopy.ReportPath != "" {
			resCopy.ReportPath = "report.html"
		}
		cp.Result = &resCopy
	}
	return &cp
}

func (h *Handler) scrubCasePath(rp *resolvedProject, c *spec.TestCaseSpec) {
	if !h.multiUser || rp == nil || c == nil || c.FilePath == "" {
		return
	}
	if rel, err := filepath.Rel(rp.Dir, c.FilePath); err == nil && !strings.HasPrefix(rel, "..") {
		c.FilePath = filepath.ToSlash(rel)
	}
}

func (h *Handler) scrubSuitePath(rp *resolvedProject, s *spec.TestSuiteSpec) {
	if !h.multiUser || rp == nil || s == nil || s.FilePath == "" {
		return
	}
	if rel, err := filepath.Rel(rp.Dir, s.FilePath); err == nil && !strings.HasPrefix(rel, "..") {
		s.FilePath = filepath.ToSlash(rel)
	}
}

func (h *Handler) allBlockedHosts(ctx context.Context) []string {
	var deny []string
	if len(h.opts.GlobalDenyHosts) > 0 {
		deny = append(deny, h.opts.GlobalDenyHosts...)
	}
	if h.wsStore != nil {
		if list, err := h.wsStore.ListBlockedHosts(ctx); err == nil {
			for _, item := range list {
				if p := strings.TrimSpace(item.Pattern); p != "" {
					deny = append(deny, p)
				}
			}
		}
	}
	return deny
}

func (h *Handler) applySafety(ctx context.Context, base spec.SafetyConfig) spec.SafetyConfig {
	return spec.ApplyGlobalSafety(base, h.allBlockedHosts(ctx), h.opts.GlobalAllowedHosts)
}

func (h *Handler) actingUserID(r *http.Request) string {
	claims := auth.GetClaims(r.Context())
	if claims == nil {
		return ""
	}
	return strings.TrimSpace(claims.UserID)
}

func (h *Handler) resolveProjectForUser(r *http.Request, idOrName string, minRole string) (*resolvedProject, int, error) {
	idOrName = strings.TrimSpace(idOrName)
	if idOrName == "" {
		return nil, http.StatusBadRequest, errors.New("project identifier is required")
	}

	if !h.multiUser {
		proj, err := h.findProject(idOrName)
		if err != nil {
			return nil, http.StatusNotFound, err
		}
		proj.Safety = h.applySafety(r.Context(), proj.Safety)
		return &resolvedProject{
			Config: proj,
			Dir:    proj.Dir,
			Role:   workspace.RoleOwner,
			Slug:   filepath.Base(proj.Dir),
		}, http.StatusOK, nil
	}

	userID := h.actingUserID(r)
	if userID == "" {
		return nil, http.StatusUnauthorized, errors.New("unauthorized")
	}

	rec, err := h.wsStore.GetProject(r.Context(), idOrName)
	if err != nil {
		// Fallback: lookup by slug or exact name inside caller's own accessible projects only
		userProjects, lErr := h.wsStore.ListProjectsForUser(r.Context(), userID)
		if lErr == nil {
			var matches []*workspace.ProjectRecord
			for i := range userProjects {
				p := userProjects[i]
				if strings.EqualFold(p.ID, idOrName) || strings.EqualFold(p.Slug, idOrName) || strings.EqualFold(p.Name, idOrName) {
					cp := p
					matches = append(matches, &cp)
				}
			}
			if len(matches) == 1 {
				rec = matches[0]
				err = nil
			} else if len(matches) > 1 {
				return nil, http.StatusBadRequest, errors.New("ambiguous project name; specify project ID")
			}
		}
		if rec == nil || err != nil {
			return nil, http.StatusNotFound, fmt.Errorf("project %q not found", idOrName)
		}
	}

	role, ok, mErr := h.wsStore.GetMemberRole(r.Context(), rec.ID, userID)
	if mErr != nil {
		return nil, http.StatusInternalServerError, mErr
	}
	if !ok {
		return nil, http.StatusNotFound, fmt.Errorf("project %q not found", idOrName)
	}
	if !roleSatisfies(role, minRole) {
		return nil, http.StatusForbidden, fmt.Errorf("requires project %s role", minRole)
	}

	dir, dErr := workspace.ResolveProjectDir(h.projectsDir, rec.DirRel)
	if dErr != nil {
		return nil, http.StatusInternalServerError, dErr
	}
	cfg, cErr := spec.LoadProject(dir)
	if cErr != nil {
		return nil, http.StatusInternalServerError, fmt.Errorf("load workspace project: %w", cErr)
	}
	cfg.Safety = h.applySafety(r.Context(), cfg.Safety)
	return &resolvedProject{
		Record: rec,
		Config: cfg,
		Dir:    dir,
		Role:   role,
		Slug:   rec.Slug,
	}, http.StatusOK, nil
}

func roleSatisfies(actual, required string) bool {
	if required == "" || required == workspace.RoleViewer {
		return actual == workspace.RoleOwner || actual == workspace.RoleEditor || actual == workspace.RoleViewer
	}
	if required == workspace.RoleEditor {
		return actual == workspace.RoleOwner || actual == workspace.RoleEditor
	}
	if required == workspace.RoleOwner {
		return actual == workspace.RoleOwner
	}
	return false
}

func (h *Handler) accessibleProjectIDSet(ctx context.Context, userID string) (map[string]bool, error) {
	list, err := h.wsStore.ListProjectsForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(list))
	for _, p := range list {
		set[p.ID] = true
	}
	return set, nil
}

func (h *Handler) canAccessRun(r *http.Request, runID string) (*runstore.RunRecord, string, int, error) {
	rec, err := h.runStore.Get(runID)
	if err != nil {
		return nil, "", http.StatusNotFound, errors.New("run not found")
	}
	if !h.multiUser {
		return rec, workspace.RoleOwner, http.StatusOK, nil
	}
	userID := h.actingUserID(r)
	if userID == "" || rec.ProjectID == "" {
		return nil, "", http.StatusNotFound, errors.New("run not found")
	}
	role, ok, mErr := h.wsStore.GetMemberRole(r.Context(), rec.ProjectID, userID)
	if mErr != nil {
		return nil, "", http.StatusInternalServerError, mErr
	}
	if !ok {
		return nil, "", http.StatusNotFound, errors.New("run not found")
	}
	return rec, role, http.StatusOK, nil
}

func (h *Handler) requireSystemAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.authEnabled {
			next.ServeHTTP(w, r)
			return
		}
		claims := auth.GetClaims(r.Context())
		if claims == nil || auth.Role(claims.Role) != auth.RoleAdmin {
			writeErr(w, http.StatusForbidden, "admin role required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) requireMultiUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.multiUser || h.wsStore == nil {
			writeErr(w, http.StatusNotFound, "multi-user workspaces not enabled")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ─── Project Members / Transfer / Delete ─────────────────────────────────

func (h *Handler) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleOwner)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	if rp.Record == nil {
		writeErr(w, http.StatusBadRequest, "project delete requires multi-user mode")
		return
	}
	h.cancelRunsForProject(rp.Record.ID)
	_, _ = h.runStore.DeleteByProjectID(rp.Record.ID)
	if err := h.wsStore.DeleteProject(r.Context(), rp.Record.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = os.RemoveAll(rp.Dir)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "id": rp.Record.ID})
}

func (h *Handler) handleProjectMembers(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleViewer)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	if rp.Record == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	mems, err := h.wsStore.ListMembers(r.Context(), rp.Record.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type memberView struct {
		ProjectID string    `json:"project_id"`
		UserID    string    `json:"user_id"`
		Email     string    `json:"email"`
		Name      string    `json:"name"`
		Role      string    `json:"role"`
		AddedBy   string    `json:"added_by,omitempty"`
		CreatedAt time.Time `json:"created_at"`
	}
	out := make([]memberView, 0, len(mems))
	for _, m := range mems {
		mv := memberView{
			ProjectID: m.ProjectID,
			UserID:    m.UserID,
			Role:      m.Role,
			AddedBy:   m.AddedBy,
			CreatedAt: m.CreatedAt,
		}
		if h.userStore != nil {
			if u, ok := h.userStore.Get(m.UserID); ok {
				mv.Email = u.Email
				mv.Name = u.Name
			}
		}
		out = append(out, mv)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) handleUpsertProjectMember(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleOwner)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	var req struct {
		UserID string `json:"user_id"`
		Email  string `json:"email"`
		Role   string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if h.userStore == nil {
		writeErr(w, http.StatusInternalServerError, "user store unavailable")
		return
	}
	var target *auth.User
	var ok bool
	if strings.TrimSpace(req.UserID) != "" {
		target, ok = h.userStore.Get(strings.TrimSpace(req.UserID))
	} else if strings.TrimSpace(req.Email) != "" {
		target, ok = h.userStore.GetByEmail(req.Email)
	}
	if !ok || !target.IsActive {
		writeErr(w, http.StatusNotFound, "active target user not found")
		return
	}
	role := strings.ToLower(strings.TrimSpace(req.Role))
	if role != workspace.RoleEditor && role != workspace.RoleViewer {
		writeErr(w, http.StatusBadRequest, "role must be editor or viewer")
		return
	}
	if err := h.wsStore.UpsertMember(r.Context(), rp.Record.ID, target.ID, role, h.actingUserID(r)); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "saved",
		"project_id": rp.Record.ID,
		"user_id":    target.ID,
		"email":      target.Email,
		"role":       role,
	})
}

func (h *Handler) handleRemoveProjectMember(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	targetUID := chi.URLParam(r, "userId")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleOwner)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	if err := h.wsStore.RemoveMember(r.Context(), rp.Record.ID, targetUID); err != nil {
		if errors.Is(err, workspace.ErrForbidden) {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if errors.Is(err, workspace.ErrNotFound) {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "removed", "user_id": targetUID})
}

func (h *Handler) handleTransferProjectOwnership(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleOwner)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	var req struct {
		NewOwnerUserID string `json:"new_owner_user_id"`
		Email          string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if h.userStore == nil {
		writeErr(w, http.StatusInternalServerError, "user store unavailable")
		return
	}
	var target *auth.User
	var ok bool
	if strings.TrimSpace(req.NewOwnerUserID) != "" {
		target, ok = h.userStore.Get(strings.TrimSpace(req.NewOwnerUserID))
	} else if strings.TrimSpace(req.Email) != "" {
		target, ok = h.userStore.GetByEmail(req.Email)
	}
	if !ok || !target.IsActive {
		writeErr(w, http.StatusNotFound, "target active user not found")
		return
	}
	if err := h.wsStore.TransferOwnership(r.Context(), rp.Record.ID, target.ID); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":            "transferred",
		"project_id":        rp.Record.ID,
		"new_owner_user_id": target.ID,
	})
}

func (h *Handler) handleSearchUsers(w http.ResponseWriter, r *http.Request) {
	if h.userStore == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	users := h.userStore.List()
	type userSearchItem struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	var out []userSearchItem
	for _, u := range users {
		if !u.IsActive {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(u.Email), q) || strings.Contains(strings.ToLower(u.Name), q) {
			out = append(out, userSearchItem{ID: u.ID, Email: u.Email, Name: u.Name})
			if len(out) >= 20 {
				break
			}
		}
	}
	if out == nil {
		out = []userSearchItem{}
	}
	writeJSON(w, http.StatusOK, out)
}

// ─── Write-Only Project Secrets (.env.local) ─────────────────────────────

func (h *Handler) handleListProjectSecrets(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	keys, err := spec.ListEnvLocalKeys(filepath.Join(rp.Dir, ".env.local"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type secretItem struct {
		Key        string `json:"key"`
		Configured bool   `json:"configured"`
	}
	out := make([]secretItem, 0, len(keys))
	for _, k := range keys {
		out = append(out, secretItem{Key: k, Configured: true})
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": out})
}

func (h *Handler) handleSetProjectSecret(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	var req struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	key := strings.TrimSpace(req.Key)
	if key == "" {
		writeErr(w, http.StatusBadRequest, "key is required")
		return
	}
	if err := spec.UpsertEnvLocal(filepath.Join(rp.Dir, ".env.local"), key, req.Value); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved", "key": key})
}

func (h *Handler) handleDeleteProjectSecret(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	key := chi.URLParam(r, "key")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	if err := spec.DeleteEnvLocalKey(filepath.Join(rp.Dir, ".env.local"), key); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "key": key})
}

// ─── Multi-file YAML Import & Export ─────────────────────────────────────

func (h *Handler) handleImportProjectYAML(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleEditor)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}

	type importFile struct {
		Filename string `json:"filename"`
		Content  string `json:"content"`
	}
	var files []importFile

	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(4 << 20); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid multipart upload: "+err.Error())
			return
		}
		for _, fh := range r.MultipartForm.File["files"] {
			if fh.Size > 1<<20 {
				writeErr(w, http.StatusBadRequest, fmt.Sprintf("file %s exceeds 1MB limit", fh.Filename))
				return
			}
			f, err := fh.Open()
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			b, rErr := io.ReadAll(io.LimitReader(f, (1<<20)+1))
			_ = f.Close()
			if rErr != nil {
				writeErr(w, http.StatusBadRequest, rErr.Error())
				return
			}
			files = append(files, importFile{Filename: fh.Filename, Content: string(b)})
		}
	} else {
		var req struct {
			Files []importFile `json:"files"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		files = req.Files
	}

	if len(files) == 0 {
		writeErr(w, http.StatusBadRequest, "no YAML files provided")
		return
	}

	type importedResult struct {
		Filename string `json:"filename"`
		Kind     string `json:"kind"`
		ID       string `json:"id"`
		Path     string `json:"path"`
	}
	var imported []importedResult
	var errs []string

	for _, f := range files {
		base := filepath.Base(strings.TrimSpace(f.Filename))
		low := strings.ToLower(base)
		if base == "" || base == "." || base == ".." || strings.HasPrefix(base, ".") ||
			low == "project.yaml" || low == "project.yml" ||
			strings.HasSuffix(low, ".local.yaml") || strings.HasSuffix(low, ".local.yml") ||
			(!strings.HasSuffix(low, ".yaml") && !strings.HasSuffix(low, ".yml")) {
			errs = append(errs, fmt.Sprintf("%s: disallowed filename (must be *.yaml/*.yml)", f.Filename))
			continue
		}

		// Detect whether YAML represents a TestSuiteSpec or TestCaseSpec.
		var rawMap map[string]any
		if err := yaml.Unmarshal([]byte(f.Content), &rawMap); err != nil || rawMap == nil {
			msg := "invalid YAML"
			if err != nil {
				msg += ": " + err.Error()
			}
			errs = append(errs, fmt.Sprintf("%s: %s", base, msg))
			continue
		}

		_, hasCaseIDs := rawMap["case_ids"]
		_, hasSteps := rawMap["steps"]
		_, hasRequests := rawMap["requests"]
		if hasCaseIDs && !hasSteps && !hasRequests {
			var suite spec.TestSuiteSpec
			if err := yaml.Unmarshal([]byte(f.Content), &suite); err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", base, err))
				continue
			}
			if strings.TrimSpace(suite.ID) == "" && strings.TrimSpace(suite.Name) == "" {
				errs = append(errs, fmt.Sprintf("%s: suite must define id or name", base))
				continue
			}
			suitesDir := filepath.Join(rp.Dir, "suites")
			_ = os.MkdirAll(suitesDir, 0755)
			dest, err := spec.SafePathWithin(rp.Dir, filepath.Join("suites", base), spec.SafePathOptions{
				DenyDotfiles:  true,
				DenyLocalYAML: true,
				AllowedExts:   []string{".yaml", ".yml"},
			})
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", base, err))
				continue
			}
			if err := os.WriteFile(dest, []byte(f.Content), 0644); err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", base, err))
				continue
			}
			id := suite.ID
			if id == "" {
				id = suite.Name
			}
			imported = append(imported, importedResult{Filename: base, Kind: "suite", ID: id, Path: filepath.ToSlash(filepath.Join("suites", base))})
			continue
		}

		var tc spec.TestCaseSpec
		if err := yaml.Unmarshal([]byte(f.Content), &tc); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", base, err))
			continue
		}
		if strings.TrimSpace(tc.ID) == "" && strings.TrimSpace(tc.Name) == "" {
			errs = append(errs, fmt.Sprintf("%s: test case must define id or name", base))
			continue
		}
		casesDir := filepath.Join(rp.Dir, "cases")
		_ = os.MkdirAll(casesDir, 0755)
		dest, err := spec.SafePathWithin(rp.Dir, filepath.Join("cases", base), spec.SafePathOptions{
			DenyDotfiles:  true,
			DenyLocalYAML: true,
			AllowedExts:   []string{".yaml", ".yml"},
		})
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", base, err))
			continue
		}
		if err := os.WriteFile(dest, []byte(f.Content), 0644); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", base, err))
			continue
		}
		id := tc.ID
		if id == "" {
			id = tc.Name
		}
		imported = append(imported, importedResult{Filename: base, Kind: "case", ID: id, Path: filepath.ToSlash(filepath.Join("cases", base))})
	}

	if len(imported) == 0 && len(errs) > 0 {
		writeErr(w, http.StatusBadRequest, strings.Join(errs, "; "))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"imported": imported,
		"errors":   errs,
	})
}

func (h *Handler) handleExportProjectYAML(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	rp, status, err := h.resolveProjectForUser(r, name, workspace.RoleViewer)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}

	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
	caseID := strings.TrimSpace(r.URL.Query().Get("case_id"))
	suiteID := strings.TrimSpace(r.URL.Query().Get("suite_id"))
	relPath := strings.TrimSpace(r.URL.Query().Get("path"))

	var target string
	switch {
	case relPath != "":
		safeP, pErr := spec.SafePathWithin(rp.Dir, relPath, spec.SafePathOptions{
			DenyDotfiles:  true,
			DenyLocalYAML: true,
			AllowedExts:   []string{".yaml", ".yml"},
		})
		if pErr != nil {
			writeErr(w, http.StatusBadRequest, pErr.Error())
			return
		}
		target = safeP
	case kind == "case" || caseID != "":
		cases, err := spec.DiscoverCases(rp.Dir)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		for _, c := range cases {
			if strings.EqualFold(c.ID, caseID) {
				target = c.FilePath
				break
			}
		}
		if target == "" {
			writeErr(w, http.StatusNotFound, "case not found")
			return
		}
	case kind == "suite" || suiteID != "":
		suites, err := spec.DiscoverSuites(rp.Dir)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		for _, s := range suites {
			if strings.EqualFold(s.ID, suiteID) {
				target = s.FilePath
				break
			}
		}
		if target == "" {
			writeErr(w, http.StatusNotFound, "suite not found")
			return
		}
	default:
		target = filepath.Join(rp.Dir, "project.yaml")
	}

	safeTarget, sErr := spec.SafePathWithin(rp.Dir, target, spec.SafePathOptions{
		DenyDotfiles:  true,
		DenyLocalYAML: true,
		AllowedExts:   []string{".yaml", ".yml"},
	})
	if sErr != nil {
		writeErr(w, http.StatusBadRequest, sErr.Error())
		return
	}
	data, err := os.ReadFile(safeTarget)
	if err != nil {
		writeErr(w, http.StatusNotFound, "YAML file not found")
		return
	}
	w.Header().Set("Content-Type", "text/yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename=%q`, filepath.Base(safeTarget)))
	_, _ = w.Write(data)
}

// ─── Account (Self-Service Password & Personal API Keys) ─────────────────

func (h *Handler) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	claims := auth.GetClaims(r.Context())
	if claims == nil {
		writeJSON(w, http.StatusOK, map[string]any{"auth_enabled": false})
		return
	}
	if h.userStore != nil && claims.UserID != "" && claims.UserID != "api-key" {
		if u, ok := h.userStore.Get(claims.UserID); ok {
			writeJSON(w, http.StatusOK, map[string]any{
				"id":                   u.ID,
				"email":                u.Email,
				"name":                 u.Name,
				"role":                 u.Role,
				"must_change_password": u.MustChangePassword,
				"created_at":           u.CreatedAt,
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":    claims.UserID,
		"email": claims.Email,
		"role":  claims.Role,
	})
}

func (h *Handler) handleChangeMyPassword(w http.ResponseWriter, r *http.Request) {
	claims := auth.GetClaims(r.Context())
	if claims == nil || h.userStore == nil {
		writeErr(w, http.StatusBadRequest, "user account unavailable")
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	u, err := h.userStore.ChangePassword(claims.UserID, req.CurrentPassword, req.NewPassword)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if h.jwtAuth != nil {
		if tok, err := h.jwtAuth.GenerateTokenWithMeta(u.ID, u.Email, string(u.Role), u.TokenVersion, u.MustChangePassword); err == nil {
			auth.SetTokenCookieForRequest(w, r, tok)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":               "updated",
		"must_change_password": u.MustChangePassword,
	})
}

func (h *Handler) handleListMyKeys(w http.ResponseWriter, r *http.Request) {
	claims := auth.GetClaims(r.Context())
	if claims == nil || h.keyStore == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	keys := h.keyStore.ListByOwner(claims.UserID)
	if keys == nil {
		keys = []auth.APIKeyEntry{}
	}
	writeJSON(w, http.StatusOK, keys)
}

func (h *Handler) handleCreateMyKey(w http.ResponseWriter, r *http.Request) {
	claims := auth.GetClaims(r.Context())
	if claims == nil || h.keyStore == nil || h.userStore == nil {
		writeErr(w, http.StatusBadRequest, "personal API keys require authenticated user")
		return
	}
	u, ok := h.userStore.Get(claims.UserID)
	if !ok {
		writeErr(w, http.StatusBadRequest, "personal API keys are available only for user accounts")
		return
	}
	var req struct {
		Label string `json:"label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	entry, err := h.keyStore.CreateForUser(strings.TrimSpace(req.Label), u.Role, u.Email, u.ID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, entry)
}

func (h *Handler) handleDeleteMyKey(w http.ResponseWriter, r *http.Request) {
	claims := auth.GetClaims(r.Context())
	id := chi.URLParam(r, "id")
	if claims == nil || h.keyStore == nil {
		writeErr(w, http.StatusNotFound, "key not found")
		return
	}
	entry, ok := h.keyStore.Get(id)
	if !ok || entry.OwnerUserID != claims.UserID {
		writeErr(w, http.StatusNotFound, "key not found")
		return
	}
	h.keyStore.Delete(id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "id": id})
}

// ─── Admin Panel: User Management & Dynamic Blocked Hosts ────────────────

func (h *Handler) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	if h.userStore == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	users := h.userStore.List()
	type adminUserView struct {
		ID                 string    `json:"id"`
		Email              string    `json:"email"`
		Name               string    `json:"name"`
		Role               auth.Role `json:"role"`
		IsActive           bool      `json:"is_active"`
		MustChangePassword bool      `json:"must_change_password"`
		OwnedProjectsCount int       `json:"owned_projects_count"`
		CreatedAt          time.Time `json:"created_at"`
	}
	out := make([]adminUserView, 0, len(users))
	for _, u := range users {
		owned := 0
		if h.wsStore != nil {
			if pList, err := h.wsStore.ListOwnedProjects(r.Context(), u.ID); err == nil {
				owned = len(pList)
			}
		}
		out = append(out, adminUserView{
			ID:                 u.ID,
			Email:              u.Email,
			Name:               u.Name,
			Role:               u.Role,
			IsActive:           u.IsActive,
			MustChangePassword: u.MustChangePassword,
			OwnedProjectsCount: owned,
			CreatedAt:          u.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	if h.userStore == nil {
		writeErr(w, http.StatusBadRequest, "user management unavailable")
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"name"`
		Role     string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(req.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "temporary password must be at least 8 characters")
		return
	}
	role := auth.Role(strings.TrimSpace(req.Role))
	if role == "" {
		role = auth.RoleMember
	}
	u, err := h.userStore.CreateWithOptions(req.Email, req.Password, strings.TrimSpace(req.Name), role, true)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

func (h *Handler) handleAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	if h.userStore == nil {
		writeErr(w, http.StatusBadRequest, "user management unavailable")
		return
	}
	id := chi.URLParam(r, "id")
	var req struct {
		Name     *string `json:"name"`
		Role     *string `json:"role"`
		IsActive *bool   `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	existing, ok := h.userStore.Get(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	caller := auth.GetClaims(r.Context())
	newName := existing.Name
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		newName = strings.TrimSpace(*req.Name)
	}
	newRole := existing.Role
	if req.Role != nil && strings.TrimSpace(*req.Role) != "" {
		newRole = auth.Role(strings.TrimSpace(*req.Role))
		if !auth.ValidRoles[newRole] {
			writeErr(w, http.StatusBadRequest, "invalid role")
			return
		}
	}
	newActive := existing.IsActive
	if req.IsActive != nil {
		newActive = *req.IsActive
	}
	if caller != nil && caller.UserID == id && (!newActive || newRole != auth.RoleAdmin) {
		writeErr(w, http.StatusBadRequest, "admin cannot deactivate or demote themselves")
		return
	}
	u, err := h.userStore.Update(id, newName, newRole, newActive, "")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (h *Handler) handleAdminResetPassword(w http.ResponseWriter, r *http.Request) {
	if h.userStore == nil {
		writeErr(w, http.StatusBadRequest, "user management unavailable")
		return
	}
	id := chi.URLParam(r, "id")
	var req struct {
		Password    string `json:"password"`
		ForceChange *bool  `json:"force_change"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	forceChange := true
	if req.ForceChange != nil {
		forceChange = *req.ForceChange
	}
	u, err := h.userStore.AdminResetPassword(id, req.Password, forceChange)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (h *Handler) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	if h.userStore == nil {
		writeErr(w, http.StatusBadRequest, "user management unavailable")
		return
	}
	id := chi.URLParam(r, "id")
	caller := auth.GetClaims(r.Context())
	if caller != nil && caller.UserID == id {
		writeErr(w, http.StatusBadRequest, "cannot delete currently signed-in admin")
		return
	}
	if _, ok := h.userStore.Get(id); !ok {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}

	transferTo := strings.TrimSpace(r.URL.Query().Get("transfer_to_user_id"))
	deleteOwned := r.URL.Query().Get("delete_owned") == "true"
	if r.Body != nil {
		var body struct {
			TransferToUserID string `json:"transfer_to_user_id"`
			DeleteOwned      bool   `json:"delete_owned"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			if body.TransferToUserID != "" {
				transferTo = strings.TrimSpace(body.TransferToUserID)
			}
			if body.DeleteOwned {
				deleteOwned = true
			}
		}
	}

	transferred := 0
	deletedProjects := 0
	if h.wsStore != nil {
		owned, _ := h.wsStore.ListOwnedProjects(r.Context(), id)
		if len(owned) > 0 && transferTo == "" && !deleteOwned {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":                "user owns projects; provide transfer_to_user_id or delete_owned=true",
				"owned_projects_count": len(owned),
			})
			return
		}
		if transferTo != "" {
			target, ok := h.userStore.Get(transferTo)
			if !ok || !target.IsActive || target.ID == id {
				writeErr(w, http.StatusBadRequest, "invalid transfer_to_user_id target")
				return
			}
			n, err := h.wsStore.TransferAllOwnedProjects(r.Context(), id, target.ID)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			transferred = n
		} else {
			delList, err := h.wsStore.DeleteUserProjectsCascade(r.Context(), id)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			for _, rec := range delList {
				_, _ = h.runStore.DeleteByProjectID(rec.ID)
				if dir, dErr := workspace.ResolveProjectDir(h.projectsDir, rec.DirRel); dErr == nil {
					_ = os.RemoveAll(dir)
				}
				deletedProjects++
			}
		}
	}

	if h.keyStore != nil {
		for _, k := range h.keyStore.ListByOwner(id) {
			h.keyStore.Delete(k.ID)
		}
	}
	if err := h.userStore.DeleteWithError(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":               "deleted",
		"id":                   id,
		"transferred_projects": transferred,
		"deleted_projects":     deletedProjects,
	})
}

func (h *Handler) handleAdminListBlockedHosts(w http.ResponseWriter, r *http.Request) {
	var dynamic []workspace.BlockedHostRecord
	if h.wsStore != nil {
		if list, err := h.wsStore.ListBlockedHosts(r.Context()); err == nil {
			dynamic = list
		}
	}
	if dynamic == nil {
		dynamic = []workspace.BlockedHostRecord{}
	}
	envDeny := h.opts.GlobalDenyHosts
	if envDeny == nil {
		envDeny = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"env_deny_hosts": envDeny,
		"blocked_hosts":  dynamic,
	})
}

func (h *Handler) handleAdminAddBlockedHost(w http.ResponseWriter, r *http.Request) {
	if h.wsStore == nil {
		writeErr(w, http.StatusBadRequest, "workspace store unavailable")
		return
	}
	var req struct {
		Pattern string `json:"pattern"`
		Reason  string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	rec, err := h.wsStore.AddBlockedHost(r.Context(), req.Pattern, req.Reason, h.actingUserID(r))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (h *Handler) handleAdminRemoveBlockedHost(w http.ResponseWriter, r *http.Request) {
	if h.wsStore == nil {
		writeErr(w, http.StatusBadRequest, "workspace store unavailable")
		return
	}
	pattern := strings.TrimSpace(r.URL.Query().Get("pattern"))
	if pattern == "" {
		var body struct {
			Pattern string `json:"pattern"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			pattern = strings.TrimSpace(body.Pattern)
		}
	}
	if pattern == "" {
		writeErr(w, http.StatusBadRequest, "pattern is required")
		return
	}
	if err := h.wsStore.RemoveBlockedHost(r.Context(), pattern); err != nil {
		if errors.Is(err, workspace.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "pattern not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "pattern": pattern})
}
