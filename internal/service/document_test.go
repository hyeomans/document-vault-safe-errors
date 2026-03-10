package service

import (
	"context"
	"testing"

	"document-vault-safe-errors/internal/domain"
	"document-vault-safe-errors/internal/repository"
	"document-vault-safe-errors/internal/secure"
)

type stubRepo struct {
	createDocumentFn func(context.Context, repository.CreateDocumentParams) (domain.Document, error)
	listOwnedFn      func(context.Context, string) ([]domain.Document, error)
	listSharedFn     func(context.Context, string) ([]domain.Document, error)
	getForActorFn    func(context.Context, int64, string) (*repository.GetDocumentForActorResult, error)
	updateDocumentFn func(context.Context, int64, *string, *string) (domain.Document, error)
	deleteDocumentFn func(context.Context, int64) error
	shareDocumentFn  func(context.Context, int64, string) error
}

func (s stubRepo) Init(context.Context) error { return nil }
func (s stubRepo) CreateDocument(ctx context.Context, params repository.CreateDocumentParams) (domain.Document, error) {
	return s.createDocumentFn(ctx, params)
}
func (s stubRepo) ListOwnedDocuments(ctx context.Context, userID string) ([]domain.Document, error) {
	return s.listOwnedFn(ctx, userID)
}
func (s stubRepo) ListSharedDocuments(ctx context.Context, userID string) ([]domain.Document, error) {
	return s.listSharedFn(ctx, userID)
}
func (s stubRepo) GetDocumentForActor(ctx context.Context, id int64, actorID string) (*repository.GetDocumentForActorResult, error) {
	return s.getForActorFn(ctx, id, actorID)
}
func (s stubRepo) UpdateDocument(ctx context.Context, id int64, title, content *string) (domain.Document, error) {
	return s.updateDocumentFn(ctx, id, title, content)
}
func (s stubRepo) DeleteDocument(ctx context.Context, id int64) error {
	return s.deleteDocumentFn(ctx, id)
}
func (s stubRepo) ShareDocument(ctx context.Context, id int64, recipientUserID string) error {
	return s.shareDocumentFn(ctx, id, recipientUserID)
}

func TestCreateDocumentPassesThroughRepositorySafeError(t *testing.T) {
	svc := NewDocumentService(stubRepo{
		createDocumentFn: func(context.Context, repository.CreateDocumentParams) (domain.Document, error) {
			return domain.Document{}, secure.New("DOCUMENT_CONFLICT", "You already have a document with that title.", 409, repository.ErrConflict, nil)
		},
	})

	_, err := svc.CreateDocument(context.Background(), "alice", "Plans", "content")
	if err == nil {
		t.Fatal("expected error")
	}

	safeErr, ok := secure.As(err)
	if !ok {
		t.Fatal("expected safe error")
	}
	if safeErr.Code != "DOCUMENT_CONFLICT" {
		t.Fatalf("unexpected code: %s", safeErr.Code)
	}
}

func TestGetDocumentForbidden(t *testing.T) {
	svc := NewDocumentService(stubRepo{
		getForActorFn: func(context.Context, int64, string) (*repository.GetDocumentForActorResult, error) {
			return &repository.GetDocumentForActorResult{
				Document: domain.Document{ID: 1, OwnerID: "alice"},
				CanEdit:  false,
			}, nil
		},
	})

	_, err := svc.GetDocument(context.Background(), "bob", 1)
	if err == nil {
		t.Fatal("expected error")
	}
	if secure.CodeOf(err) != "FORBIDDEN" {
		t.Fatalf("unexpected code: %s", secure.CodeOf(err))
	}
}

func TestCreateDocumentRequiresUser(t *testing.T) {
	svc := NewDocumentService(stubRepo{})
	_, err := svc.CreateDocument(context.Background(), "", "Plans", "content")
	if err == nil {
		t.Fatal("expected error")
	}
	if secure.CodeOf(err) != "UNAUTHENTICATED" {
		t.Fatalf("unexpected code: %s", secure.CodeOf(err))
	}
}

func TestShareDocumentAlreadyShared(t *testing.T) {
	svc := NewDocumentService(stubRepo{
		getForActorFn: func(context.Context, int64, string) (*repository.GetDocumentForActorResult, error) {
			return &repository.GetDocumentForActorResult{
				Document: domain.Document{ID: 1, OwnerID: "alice"},
				CanEdit:  true,
			}, nil
		},
		shareDocumentFn: func(context.Context, int64, string) error {
			return secure.New("SHARE_CONFLICT", "This document is already shared with that user.", 409, repository.ErrAlreadyShared, nil)
		},
	})

	err := svc.ShareDocument(context.Background(), "alice", 1, "bob")
	if err == nil {
		t.Fatal("expected error")
	}
	if secure.CodeOf(err) != "SHARE_CONFLICT" {
		t.Fatalf("unexpected code: %s", secure.CodeOf(err))
	}
}

func TestListDocumentsInternal(t *testing.T) {
	svc := NewDocumentService(stubRepo{
		listOwnedFn: func(context.Context, string) ([]domain.Document, error) {
			return nil, secure.New("DATABASE_ERROR", "Internal server error.", 500, repository.ErrConflict, nil)
		},
	})

	_, err := svc.ListOwnedDocuments(context.Background(), "alice")
	if err == nil {
		t.Fatal("expected error")
	}
	if secure.CodeOf(err) != "DATABASE_ERROR" {
		t.Fatalf("unexpected code: %s", secure.CodeOf(err))
	}
}
