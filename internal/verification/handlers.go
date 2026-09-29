package verification

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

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


type AdminDocumentResponse struct {
	ID               int64   `json:"id"`
	TeamID           int     `json:"team_id"`
	DocumentType     string  `json:"document_type"`
	OriginalFilename string  `json:"original_filename"`
	ContentType      string  `json:"content_type"`
	SizeBytes        int64   `json:"size_bytes"`
	Status           string  `json:"status"`
	UploadedAt       string  `json:"uploaded_at"`
}

func ListDocuments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	status := r.URL.Query().Get("status")
	if status == "" {
		status = "PENDING"
	}
	if status != "PENDING" && status != "APPROVED" && status != "REJECTED" {
		http.Error(w, "Invalid status", http.StatusBadRequest)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	rows, err := conn.Query(r.Context(), `
		SELECT id, team_id, document_type, original_filename, content_type,
		       size_bytes, status, uploaded_at
		FROM verification_documents
		WHERE status = $1
		ORDER BY uploaded_at ASC, id ASC
	`, status)
	if err != nil {
		http.Error(w, "Failed to load verification documents", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	documents := make([]AdminDocumentResponse, 0)
	for rows.Next() {
		var document AdminDocumentResponse
		var uploadedAt time.Time
		if err := rows.Scan(
			&document.ID,
			&document.TeamID,
			&document.DocumentType,
			&document.OriginalFilename,
			&document.ContentType,
			&document.SizeBytes,
			&document.Status,
			&uploadedAt,
		); err != nil {
			http.Error(w, "Failed to read verification documents", http.StatusInternalServerError)
			return
		}
		document.UploadedAt = uploadedAt.UTC().Format(time.RFC3339)
		documents = append(documents, document)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Failed to read verification documents", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(documents)
}
