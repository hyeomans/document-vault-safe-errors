package repository

import (
	"context"
	"database/sql"
	"document-vault-safe-errors/internal/domain"
	"document-vault-safe-errors/internal/secure"
	"errors"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type DocumentRepository struct {
	db *sql.DB
}

func NewDocumentRepository(ctx context.Context, db *sql.DB) (*DocumentRepository, error) {
	repo := &DocumentRepository{db: db}
	if err := repo.init(ctx); err != nil {
		return nil, err
	}
	return repo, nil
}

func (r *DocumentRepository) init(ctx context.Context) error {
	const schema = `
	PRAGMA foreign_keys = ON;
	CREATE TABLE IF NOT EXISTS documents (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		owner_id TEXT NOT NULL,
		title TEXT NOT NULL,
		content TEXT NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(owner_id, title)
	);
	CREATE TABLE IF NOT EXISTS document_shares (
		document_id INTEGER NOT NULL,
		recipient_user_id TEXT NOT NULL,
		created_at TEXT NOT NULL,
		PRIMARY KEY (document_id, recipient_user_id),
		FOREIGN KEY (document_id) REFERENCES documents(id) ON DELETE CASCADE
	);`

	_, err := r.db.ExecContext(ctx, schema)
	return err
}

func (r *DocumentRepository) CreateDocument(ctx context.Context, params CreateDocumentParams) (domain.Document, error) {
	now := time.Now().UTC()
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO documents(owner_id, title, content, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		params.OwnerID, params.Title, params.Content, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano),
	)
	if err != nil {
		return domain.Document{}, mapCreateDocumentError(err, params.OwnerID, params.Title)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return domain.Document{}, err
	}

	return r.getDocumentByID(ctx, id)
}

func (r *DocumentRepository) ListOwnedDocuments(ctx context.Context, ownerID string) ([]domain.Document, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, owner_id, title, content, created_at, updated_at FROM documents WHERE owner_id = ?`,
		ownerID,
	)
	if err != nil {
		return nil, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
			"owner_id": ownerID,
		})
	}
	defer rows.Close()

	var docs []domain.Document
	for rows.Next() {
		var doc domain.Document
		var createdAt string
		var updatedAt string
		if err := rows.Scan(&doc.ID, &doc.OwnerID, &doc.Title, &doc.Content, &createdAt, &updatedAt); err != nil {
			return nil, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
				"owner_id": ownerID,
			})
		}
		doc.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
		if err != nil {
			return nil, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
				"owner_id": ownerID,
			})
		}
		doc.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
		if err != nil {
			return nil, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
				"owner_id": ownerID,
			})
		}
		docs = append(docs, doc)
	}
	if err := rows.Err(); err != nil {
		return nil, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
			"owner_id": ownerID,
		})
	}

	return docs, nil
}

func (r *DocumentRepository) ListSharedDocuments(ctx context.Context, userID string) ([]domain.Document, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT d.id, d.owner_id, d.title, d.content, d.created_at, d.updated_at
		FROM documents d
		INNER JOIN document_shares s ON d.id = s.document_id
		WHERE s.recipient_user_id = ?`,
		userID,
	)
	if err != nil {
		return nil, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
			"user_id": userID,
		})
	}
	defer rows.Close()

	return scanSecureDocuments(rows)
}

func (r *DocumentRepository) GetDocumentForActor(ctx context.Context, id int64, actorID string) (*GetDocumentForActorResult, error) {
	doc, err := r.getDocumentByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if doc.OwnerID == actorID {
		return &GetDocumentForActorResult{Document: doc, CanEdit: true}, nil
	}

	var count int
	err = r.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM document_shares WHERE document_id = ? AND recipient_user_id = ?`,
		id, actorID,
	).Scan(&count)
	if err != nil {
		return nil, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
			"document_id": strconv.FormatInt(id, 10),
			"user_id":     actorID,
		})
	}

	return &GetDocumentForActorResult{Document: doc, CanEdit: count > 0}, nil
}

func (r *DocumentRepository) UpdateDocument(ctx context.Context, id int64, title, content *string) (domain.Document, error) {
	setClauses := []string{}
	args := []interface{}{}
	if title != nil {
		setClauses = append(setClauses, "title = ?")
		args = append(args, *title)
	}
	if content != nil {
		setClauses = append(setClauses, "content = ?")
		args = append(args, *content)
	}
	if len(setClauses) == 0 {
		return r.getDocumentByID(ctx, id)
	}

	setClauses = append(setClauses, "updated_at = ?")
	now := time.Now().UTC()
	args = append(args, now.Format(time.RFC3339Nano))
	args = append(args, id)

	query := `UPDATE documents SET ` + strings.Join(setClauses, ", ") + ` WHERE id = ?`
	_, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return domain.Document{}, mapUpdateDocumentError(err, id)
	}

	return r.getDocumentByID(ctx, id)
}

func (r *DocumentRepository) ShareDocument(ctx context.Context, documentID int64, recipientUserID string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO document_shares(document_id, recipient_user_id, created_at) VALUES (?, ?, ?)`,
		documentID, recipientUserID, time.Now().UTC().Format(time.RFC3339Nano),
	)
	return mapShareDocumentError(err, documentID, recipientUserID)
}

func (r *DocumentRepository) DeleteDocument(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM documents WHERE id = ?`, id)
	if err != nil {
		return secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
			"document_id": strconv.FormatInt(id, 10),
		})
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return secure.New("DOCUMENT_NOT_FOUND", "Document not found.", 404, nil, map[string]string{
			"document_id": strconv.FormatInt(id, 10),
		})
	}
	return nil
}

func (r *DocumentRepository) getDocumentByID(ctx context.Context, id int64) (domain.Document, error) {
	var (
		doc       domain.Document
		createdAt string
		updatedAt string
	)

	err := r.db.QueryRowContext(ctx,
		`SELECT id, owner_id, title, content, created_at, updated_at FROM documents WHERE id = ?`,
		id,
	).Scan(&doc.ID, &doc.OwnerID, &doc.Title, &doc.Content, &createdAt, &updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Document{}, secure.New("DOCUMENT_NOT_FOUND", "Document not found.", 404, err, map[string]string{
				"document_id": strconv.FormatInt(id, 10),
			})
		}
		return domain.Document{}, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
			"document_id": strconv.FormatInt(id, 10),
		})
	}

	doc.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return domain.Document{}, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
			"document_id": strconv.FormatInt(id, 10),
		})
	}
	doc.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return domain.Document{}, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
			"document_id": strconv.FormatInt(id, 10),
		})
	}
	return doc, nil
}

func mapCreateDocumentError(err error, ownerID, title string) error {
	if err == nil {
		return nil
	}

	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "unique constraint failed") || strings.Contains(msg, "constraint failed") {
		return secure.New("DOCUMENT_CONFLICT", "You already have a document with that title.", 409, ErrConflict, map[string]string{
			"owner_id": ownerID,
			"title":    title,
		})
	}

	return secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
		"owner_id": ownerID,
	})
}

func mapUpdateDocumentError(err error, documentID int64) error {
	if err == nil {
		return nil
	}

	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "unique constraint failed") || strings.Contains(msg, "constraint failed") {
		return secure.New("DOCUMENT_CONFLICT", "You already have a document with that title.", 409, ErrConflict, map[string]string{
			"document_id": strconv.FormatInt(documentID, 10),
		})
	}

	return secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
		"document_id": strconv.FormatInt(documentID, 10),
	})
}

func mapShareDocumentError(err error, documentID int64, recipientUserID string) error {
	if err == nil {
		return nil
	}

	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "unique constraint failed") || strings.Contains(msg, "constraint failed") {
		return secure.New("SHARE_CONFLICT", "This document is already shared with that user.", 409, ErrAlreadyShared, map[string]string{
			"document_id":       strconv.FormatInt(documentID, 10),
			"recipient_user_id": recipientUserID,
		})
	}

	return secure.New("DATABASE_ERROR", "Internal server error.", 500, err, map[string]string{
		"document_id":       strconv.FormatInt(documentID, 10),
		"recipient_user_id": recipientUserID,
	})
}

func scanSecureDocuments(rows *sql.Rows) ([]domain.Document, error) {
	var docs []domain.Document
	for rows.Next() {
		var (
			doc       domain.Document
			createdAt string
			updatedAt string
		)

		if err := rows.Scan(&doc.ID, &doc.OwnerID, &doc.Title, &doc.Content, &createdAt, &updatedAt); err != nil {
			return nil, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, nil)
		}
		var err error
		doc.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
		if err != nil {
			return nil, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, nil)
		}
		doc.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
		if err != nil {
			return nil, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, nil)
		}
		docs = append(docs, doc)
	}

	if err := rows.Err(); err != nil {
		return nil, secure.New("DATABASE_ERROR", "Internal server error.", 500, err, nil)
	}

	return docs, nil
}
