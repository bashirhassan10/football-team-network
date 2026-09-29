package verification

import (
	"context"
	"encoding/json"
	"log"
	"net/http"

	"football-team-network/internal/database"
)

type DocumentResponse struct {
	ID               int64  `json:"id"`
	TeamID           int    `json:"team_id"`
	DocumentType     string `json:"document_type"`
	OriginalFilename string `json:"original_filename"`
	ContentType      string `json:"content_type"`
	SizeBytes        int64  `json:"size_bytes"`
	Status           string `json:"status"`
}

func UploadDocument(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	document, err := ValidateUpload(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	storage, err := NewStorageFromEnv()
	if err != nil {
		log.Printf("verification storage configuration error: %v", err)
		http.Error(w, "Verification storage is not configured", http.StatusServiceUnavailable)
		return
	}
	if err := storage.Put(r.Context(), document); err != nil {
		http.Error(w, "Failed to store document", http.StatusInternalServerError)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		_ = storage.Delete(context.Background(), document.StorageKey)
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	var response DocumentResponse
	err = conn.QueryRow(
		r.Context(),
		`INSERT INTO verification_documents
		(team_id, document_type, storage_key, original_filename, content_type, size_bytes, sha256)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, team_id, document_type, original_filename, content_type, size_bytes, status`,
		document.TeamID,
		document.DocumentType,
		document.StorageKey,
		document.OriginalFilename,
		document.ContentType,
		document.SizeBytes,
		document.SHA256,
	).Scan(
		&response.ID,
		&response.TeamID,
		&response.DocumentType,
		&response.OriginalFilename,
		&response.ContentType,
		&response.SizeBytes,
		&response.Status,
	)
	if err != nil {
		_ = storage.Delete(context.Background(), document.StorageKey)
		http.Error(w, "Failed to save document metadata", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(response)
}
