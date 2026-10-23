package teams

import (
	"context"
	"encoding/json"
	"net/http"

	"football-team-network/internal/database"
)

// SubmitForReviewWithPayment starts a new verification review with one unused
// successful payment. A team rejected in the same review cycle may resubmit
// within its existing seven-day deadline without paying again.
func SubmitForReviewWithPayment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request struct {
		TeamID int `json:"team_id"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if request.TeamID <= 0 {
		http.Error(w, "Team ID is required", http.StatusBadRequest)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	tx, err := conn.Begin(r.Context())
	if err != nil {
		http.Error(w, "Failed to start review transaction", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())

	// Lock the team row first so concurrent review submissions for the same team
	// cannot create two review transitions.
	var verificationStatus string
	var canResubmit bool
	err = tx.QueryRow(
		r.Context(),
		`SELECT verification_status,
		        verification_status = 'REJECTED'
		        AND resubmit_deadline IS NOT NULL
		        AND resubmit_deadline >= NOW()
		 FROM teams
		 WHERE id = $1
		 FOR UPDATE`,
		request.TeamID,
	).Scan(&verificationStatus, &canResubmit)
	if err != nil {
		http.Error(w, "Team not found", http.StatusBadRequest)
		return
	}

	// A team can enter admin review only after its required current verification
	// documents are present and approved. The latest attempt for each type wins.
	var approvedRequiredDocuments bool
	err = tx.QueryRow(
		r.Context(),
		`WITH latest AS (
			SELECT DISTINCT ON (document_type) document_type, status
			FROM verification_documents
			WHERE team_id = $1
			  AND document_type IN ('REGISTRATION', 'TEAM_ID', 'OWNER_ID')
			ORDER BY document_type, uploaded_at DESC, id DESC
		)
		SELECT COUNT(*) = 3 AND BOOL_AND(status = 'APPROVED')
		FROM latest`,
		request.TeamID,
	).Scan(&approvedRequiredDocuments)
	if err != nil {
		http.Error(w, "Failed to check verification documents", http.StatusInternalServerError)
		return
	}
	if !eligibleForNewReview(approvedRequiredDocuments, true) {
		http.Error(w, "REGISTRATION, TEAM_ID and OWNER_ID documents must all be approved before review submission", http.StatusBadRequest)
		return
	}

	// A rejection resubmission belongs to the already-paid review cycle, so it
	// must not consume a second payment during the seven-day correction window.
	if canResubmit {
		result, err := tx.Exec(
			r.Context(),
			`UPDATE teams
			 SET verification_status = 'PENDING_REVIEW',
			     rejection_reason = NULL,
			     rejected_at = NULL,
			     resubmit_deadline = NULL
			 WHERE id = $1
			   AND verification_status = 'REJECTED'`,
			request.TeamID,
		)
		if err != nil || result.RowsAffected() != 1 {
			http.Error(w, "Failed to resubmit team for review", http.StatusInternalServerError)
			return
		}

		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, "Failed to complete review resubmission", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Team resubmitted for review successfully",
		})
		return
	}

	if verificationStatus != "UNVERIFIED" {
		http.Error(w, "Team cannot start a new verification review from its current status", http.StatusBadRequest)
		return
	}

	// A new review cycle requires exactly one successful payment that has never
	// been consumed by a previous review cycle.
	var paymentID int
	err = tx.QueryRow(
		r.Context(),
		`SELECT id
		 FROM payments
		 WHERE team_id = $1
		   AND status = 'SUCCESS'
		   AND review_consumed_at IS NULL
		 ORDER BY paid_at DESC NULLS LAST, created_at DESC, id DESC
		 LIMIT 1
		 FOR UPDATE`,
		request.TeamID,
	).Scan(&paymentID)
	if err != nil {
		http.Error(w, "A new successful unused payment is required before verification review", http.StatusBadRequest)
		return
	}

	result, err := tx.Exec(
		r.Context(),
		`UPDATE teams
		 SET verification_status = 'PENDING_REVIEW',
		     approved_at = NULL,
		     expiry_date = NULL,
		     rejection_reason = NULL,
		     rejected_at = NULL,
		     resubmit_deadline = NULL
		 WHERE id = $1
		   AND verification_status = 'UNVERIFIED'`,
		request.TeamID,
	)
	if err != nil || result.RowsAffected() != 1 {
		http.Error(w, "Failed to submit team for review", http.StatusInternalServerError)
		return
	}

	result, err = tx.Exec(
		r.Context(),
		`UPDATE payments
		 SET review_consumed_at = NOW()
		 WHERE id = $1
		   AND team_id = $2
		   AND status = 'SUCCESS'
		   AND review_consumed_at IS NULL`,
		paymentID,
		request.TeamID,
	)
	if err != nil || result.RowsAffected() != 1 {
		http.Error(w, "Failed to consume verification payment", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		http.Error(w, "Failed to complete review submission", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Team submitted for review successfully",
	})
}

// eligibleForNewReview is a pure guard for isolated contract tests.
// The live handler also verifies the successful payment exists and is unused
// inside the database transaction before changing verification status.
func eligibleForNewReview(documentsApproved, hasSuccessfulUnusedPayment bool) bool {
 return documentsApproved && hasSuccessfulUnusedPayment
}
