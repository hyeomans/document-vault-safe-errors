package app

import (
	"errors"
	"fmt"
	"net/http"

	"document-vault-safe-errors/internal/secure"
)

var (
	ErrValidation       = errors.New("validation failed")
	ErrUnauthenticated  = errors.New("unauthenticated")
	ErrForbidden        = errors.New("forbidden")
	ErrDocumentNotFound = errors.New("document not found")
	ErrDocumentConflict = errors.New("document conflict")
	ErrShareConflict    = errors.New("share conflict")
)

func InvalidRequest(msg string, metadata map[string]string) error {
	return secure.New("INVALID_REQUEST", msg, http.StatusBadRequest, ErrValidation, metadata)
}

func Unauthenticated(metadata map[string]string) error {
	return secure.New("UNAUTHENTICATED", "Authentication is required.", http.StatusUnauthorized, ErrUnauthenticated, metadata)
}

func Forbidden(metadata map[string]string) error {
	return secure.New("FORBIDDEN", "You do not have access to this document.", http.StatusForbidden, ErrForbidden, metadata)
}

func DocumentNotFound(id int64) error {
	return secure.New("DOCUMENT_NOT_FOUND", "Document not found.", http.StatusNotFound, ErrDocumentNotFound, map[string]string{
		"document_id": fmt.Sprintf("%d", id),
	})
}

func DocumentConflict(msg string, internal error, metadata map[string]string) error {
	return secure.New("DOCUMENT_CONFLICT", msg, http.StatusConflict, internal, metadata)
}

func ShareConflict(msg string, internal error, metadata map[string]string) error {
	return secure.New("SHARE_CONFLICT", msg, http.StatusConflict, internal, metadata)
}

func Internal(msg string, internal error, metadata map[string]string) error {
	if msg == "" {
		msg = "Something went wrong."
	}
	return secure.New("INTERNAL", msg, http.StatusInternalServerError, internal, metadata)
}
