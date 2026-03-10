package repository

import (
	"context"
	"database/sql"
	"testing"

	"document-vault-safe-errors/internal/secure"

	_ "modernc.org/sqlite"
)

func TestDocumentRepositoryDocumentLifecycle(t *testing.T) {
	repo := testDocumentRepository(t)
	ctx := context.Background()

	doc, err := repo.CreateDocument(ctx, CreateDocumentParams{
		OwnerID: "alice",
		Title:   "Tax Return",
		Content: "top secret",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.GetDocumentForActor(ctx, doc.ID, "alice")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !got.CanEdit || got.Document.Title != "Tax Return" {
		t.Fatalf("unexpected get result: %+v", got)
	}

	newTitle := "Updated"
	updated, err := repo.UpdateDocument(ctx, doc.ID, &newTitle, nil)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Title != "Updated" {
		t.Fatalf("unexpected title: %s", updated.Title)
	}

	if err := repo.DeleteDocument(ctx, doc.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := repo.GetDocumentForActor(ctx, doc.ID, "alice"); secure.CodeOf(err) != "DOCUMENT_NOT_FOUND" {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestDocumentRepositoryShareAndConflict(t *testing.T) {
	repo := testDocumentRepository(t)
	ctx := context.Background()

	doc, err := repo.CreateDocument(ctx, CreateDocumentParams{
		OwnerID: "alice",
		Title:   "Plans",
		Content: "v1",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := repo.ShareDocument(ctx, doc.ID, "bob"); err != nil {
		t.Fatalf("share: %v", err)
	}
	if err := repo.ShareDocument(ctx, doc.ID, "bob"); secure.CodeOf(err) != "SHARE_CONFLICT" {
		t.Fatalf("expected share conflict, got %v", err)
	}

	shared, err := repo.ListSharedDocuments(ctx, "bob")
	if err != nil {
		t.Fatalf("list shared: %v", err)
	}
	if len(shared) != 1 || shared[0].ID != doc.ID {
		t.Fatalf("unexpected shared docs: %+v", shared)
	}

	sharedAccess, err := repo.GetDocumentForActor(ctx, doc.ID, "bob")
	if err != nil {
		t.Fatalf("shared access get: %v", err)
	}
	if !sharedAccess.CanEdit || sharedAccess.Document.ID != doc.ID {
		t.Fatalf("unexpected shared access result: %+v", sharedAccess)
	}
}

func TestDocumentRepositoryUniqueTitlePerOwner(t *testing.T) {
	repo := testDocumentRepository(t)
	ctx := context.Background()

	_, err := repo.CreateDocument(ctx, CreateDocumentParams{
		OwnerID: "alice",
		Title:   "Budget",
		Content: "v1",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	_, err = repo.CreateDocument(ctx, CreateDocumentParams{
		OwnerID: "alice",
		Title:   "Budget",
		Content: "v2",
	})
	if secure.CodeOf(err) != "DOCUMENT_CONFLICT" {
		t.Fatalf("expected conflict, got %v", err)
	}
}

func testDocumentRepository(t *testing.T) *DocumentRepository {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	repo, err := NewDocumentRepository(context.Background(), db)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	return repo
}
