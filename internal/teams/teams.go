package teams

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"football-team-network/internal/auth"
	"football-team-network/internal/database"
)

type Team struct {
	ID                 int        `json:"id"`
	TeamName           string     `json:"team_name"`
	Category           string     `json:"category"`
	ContactName        string     `json:"contact_name"`
	Phone              string     `json:"phone"`
	Email              string     `json:"email"`
	Password           string     `json:"password"`
	PitchAddress       string     `json:"pitch_address"`
	VerificationStatus string     `json:"verification_status"`
	StateID            int        `json:"state_id"`
	LGAID              int        `json:"lga_id"`
	ApprovedAt         *time.Time `json:"approved_at"`
	ExpiryDate         *time.Time `json:"expiry_date"`
	RejectionReason    *string    `json:"rejection_reason"`
	RejectedAt         *time.Time `json:"rejected_at"`
	ResubmitDeadline   *time.Time `json:"resubmit_deadline"`
}

// TeamDirectory contains only information safe for the team directory.
type TeamDirectory struct {
	ID                 int    `json:"id"`
	TeamName           string `json:"team_name"`
	Category           string `json:"category"`
	PitchAddress       string `json:"pitch_address"`
	VerificationStatus string `json:"verification_status"`
	StateID            int    `json:"state_id"`
	LGAID              int    `json:"lga_id"`
}

// GetTeams returns verified teams and supports directory filters.
func GetTeams(w http.ResponseWriter, r *http.Request) {
	stateID := r.URL.Query().Get("state_id")
	lgaID := r.URL.Query().Get("lga_id")
	category := r.URL.Query().Get("category")

	query := `
		SELECT
			id,
			team_name,
			category,
			pitch_address,
			verification_status,
			state_id,
			lga_id
		FROM teams
		WHERE verification_status = 'VERIFIED'
		AND expiry_date IS NOT NULL
		AND expiry_date > NOW()
	`

	args := []interface{}{}
	argNumber := 1

	if stateID != "" {
		id, err := strconv.Atoi(stateID)
		if err != nil || id <= 0 {
			http.Error(w, "Invalid state ID", http.StatusBadRequest)
			return
		}

		query += " AND state_id = $" + strconv.Itoa(argNumber)
		args = append(args, id)
		argNumber++
	}

	if lgaID != "" {
		id, err := strconv.Atoi(lgaID)
		if err != nil || id <= 0 {
			http.Error(w, "Invalid LGA ID", http.StatusBadRequest)
			return
		}

		query += " AND lga_id = $" + strconv.Itoa(argNumber)
		args = append(args, id)
		argNumber++
	}

	if category != "" {
		if category != "Academy" && category != "Normal Team" {
			http.Error(
				w,
				"Category must be Academy or Normal Team",
				http.StatusBadRequest,
			)
			return
		}

		query += " AND category = $" + strconv.Itoa(argNumber)
		args = append(args, category)
		argNumber++
	}

	query += " ORDER BY team_name"

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(
			w,
			"Database connection failed",
			http.StatusInternalServerError,
		)
		return
	}
	defer conn.Close(context.Background())

	rows, err := conn.Query(
		r.Context(),
		query,
		args...,
	)
	if err != nil {
		http.Error(
			w,
			"Failed to get teams",
			http.StatusInternalServerError,
		)
		return
	}
	defer rows.Close()

	teams := []TeamDirectory{}

	for rows.Next() {
		var team TeamDirectory

		err := rows.Scan(
			&team.ID,
			&team.TeamName,
			&team.Category,
			&team.PitchAddress,
			&team.VerificationStatus,
			&team.StateID,
			&team.LGAID,
		)
		if err != nil {
			http.Error(
				w,
				"Failed to read team",
				http.StatusInternalServerError,
			)
			return
		}

		teams = append(teams, team)
	}

	if err := rows.Err(); err != nil {
		http.Error(
			w,
			"Failed to read teams",
			http.StatusInternalServerError,
		)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(teams)
}

func CreateTeam(w http.ResponseWriter, r *http.Request) {
	var team Team

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	err := json.NewDecoder(r.Body).Decode(&team)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	team.TeamName = strings.TrimSpace(team.TeamName)
	team.ContactName = strings.TrimSpace(team.ContactName)
	team.Phone = strings.TrimSpace(team.Phone)
	team.Email = strings.TrimSpace(team.Email)
	team.PitchAddress = strings.TrimSpace(team.PitchAddress)

	if team.TeamName == "" {
		http.Error(w, "Team name is required", http.StatusBadRequest)
		return
	}

	if team.Category != "Academy" && team.Category != "Normal Team" {
		http.Error(
			w,
			"Category must be Academy or Normal Team",
			http.StatusBadRequest,
		)
		return
	}

	if team.ContactName == "" {
		http.Error(w, "Contact name is required", http.StatusBadRequest)
		return
	}

	if team.Phone == "" {
		http.Error(w, "Phone number is required", http.StatusBadRequest)
		return
	}

	if team.Email == "" {
		http.Error(w, "Email is required", http.StatusBadRequest)
		return
	}

	if team.Password == "" {
		http.Error(w, "Password is required", http.StatusBadRequest)
		return
	}

	if len(team.Password) < 8 {
		http.Error(
			w,
			"Password must be at least 8 characters",
			http.StatusBadRequest,
		)
		return
	}

	if team.PitchAddress == "" {
		http.Error(w, "Pitch address is required", http.StatusBadRequest)
		return
	}

	if team.StateID <= 0 {
		http.Error(w, "State is required", http.StatusBadRequest)
		return
	}

	if team.LGAID <= 0 {
		http.Error(w, "LGA is required", http.StatusBadRequest)
		return
	}

	hashedPassword, err := auth.HashPassword(team.Password)
	if err != nil {
		http.Error(
			w,
			"Failed to secure password",
			http.StatusInternalServerError,
		)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(
			w,
			"Database connection failed",
			http.StatusInternalServerError,
		)
		return
	}
	defer conn.Close(context.Background())

	var lgaExists bool

	err = conn.QueryRow(
		r.Context(),
		`SELECT EXISTS(
			SELECT 1
			FROM lgas
			WHERE id = $1
			AND state_id = $2
		)`,
		team.LGAID,
		team.StateID,
	).Scan(&lgaExists)

	if err != nil {
		http.Error(
			w,
			"Failed to validate LGA",
			http.StatusInternalServerError,
		)
		return
	}

	if !lgaExists {
		http.Error(
			w,
			"LGA does not belong to selected state",
			http.StatusBadRequest,
		)
		return
	}

	_, err = conn.Exec(
		r.Context(),
		`INSERT INTO teams (
			team_name,
			category,
			contact_name,
			phone,
			email,
			password_hash,
			pitch_address,
			state_id,
			lga_id
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		team.TeamName,
		team.Category,
		team.ContactName,
		team.Phone,
		team.Email,
		hashedPassword,
		team.PitchAddress,
		team.StateID,
		team.LGAID,
	)

	if err != nil {
		http.Error(
			w,
			"Failed to create team",
			http.StatusInternalServerError,
		)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Team created successfully",
	})
}

func SubmitForReview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(
			w,
			"Method not allowed",
			http.StatusMethodNotAllowed,
		)
		return
	}

	var request struct {
		TeamID int `json:"team_id"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(
			w,
			"Invalid request body",
			http.StatusBadRequest,
		)
		return
	}

	if request.TeamID <= 0 {
		http.Error(
			w,
			"Team ID is required",
			http.StatusBadRequest,
		)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(
			w,
			"Database connection failed",
			http.StatusInternalServerError,
		)
		return
	}
	defer conn.Close(context.Background())

	var hasSuccessfulPayment bool

	err = conn.QueryRow(
		r.Context(),
		`SELECT EXISTS(
			SELECT 1
			FROM payments
			WHERE team_id = $1
			AND status = 'SUCCESS'
		)`,
		request.TeamID,
	).Scan(&hasSuccessfulPayment)

	if err != nil {
		http.Error(
			w,
			"Failed to check payment",
			http.StatusInternalServerError,
		)
		return
	}

	if !hasSuccessfulPayment {
		http.Error(
			w,
			"Successful payment is required before verification review",
			http.StatusBadRequest,
		)
		return
	}

	result, err := conn.Exec(
		r.Context(),
		`UPDATE teams
		SET verification_status = 'PENDING_REVIEW',
			approved_at = NULL,
			expiry_date = NULL,
			rejection_reason = NULL,
			rejected_at = NULL,
			resubmit_deadline = NULL
		WHERE id = $1
		AND (
			verification_status = 'UNVERIFIED'
			OR (
				verification_status = 'REJECTED'
				AND resubmit_deadline IS NOT NULL
				AND resubmit_deadline >= NOW()
			)
		)`,
		request.TeamID,
	)

	if err != nil {
		http.Error(
			w,
			"Failed to submit team for review",
			http.StatusInternalServerError,
		)
		return
	}

	if result.RowsAffected() == 0 {
		http.Error(
			w,
			"Team cannot be submitted for review from its current status or resubmission deadline has passed",
			http.StatusBadRequest,
		)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Team submitted for review successfully",
	})
}

func ApproveTeam(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(
			w,
			"Method not allowed",
			http.StatusMethodNotAllowed,
		)
		return
	}

	var request struct {
		TeamID int `json:"team_id"`
	}

	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(
			w,
			"Invalid request body",
			http.StatusBadRequest,
		)
		return
	}

	if request.TeamID <= 0 {
		http.Error(
			w,
			"Team ID is required",
			http.StatusBadRequest,
		)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(
			w,
			"Database connection failed",
			http.StatusInternalServerError,
		)
		return
	}
	defer conn.Close(context.Background())

	result, err := conn.Exec(
		r.Context(),
		`UPDATE teams
		SET verification_status = 'VERIFIED',
			approved_at = NOW(),
			expiry_date = NOW() + INTERVAL '1 year',
			rejection_reason = NULL,
			rejected_at = NULL,
			resubmit_deadline = NULL
		WHERE id = $1
		AND verification_status = 'PENDING_REVIEW'
		AND (
			SELECT COUNT(*) = 3 AND BOOL_AND(latest.status = 'APPROVED')
			FROM (
				SELECT DISTINCT ON (document_type) document_type, status
				FROM verification_documents
				WHERE team_id = $1
				AND document_type IN ('REGISTRATION', 'TEAM_ID', 'OWNER_ID')
				ORDER BY document_type, uploaded_at DESC, id DESC
			) AS latest
		)`,
		request.TeamID,
	)

	if err != nil {
		http.Error(
			w,
			"Failed to approve team",
			http.StatusInternalServerError,
		)
		return
	}

	if result.RowsAffected() == 0 {
		http.Error(
			w,
			"Team cannot be approved unless it is pending review and all required documents are currently approved",
			http.StatusBadRequest,
		)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Team verified successfully",
	})
}

func RejectTeam(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(
			w,
			"Method not allowed",
			http.StatusMethodNotAllowed,
		)
		return
	}

	var request struct {
		TeamID int    `json:"team_id"`
		Reason string `json:"reason"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(
			w,
			"Invalid request body",
			http.StatusBadRequest,
		)
		return
	}

	request.Reason = strings.TrimSpace(request.Reason)

	if request.TeamID <= 0 {
		http.Error(
			w,
			"Team ID is required",
			http.StatusBadRequest,
		)
		return
	}

	if request.Reason == "" {
		http.Error(
			w,
			"Rejection reason is required",
			http.StatusBadRequest,
		)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(
			w,
			"Database connection failed",
			http.StatusInternalServerError,
		)
		return
	}
	defer conn.Close(context.Background())

	result, err := conn.Exec(
		r.Context(),
		`UPDATE teams
		SET verification_status = 'REJECTED',
			rejection_reason = $1,
			rejected_at = NOW(),
			resubmit_deadline = NOW() + INTERVAL '7 days',
			approved_at = NULL,
			expiry_date = NULL
		WHERE id = $2
		AND verification_status = 'PENDING_REVIEW'`,
		request.Reason,
		request.TeamID,
	)

	if err != nil {
		http.Error(
			w,
			"Failed to reject team",
			http.StatusInternalServerError,
		)
		return
	}

	if result.RowsAffected() == 0 {
		http.Error(
			w,
			"Team cannot be rejected from its current status",
			http.StatusBadRequest,
		)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Team rejected successfully",
	})
}

func HandleTeams(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		GetTeams(w, r)

	case http.MethodPost:
		CreateTeam(w, r)

	default:
		http.Error(
			w,
			"Method not allowed",
			http.StatusMethodNotAllowed,
		)
	}
}

func ExpireVerifiedTeams() error {
	conn, err := database.Connect()
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())

	_, err = conn.Exec(
		r.Context(),
		`UPDATE teams
		SET verification_status = 'EXPIRED'
		WHERE verification_status = 'VERIFIED'
		AND expiry_date IS NOT NULL
		AND expiry_date <= NOW()`,
	)

	return err
}

func IsTeamVerified(teamID int) (bool, error) {
	conn, err := database.Connect()
	if err != nil {
		return false, err
	}
	defer conn.Close(context.Background())

	var verified bool

	err = conn.QueryRow(
		r.Context(),
		`SELECT EXISTS(
			SELECT 1
			FROM teams
			WHERE id = $1
			AND verification_status = 'VERIFIED'
			AND expiry_date IS NOT NULL
			AND expiry_date > NOW()
		)`,
		teamID,
	).Scan(&verified)

	if err != nil {
		return false, err
	}

	return verified, nil
}