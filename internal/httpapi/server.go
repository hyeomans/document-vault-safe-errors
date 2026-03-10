package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"document-vault-safe-errors/internal/app"
	"document-vault-safe-errors/internal/domain"
	"document-vault-safe-errors/internal/secure"
	"document-vault-safe-errors/internal/service"
)

type Server struct {
	logger    *slog.Logger
	documents *service.DocumentService
	mux       *http.ServeMux
}

func NewServer(logger *slog.Logger, documents *service.DocumentService) *Server {
	s := &Server{
		logger:    logger,
		documents: documents,
		mux:       http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return withUserAndRequestID(s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /documents", s.wrap(s.handleListDocuments))
	s.mux.HandleFunc("POST /documents", s.wrap(s.handleCreateDocument))
	s.mux.HandleFunc("GET /documents/{id}", s.wrap(s.handleGetDocument))
	s.mux.HandleFunc("PATCH /documents/{id}", s.wrap(s.handleUpdateDocument))
	s.mux.HandleFunc("DELETE /documents/{id}", s.wrap(s.handleDeleteDocument))
	s.mux.HandleFunc("POST /documents/{id}/shares", s.wrap(s.handleShareDocument))
	s.mux.HandleFunc("GET /shared/documents", s.wrap(s.handleListSharedDocuments))
	s.mux.HandleFunc("GET /demo/internal-error", s.wrap(s.handleDemoInternalError))
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type appHandler func(http.ResponseWriter, *http.Request) error

func (s *Server) wrap(next appHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := next(w, r); err != nil {
			s.respondError(w, r, err)
		}
	}
}

func (s *Server) handleCreateDocument(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Title   string `json:"title"`
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		return err
	}

	doc, err := s.documents.CreateDocument(r.Context(), userIDFromContext(r.Context()), req.Title, req.Content)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, doc)
	return nil
}

func (s *Server) handleListDocuments(w http.ResponseWriter, r *http.Request) error {
	docs, err := s.documents.ListOwnedDocuments(r.Context(), userIDFromContext(r.Context()))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, docs)
	return nil
}

func (s *Server) handleListSharedDocuments(w http.ResponseWriter, r *http.Request) error {
	docs, err := s.documents.ListSharedDocuments(r.Context(), userIDFromContext(r.Context()))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, docs)
	return nil
}

func (s *Server) handleGetDocument(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	doc, err := s.documents.GetDocument(r.Context(), userIDFromContext(r.Context()), id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, doc)
	return nil
}

func (s *Server) handleUpdateDocument(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var req struct {
		Title   *string `json:"title"`
		Content *string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		return err
	}
	doc, err := s.documents.UpdateDocument(r.Context(), userIDFromContext(r.Context()), id, req.Title, req.Content)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, doc)
	return nil
}

func (s *Server) handleDeleteDocument(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.documents.DeleteDocument(r.Context(), userIDFromContext(r.Context()), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) handleShareDocument(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var req struct {
		RecipientUserID string `json:"recipient_user_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		return err
	}
	if err := s.documents.ShareDocument(r.Context(), userIDFromContext(r.Context()), id, req.RecipientUserID); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "shared"})
	return nil
}

func (s *Server) handleDemoInternalError(w http.ResponseWriter, r *http.Request) error {
	_ = w
	_ = r
	return app.Internal("Unable to complete the demo request.", errors.New("sqlite driver failed to open /var/folders/demo.db"), map[string]string{
		"operation": "demo_internal_error",
	})
}

func (s *Server) respondError(w http.ResponseWriter, r *http.Request, err error) {
	secure.LogError(r.Context(), s.logger, err,
		slog.String("request_id", requestIDFromContext(r.Context())),
		slog.String("path", r.URL.Path),
		slog.String("method", r.Method),
	)

	status := secure.StatusOf(err)
	writeJSON(w, status, map[string]any{
		"error": map[string]string{
			"code":       secure.CodeOf(err),
			"message":    secure.MessageOf(err),
			"request_id": requestIDFromContext(r.Context()),
		},
	})
}

func decodeJSON(r *http.Request, dst any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return app.InvalidRequest("Request body is invalid JSON.", map[string]string{"reason": "decode_failed"})
	}
	if decoder.More() {
		return app.InvalidRequest("Request body must contain a single JSON object.", nil)
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.PathValue("id"))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, app.InvalidRequest("Document ID must be a positive integer.", map[string]string{"field": "id"})
	}
	return id, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func WriteDocExamples(_ context.Context, _ domain.Document) {}
