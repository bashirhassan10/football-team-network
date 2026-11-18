package verification

import (
	"context"
	"encoding/json"
	"errors"
	"log"
 "os"
 "football-team-network/internal/notifications"
	"net/http"
	"strconv"
	"strings"
	"time"

	"football-team-network/internal/database"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
		log.Printf("verification document storage failure: type=%s size=%d storage=%T error=%v", document.DocumentType, document.SizeBytes, storage, err)
		http.Error(w, "Failed to store document", http.StatusInternalServerError)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		_ = storage.Delete(context.Background(), document.StorageKey)
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	// Only one active review per document type is allowed for a team.
	// Rejected records remain as immutable history and can be resubmitted.
	var activeID int64
	err = conn.QueryRow(
		r.Context(),
		`SELECT id
		 FROM verification_documents
		 WHERE team_id = $1
		   AND document_type = $2
		   AND status IN ('PENDING', 'APPROVED')
		 ORDER BY uploaded_at DESC, id DESC
		 LIMIT 1`,
		document.TeamID,
		document.DocumentType,
	).Scan(&activeID)
	if err == nil {
		_ = storage.Delete(context.Background(), document.StorageKey)
		http.Error(w, "A pending or approved document of this type already exists", http.StatusConflict)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		_ = storage.Delete(context.Background(), document.StorageKey)
		http.Error(w, "Failed to check existing verification document", http.StatusInternalServerError)
		return
	}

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
		// The partial unique index also protects against two concurrent uploads
		// passing the application-level active-document check at the same time.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "uq_verification_documents_active_team_type" {
			http.Error(w, "A pending or approved document of this type already exists", http.StatusConflict)
			return
		}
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

	conn, err := database.ConnectContext(r.Context())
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


func ApproveDocument(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var request struct {
		DocumentID int64  `json:"document_id"`
		ReviewedBy string `json:"reviewed_by"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	request.ReviewedBy = strings.TrimSpace(request.ReviewedBy)
	if request.DocumentID <= 0 || request.ReviewedBy == "" {
		http.Error(w, "document_id and reviewed_by are required", http.StatusBadRequest)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	var response struct {
		ID         int64  `json:"id"`
		TeamID     int    `json:"team_id"`
		Status     string `json:"status"`
		ReviewedAt string `json:"reviewed_at"`
		ReviewedBy string `json:"reviewed_by"`
	}
	var reviewedAt time.Time
	err = conn.QueryRow(r.Context(), `
		UPDATE verification_documents
		SET status = 'APPROVED',
		    rejection_reason = NULL,
		    reviewed_at = NOW(),
		    reviewed_by = $2
		WHERE id = $1
		  AND status = 'PENDING'
		RETURNING id, team_id, status, reviewed_at, reviewed_by
	`, request.DocumentID, request.ReviewedBy).Scan(
		&response.ID,
		&response.TeamID,
		&response.Status,
		&reviewedAt,
		&response.ReviewedBy,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Pending verification document not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Failed to approve verification document", http.StatusInternalServerError)
		return
	}

	response.ReviewedAt = reviewedAt.UTC().Format(time.RFC3339)
 notifyDocumentReview(r.Context(),conn,response.TeamID,request.DocumentID,"APPROVED","")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}


func RejectDocument(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var request struct {
		DocumentID      int64  `json:"document_id"`
		ReviewedBy      string `json:"reviewed_by"`
		RejectionReason string `json:"rejection_reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	request.ReviewedBy = strings.TrimSpace(request.ReviewedBy)
	request.RejectionReason = strings.TrimSpace(request.RejectionReason)
	if request.DocumentID <= 0 || request.ReviewedBy == "" || request.RejectionReason == "" {
		http.Error(w, "document_id, reviewed_by and rejection_reason are required", http.StatusBadRequest)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	var response struct {
		ID              int64  `json:"id"`
		TeamID          int    `json:"team_id"`
		Status          string `json:"status"`
		RejectionReason string `json:"rejection_reason"`
		ReviewedAt      string `json:"reviewed_at"`
		ReviewedBy      string `json:"reviewed_by"`
	}
	var reviewedAt time.Time
	err = conn.QueryRow(r.Context(), `
		UPDATE verification_documents
		SET status = 'REJECTED',
		    rejection_reason = $2,
		    reviewed_at = NOW(),
		    reviewed_by = $3
		WHERE id = $1
		  AND status = 'PENDING'
		RETURNING id, team_id, status, rejection_reason, reviewed_at, reviewed_by
	`, request.DocumentID, request.RejectionReason, request.ReviewedBy).Scan(
		&response.ID,
		&response.TeamID,
		&response.Status,
		&response.RejectionReason,
		&reviewedAt,
		&response.ReviewedBy,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Pending verification document not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Failed to reject verification document", http.StatusInternalServerError)
		return
	}

	response.ReviewedAt = reviewedAt.UTC().Format(time.RFC3339)
 notifyDocumentReview(r.Context(),conn,response.TeamID,request.DocumentID,"REJECTED",request.RejectionReason)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

func ViewDocument(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead { http.Error(w, "Method not allowed", http.StatusMethodNotAllowed); return }
	id, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("document_id")), 10, 64)
	if err != nil || id <= 0 { http.Error(w, "Valid document_id is required", http.StatusBadRequest); return }
	conn, err := database.ConnectContext(r.Context())
	if err != nil { http.Error(w, "Database connection failed", http.StatusInternalServerError); return }
	defer conn.Close(context.Background())
	var key, filename, contentType string
	err = conn.QueryRow(r.Context(), "SELECT storage_key, original_filename, content_type FROM verification_documents WHERE id = $1", id).Scan(&key, &filename, &contentType)
	if errors.Is(err, pgx.ErrNoRows) { http.Error(w, "Verification document not found", http.StatusNotFound); return }
	if err != nil { http.Error(w, "Failed to load verification document", http.StatusInternalServerError); return }
	storage, err := NewStorageFromEnv()
	if err != nil { http.Error(w, "Verification storage is not configured", http.StatusServiceUnavailable); return }
	data, err := storage.Get(r.Context(), key)
	if err != nil { http.Error(w, "Failed to retrieve verification document", http.StatusInternalServerError); return }
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	if r.Method == http.MethodHead { w.WriteHeader(http.StatusOK); return }
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	_ = filename
}


type TeamVerificationDocument struct {
	ID               int64   `json:"id"`
	DocumentType     string  `json:"document_type"`
	OriginalFilename string  `json:"original_filename"`
	Status           string  `json:"status"`
	RejectionReason  *string `json:"rejection_reason,omitempty"`
	UploadedAt       string  `json:"uploaded_at"`
}

type TeamVerificationStatusResponse struct {
	TeamID        int                        `json:"team_id"`
	OverallStatus string                     `json:"overall_status"`
	Documents     []TeamVerificationDocument `json:"documents"`
}

func GetTeamVerificationStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	teamID, err := AuthenticatedTeamID(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	rows, err := conn.Query(r.Context(),
		"SELECT id, document_type, original_filename, status, rejection_reason, uploaded_at FROM verification_documents WHERE team_id = $1 ORDER BY uploaded_at DESC, id DESC",
		teamID,
	)
	if err != nil {
		http.Error(w, "Failed to load verification status", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	response := TeamVerificationStatusResponse{
		TeamID:        teamID,
		OverallStatus: "NOT_SUBMITTED",
		Documents:     make([]TeamVerificationDocument, 0),
	}

	hasPending := false
	hasApproved := false
	hasRejected := false
	seenTypes := make(map[string]bool)

	for rows.Next() {
		var document TeamVerificationDocument
		var uploadedAt time.Time
		if err := rows.Scan(&document.ID, &document.DocumentType, &document.OriginalFilename, &document.Status, &document.RejectionReason, &uploadedAt); err != nil {
			http.Error(w, "Failed to read verification status", http.StatusInternalServerError)
			return
		}
		document.UploadedAt = uploadedAt.UTC().Format(time.RFC3339)
		response.Documents = append(response.Documents, document)

		// Documents are ordered newest first. Only the latest attempt for each
		// document type contributes to the current overall verification status;
		// older rejected attempts remain in Documents as audit history.
		if !seenTypes[document.DocumentType] {
			seenTypes[document.DocumentType] = true
			switch document.Status {
			case "PENDING":
				hasPending = true
			case "APPROVED":
				hasApproved = true
			case "REJECTED":
				hasRejected = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Failed to read verification status", http.StatusInternalServerError)
		return
	}

	switch {
	case hasPending:
		response.OverallStatus = "PENDING"
	case hasRejected:
		response.OverallStatus = "REJECTED"
	case hasApproved:
		response.OverallStatus = "APPROVED"
	}

	// Document review is not the same as team verification. Match requests
	// authorize against teams.verification_status, so the status endpoint must
	// never describe a team as APPROVED until its team record is VERIFIED.
	if response.OverallStatus == "APPROVED" {
		var teamStatus string
		err := conn.QueryRow(r.Context(), "SELECT verification_status FROM teams WHERE id = $1", teamID).Scan(&teamStatus)
		if err != nil {
			http.Error(w, "Failed to load team verification status", http.StatusInternalServerError)
			return
		}
		if teamStatus != "VERIFIED" {
			response.OverallStatus = teamStatus
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

// notifyDocumentReview is opt-in and restricted to a designated staging test inbox.
// Email failures never undo an already committed document review.
func notifyDocumentReview(ctx context.Context, conn *pgx.Conn, teamID int, documentID int64, status, reason string) {
 if os.Getenv("NOTIFICATION_EMAILS_ENABLED") != "true" {return}
 var teamEmail, docType string
 err := conn.QueryRow(ctx,`SELECT t.email, d.document_type FROM teams t JOIN verification_documents d ON d.team_id=t.id WHERE t.id=$1 AND d.id=$2`,teamID,documentID).Scan(&teamEmail,&docType)
 if err!=nil {log.Printf("document notification lookup failed: %v",err);return}
 recipient:=notifications.Recipient(teamEmail)
 body:=notifications.DocumentReviewBody(docType,status,reason)
 emailCtx,cancel:=context.WithTimeout(context.Background(),8*time.Second);defer cancel()
 if err:=notifications.FromEnv().Send(emailCtx,recipient,notifications.DocumentReviewSubject(status),body);err!=nil{log.Printf("document notification send failed: %v",err)}
}
