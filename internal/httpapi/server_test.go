package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"document-vault-safe-errors/internal/domain"
	"document-vault-safe-errors/internal/repository"
	"document-vault-safe-errors/internal/service"

	_ "modernc.org/sqlite"
)

func TestServerErrorEnvelopeAndNoLeak(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	srv := NewServer(logger, service.NewDocumentService(failingRepo{}))

	req := httptest.NewRequest(http.MethodGet, "/documents", nil)
	req.Header.Set("X-User-ID", "alice")
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("unexpected status: %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "driver exploded") {
		t.Fatalf("response leaked internal error: %s", body)
	}
	if !strings.Contains(body, "\"code\":\"INTERNAL\"") {
		t.Fatalf("missing internal code: %s", body)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("missing request id header")
	}
	if !strings.Contains(body, "\"request_id\":\"req-") {
		t.Fatalf("missing request id in body: %s", body)
	}
	if !strings.Contains(logs.String(), "unexpected EOF") {
		t.Fatalf("expected internal cause in logs: %s", logs.String())
	}
}

func TestServerCreateAndForbiddenFlow(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	repo, err := repository.NewDocumentRepository(context.Background(), testDB(t))
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	srv := NewServer(logger, service.NewDocumentService(repo))

	createReq := httptest.NewRequest(http.MethodPost, "/documents", strings.NewReader(`{"title":"Plans","content":"private"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("X-User-ID", "alice")
	createRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("unexpected create status: %d body=%s", createRec.Code, createRec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "/documents/1", nil)
	getReq.Header.Set("X-User-ID", "bob")
	getRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusForbidden {
		t.Fatalf("unexpected get status: %d body=%s", getRec.Code, getRec.Body.String())
	}
	if !strings.Contains(getRec.Body.String(), "\"code\":\"FORBIDDEN\"") {
		t.Fatalf("unexpected body: %s", getRec.Body.String())
	}
}

func TestServerDemoInternalRoute(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	srv := NewServer(logger, service.NewDocumentService(failingRepo{}))

	req := httptest.NewRequest(http.MethodGet, "/demo/internal-error", nil)
	req.Header.Set("X-User-ID", "alice")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("unexpected status: %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "/var/folders/demo.db") {
		t.Fatalf("response leaked internals: %s", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "/var/folders/demo.db") {
		t.Fatalf("expected internal detail in logs: %s", logs.String())
	}
}

type failingRepo struct{}

func (failingRepo) Init(context.Context) error { return nil }
func (failingRepo) CreateDocument(context.Context, repository.CreateDocumentParams) (domain.Document, error) {
	return domain.Document{}, nil
}
func (failingRepo) ListOwnedDocuments(context.Context, string) ([]domain.Document, error) {
	return nil, io.ErrUnexpectedEOF
}
func (failingRepo) ListSharedDocuments(context.Context, string) ([]domain.Document, error) {
	return nil, io.ErrUnexpectedEOF
}
func (failingRepo) GetDocumentForActor(context.Context, int64, string) (*repository.GetDocumentForActorResult, error) {
	return nil, io.ErrUnexpectedEOF
}
func (failingRepo) UpdateDocument(context.Context, int64, *string, *string) (domain.Document, error) {
	return domain.Document{}, io.ErrUnexpectedEOF
}

func (failingRepo) DeleteDocument(context.Context, int64) error        { return nil }
func (failingRepo) ShareDocument(context.Context, int64, string) error { return nil }

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

var _ = io.EOF
