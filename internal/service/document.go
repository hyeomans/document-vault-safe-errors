package service

import (
	"context"
	"fmt"
	"strings"

	"document-vault-safe-errors/internal/app"
	"document-vault-safe-errors/internal/domain"
	"document-vault-safe-errors/internal/repository"
)

const (
	maxTitleLength   = 120
	maxContentLength = 4096
)

type DocumentService struct {
	repo documentRepository
}

type documentRepository interface {
	CreateDocument(context.Context, repository.CreateDocumentParams) (domain.Document, error)
	ListOwnedDocuments(context.Context, string) ([]domain.Document, error)
	ListSharedDocuments(context.Context, string) ([]domain.Document, error)
	GetDocumentForActor(context.Context, int64, string) (*repository.GetDocumentForActorResult, error)
	UpdateDocument(context.Context, int64, *string, *string) (domain.Document, error)
	DeleteDocument(context.Context, int64) error
	ShareDocument(context.Context, int64, string) error
}

func NewDocumentService(repo documentRepository) *DocumentService {
	return &DocumentService{repo: repo}
}

func (s *DocumentService) CreateDocument(ctx context.Context, userID, title, content string) (domain.Document, error) {
	if err := validateUser(userID); err != nil {
		return domain.Document{}, err
	}
	title, content, err := validateDocumentInput(title, content)
	if err != nil {
		return domain.Document{}, err
	}

	doc, err := s.repo.CreateDocument(ctx, repository.CreateDocumentParams{
		OwnerID: userID,
		Title:   title,
		Content: content,
	})
	if err != nil {
		return domain.Document{}, err
	}

	return doc, nil
}

func (s *DocumentService) ListOwnedDocuments(ctx context.Context, userID string) ([]domain.Document, error) {
	if err := validateUser(userID); err != nil {
		return nil, err
	}
	docs, err := s.repo.ListOwnedDocuments(ctx, userID)
	if err != nil {
		return nil, err
	}
	return docs, nil
}

func (s *DocumentService) ListSharedDocuments(ctx context.Context, userID string) ([]domain.Document, error) {
	if err := validateUser(userID); err != nil {
		return nil, err
	}
	docs, err := s.repo.ListSharedDocuments(ctx, userID)
	if err != nil {
		return nil, err
	}
	return docs, nil
}

func (s *DocumentService) GetDocument(ctx context.Context, userID string, id int64) (domain.Document, error) {
	if err := validateUser(userID); err != nil {
		return domain.Document{}, err
	}

	result, err := s.repo.GetDocumentForActor(ctx, id, userID)
	if err != nil {
		return domain.Document{}, err
	}
	if !result.CanEdit {
		return domain.Document{}, app.Forbidden(map[string]string{
			"user_id":     userID,
			"document_id": fmt.Sprintf("%d", id),
		})
	}
	return result.Document, nil
}

func (s *DocumentService) UpdateDocument(ctx context.Context, userID string, id int64, title, content *string) (domain.Document, error) {
	if err := validateUser(userID); err != nil {
		return domain.Document{}, err
	}

	doc, err := s.requireOwnedDocument(ctx, userID, id)
	if err != nil {
		return domain.Document{}, err
	}

	var nextTitle *string
	if title != nil {
		trimmed := strings.TrimSpace(*title)
		if trimmed == "" {
			return domain.Document{}, app.InvalidRequest("Document title is required.", map[string]string{"field": "title"})
		}
		if len(trimmed) > maxTitleLength {
			return domain.Document{}, app.InvalidRequest("Document title is too long.", map[string]string{"field": "title"})
		}
		nextTitle = &trimmed
	}
	var nextContent *string
	if content != nil {
		if len(*content) > maxContentLength {
			return domain.Document{}, app.InvalidRequest("Document content is too large.", map[string]string{"field": "content"})
		}
		nextContent = content
	}
	if nextTitle == nil && nextContent == nil {
		return domain.Document{}, app.InvalidRequest("At least one field must be provided.", nil)
	}

	updated, err := s.repo.UpdateDocument(ctx, doc.ID, nextTitle, nextContent)
	if err != nil {
		return domain.Document{}, err
	}
	return updated, nil
}

func (s *DocumentService) DeleteDocument(ctx context.Context, userID string, id int64) error {
	if err := validateUser(userID); err != nil {
		return err
	}

	if _, err := s.requireOwnedDocument(ctx, userID, id); err != nil {
		return err
	}

	if err := s.repo.DeleteDocument(ctx, id); err != nil {
		return err
	}
	return nil
}

func (s *DocumentService) ShareDocument(ctx context.Context, userID string, id int64, recipientUserID string) error {
	if err := validateUser(userID); err != nil {
		return err
	}
	recipientUserID = strings.TrimSpace(recipientUserID)
	if recipientUserID == "" {
		return app.InvalidRequest("Recipient user ID is required.", map[string]string{"field": "recipient_user_id"})
	}
	if recipientUserID == userID {
		return app.InvalidRequest("You cannot share a document with yourself.", map[string]string{"field": "recipient_user_id"})
	}

	if _, err := s.requireOwnedDocument(ctx, userID, id); err != nil {
		return err
	}

	err := s.repo.ShareDocument(ctx, id, recipientUserID)
	if err != nil {
		return err
	}
	return nil
}

func (s *DocumentService) requireOwnedDocument(ctx context.Context, userID string, id int64) (domain.Document, error) {
	result, err := s.repo.GetDocumentForActor(ctx, id, userID)
	if err != nil {
		return domain.Document{}, err
	}
	if !result.CanEdit || result.Document.OwnerID != userID {
		return domain.Document{}, app.Forbidden(map[string]string{
			"document_id": fmt.Sprintf("%d", id),
			"user_id":     userID,
		})
	}
	return result.Document, nil
}

func validateUser(userID string) error {
	if strings.TrimSpace(userID) == "" {
		return app.Unauthenticated(nil)
	}
	return nil
}

func validateDocumentInput(title, content string) (string, string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", "", app.InvalidRequest("Document title is required.", map[string]string{"field": "title"})
	}
	if len(title) > maxTitleLength {
		return "", "", app.InvalidRequest("Document title is too long.", map[string]string{"field": "title"})
	}
	if len(content) > maxContentLength {
		return "", "", app.InvalidRequest("Document content is too large.", map[string]string{"field": "content"})
	}
	return title, content, nil
}
