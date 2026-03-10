package repository

import (
	"document-vault-safe-errors/internal/domain"
	"errors"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrConflict      = errors.New("conflict")
	ErrAlreadyShared = errors.New("already shared")
)

type CreateDocumentParams struct {
	OwnerID string
	Title   string
	Content string
}

type UpdateDocumentParams struct {
	Title   *string
	Content *string
}

type GetDocumentForActorResult struct {
	Document domain.Document
	CanEdit  bool
}
