package sharing

import (
	"errors"
	"testing"
)

func TestStoreGrantsPersistAndRevoke(t *testing.T) {
	root := t.TempDir()
	store := NewStore(root)
	grant, err := store.Add("github-101", "example", "github-202")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add("github-101", "example", "github-202"); !errors.Is(err, ErrAlreadyShared) {
		t.Fatalf("duplicate share error = %v", err)
	}
	reloaded := NewStore(root)
	allowed, err := reloaded.HasAccess("github-101", "example", "github-202")
	if err != nil || !allowed {
		t.Fatalf("shared user access = %t, %v", allowed, err)
	}
	grants, err := reloaded.ListForRecipient("github-202")
	if err != nil || len(grants) != 1 || grants[0].Owner != grant.Owner ||
		grants[0].Workspace != grant.Workspace || grants[0].Recipient != grant.Recipient ||
		!grants[0].CreatedAt.Equal(grant.CreatedAt) {
		t.Fatalf("recipient grants = %+v, %v", grants, err)
	}
	removed, err := reloaded.Revoke("github-101", "example", "github-202")
	if err != nil || !removed {
		t.Fatalf("revoke = %t, %v", removed, err)
	}
	allowed, err = store.HasAccess("github-101", "example", "github-202")
	if err != nil || allowed {
		t.Fatalf("revoked access = %t, %v", allowed, err)
	}
}

func TestRevokeWorkspaceRemovesAllRecipients(t *testing.T) {
	store := NewStore(t.TempDir())
	for _, recipient := range []string{"github-202", "github-303"} {
		if _, err := store.Add("github-101", "example", recipient); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Add("github-101", "other", "github-202"); err != nil {
		t.Fatal(err)
	}
	if err := store.RevokeWorkspace("github-101", "example"); err != nil {
		t.Fatal(err)
	}
	grants, err := store.ListForRecipient("github-202")
	if err != nil || len(grants) != 1 || grants[0].Workspace != "other" {
		t.Fatalf("remaining recipient grants = %+v, %v", grants, err)
	}
}
