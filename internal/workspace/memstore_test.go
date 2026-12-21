package workspace

import (
	"context"
	"errors"
	"testing"
)

func TestMemStore_WorkspacesMembersTransferCascadeAndBlockedHosts(t *testing.T) {
	ctx := context.Background()
	st := NewMemStore()

	p1, err := st.CreateProject(ctx, "Portal Alpha", "", "u1")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if p1.Slug != "portal-alpha" || p1.OwnerUserID != "u1" || p1.MyRole != RoleOwner {
		t.Fatalf("unexpected project record: %+v", p1)
	}

	role, ok, err := st.GetMemberRole(ctx, p1.ID, "u1")
	if err != nil || !ok || role != RoleOwner {
		t.Fatalf("expected owner role for u1, got role=%q ok=%v err=%v", role, ok, err)
	}

	// Owner cannot be removed or demoted via UpsertMember
	if err := st.UpsertMember(ctx, p1.ID, "u1", RoleViewer, "u1"); err == nil {
		t.Fatal("expected error demoting owner via UpsertMember")
	}
	if err := st.RemoveMember(ctx, p1.ID, "u1"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden removing owner, got %v", err)
	}

	// Share with u2 as viewer then upgrade to editor
	if err := st.UpsertMember(ctx, p1.ID, "u2", RoleViewer, "u1"); err != nil {
		t.Fatalf("UpsertMember viewer: %v", err)
	}
	if err := st.UpsertMember(ctx, p1.ID, "u2", RoleEditor, "u1"); err != nil {
		t.Fatalf("UpsertMember editor: %v", err)
	}

	listU2, err := st.ListProjectsForUser(ctx, "u2")
	if err != nil || len(listU2) != 1 || listU2[0].MyRole != RoleEditor {
		t.Fatalf("expected u2 to list shared project as editor, got %+v err=%v", listU2, err)
	}
	ownedU2, _ := st.ListOwnedProjects(ctx, "u2")
	if len(ownedU2) != 0 {
		t.Fatalf("expected u2 to own 0 projects, got %d", len(ownedU2))
	}

	// Transfer ownership p1 from u1 to u2 -> u1 becomes editor, u2 becomes owner
	if err := st.TransferOwnership(ctx, p1.ID, "u2"); err != nil {
		t.Fatalf("TransferOwnership: %v", err)
	}
	rU1, ok1, _ := st.GetMemberRole(ctx, p1.ID, "u1")
	rU2, ok2, _ := st.GetMemberRole(ctx, p1.ID, "u2")
	if !ok1 || rU1 != RoleEditor || !ok2 || rU2 != RoleOwner {
		t.Fatalf("unexpected roles post-transfer: u1=%q u2=%q", rU1, rU2)
	}

	// TransferAllOwnedProjects moves p2 from u2 to u3, then DeleteUserProjectsCascade cleans u3
	p2, _ := st.CreateProject(ctx, "Portal Beta", "", "u2")
	n, err := st.TransferAllOwnedProjects(ctx, "u2", "u3")
	if err != nil || n != 2 {
		t.Fatalf("expected 2 transferred projects, got n=%d err=%v", n, err)
	}
	if got, _ := st.GetProject(ctx, p2.ID); got.OwnerUserID != "u3" {
		t.Fatalf("expected u3 owner after TransferAllOwnedProjects, got %q", got.OwnerUserID)
	}

	deleted, err := st.DeleteUserProjectsCascade(ctx, "u3")
	if err != nil || len(deleted) != 2 {
		t.Fatalf("expected 2 cascade deleted projects, got %d err=%v", len(deleted), err)
	}
	if _, err := st.GetProject(ctx, p1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected deleted project ErrNotFound, got %v", err)
	}

	// Blocked hosts
	if _, err := st.AddBlockedHost(ctx, "10.15.36.0/24", "prod DB", "admin"); err != nil {
		t.Fatalf("AddBlockedHost: %v", err)
	}
	bh, _ := st.ListBlockedHosts(ctx)
	if len(bh) != 1 || bh[0].Pattern != "10.15.36.0/24" {
		t.Fatalf("unexpected blocked hosts: %+v", bh)
	}
	if err := st.RemoveBlockedHost(ctx, "10.15.36.0/24"); err != nil {
		t.Fatalf("RemoveBlockedHost: %v", err)
	}
}
