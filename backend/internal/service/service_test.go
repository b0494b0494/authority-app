package service_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"authority-app/backend/internal/authz"
	"authority-app/backend/internal/models"
	"authority-app/backend/internal/service"
	"authority-app/backend/internal/testkit"
)

var ctx = context.Background()

func TestUploadRejectsUnsafeArchives(t *testing.T) {
	w := testkit.New(t)
	alice := w.User(t, "alice")
	for name, entries := range map[string][]string{
		"parent traversal": {"../evil"},
		"nested traversal": {"a/../../evil"},
		"absolute":         {"/etc/passwd"},
		"backslash":        {`..\evil`},
		"control chars":    {"a\nb"},
		"file and dir":     {"a", "a/b"},
	} {
		data := testkit.Zip(t, entries...)
		if _, err := w.Resources.Upload(ctx, alice, "x.zip", bytes.NewReader(data), int64(len(data))); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Uploading the same file name must never give access to another user's directory.
func TestSameNameUploadsStaySeparate(t *testing.T) {
	w := testkit.New(t)
	alice, mallory := w.User(t, "alice"), w.User(t, "mallory")
	a := w.Upload(t, alice, "docs.zip", "secret.txt")
	w.Upload(t, mallory, "docs.zip", "other.txt")
	if _, err := w.Resources.Owned(ctx, mallory, a["docs"].ID); err == nil {
		t.Fatal("mallory owns alice's directory")
	}
	seen, err := w.Resources.Visible(ctx, mallory)
	if err != nil || len(seen) != 2 {
		t.Fatalf("mallory sees %d resources, err %v", len(seen), err)
	}
}

func TestProposalLifecycle(t *testing.T) {
	w := testkit.New(t)
	alice, bob := w.User(t, "alice"), w.User(t, "bob")
	files := w.Upload(t, alice, "docs.zip", "sub/a.txt")
	read := authz.Tuple{User: "user:bob", Relation: "reader", Object: files["docs/sub/a.txt"].Object()}
	can := func() bool { ok, _ := w.FGA.Check(ctx, read); return ok }

	grant := service.Change{Action: models.ActionGrant, Username: "bob", Relation: "reader", ResourceID: files["docs"].ID}
	p, err := w.Permissions.Propose(ctx, alice, grant)
	if err != nil {
		t.Fatal(err)
	}
	if can() {
		t.Fatal("proposing already granted access")
	}
	if w.Permissions.Decide(ctx, bob, p.ID, true) == nil {
		t.Fatal("someone else approved the proposal")
	}
	if err := w.Permissions.Decide(ctx, alice, p.ID, true); err != nil {
		t.Fatal(err)
	}
	if !can() {
		t.Fatal("grant on the directory was not inherited")
	}
	if w.Permissions.Decide(ctx, alice, p.ID, true) == nil {
		t.Fatal("proposal applied twice")
	}
}

// Ownership is checked again at approval time.
func TestApprovalAfterLosingOwnership(t *testing.T) {
	w := testkit.New(t)
	alice, bob := w.User(t, "alice"), w.User(t, "bob")
	w.User(t, "carol")
	dir := w.Upload(t, alice, "docs.zip", "a.txt")["docs"]
	bobOwns := []authz.Tuple{{User: "user:bob", Relation: "owner", Object: dir.Object()}}
	if err := w.FGA.Write(ctx, bobOwns, nil); err != nil {
		t.Fatal(err)
	}
	p, err := w.Permissions.Propose(ctx, bob, service.Change{Action: models.ActionGrant, Username: "carol", Relation: "reader", ResourceID: dir.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.FGA.Write(ctx, nil, bobOwns); err != nil {
		t.Fatal(err)
	}
	if w.Permissions.Decide(ctx, bob, p.ID, true) == nil {
		t.Fatal("applied after ownership was removed")
	}
	if ok, _ := w.FGA.Check(ctx, authz.Tuple{User: "user:carol", Relation: "reader", Object: dir.Object()}); ok {
		t.Fatal("carol got access")
	}
	_ = alice
}

func TestUsernamesCannotInjectIntoObjectNames(t *testing.T) {
	w := testkit.New(t)
	for _, name := range []string{"*", "a:b", "bob#owner", "ab", "x y z"} {
		if w.Auth.Register(name, testkit.Password) == nil {
			t.Errorf("%q accepted", name)
		}
	}
}

// A revoke aimed below the grant says where the grant is, without moving it there.
func TestRevokeBelowTheGrantNamesTheParent(t *testing.T) {
	w := testkit.New(t)
	alice := w.User(t, "alice")
	w.User(t, "carol")
	files := w.Upload(t, alice, "docs.zip", "public/guide.md")
	grant := []authz.Tuple{{User: "user:carol", Relation: "writer", Object: files["docs/public"].Object()}}
	if err := w.FGA.Write(ctx, grant, nil); err != nil {
		t.Fatal(err)
	}
	revoke := service.Change{Action: models.ActionRevoke, Username: "carol", Relation: "writer", ResourceID: files["docs/public/guide.md"].ID}
	p, err := w.Permissions.Propose(ctx, alice, revoke)
	if p != nil && err == nil {
		t.Fatal("proposed a revoke with nothing to remove")
	}
	if !strings.Contains(err.Error(), `resource_id "docs/public"`) {
		t.Fatalf("error does not name the parent: %v", err)
	}
	revoke.Relation = "reader"
	if _, err := w.Permissions.Propose(ctx, alice, revoke); err == nil || strings.Contains(err.Error(), "parent") {
		t.Fatalf("named a parent that has no such grant: %v", err)
	}
}
