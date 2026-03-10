package main

import (
	"context"
	"database/sql"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"document-vault-safe-errors/internal/httpapi"
	"document-vault-safe-errors/internal/repository"
	"document-vault-safe-errors/internal/service"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	dbPath := os.Getenv("DOCUMENT_VAULT_DB")
	if dbPath == "" {
		dbPath = "document_vault.db"
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	repo, err := repository.NewDocumentRepository(ctx, db)
	if err != nil {
		log.Fatalf("init database: %v", err)
	}

	server := httpapi.NewServer(logger, service.NewDocumentService(repo))

	addr := ":8080"
	logger.Info("starting document vault API", slog.String("addr", addr), slog.String("db_path", dbPath))
	if err := http.ListenAndServe(addr, server.Handler()); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
