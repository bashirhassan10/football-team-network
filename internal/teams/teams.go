package teams

import (
	"context"
	"encoding/json"
	"net/http"
 "log"
 "os"
	"strconv"
	"strings"
	"time"

	"football-team-network/internal/auth"
	"football-team-network/internal/database"
 "football-team-network/internal/safety"
 "football-team-network/internal/notifications"
)

type Team struct {
 CommunityTermsAccepted bool `json:"community_terms_accepted"`
 CommunityTermsVersion string `json:"community_terms_version"`
	PrivacyPolicyAccepted bool `json:"privacy_policy_accepted"`
	ID                 int        `json:"id"`
	TeamName           string     `json:"team_name"`
	Category           string     `json:"category"`
	FootballDivision string `json:"football_division"`
	AgeCategory string `json:"age_category"`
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
	OfficiallyRegistered bool `json:"officially_registered"`
	ID                 int    `json:"id"`
	TeamName           string `json:"team_name"`
	Category           string `json:"category"`
	FootballDivision string `json:"football_division"`
	AgeCategory string `json:"age_category"`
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
	division := r.URL.Query().Get("football_division")
	age := r.URL.Query().Get("age_category")

	query := `
		SELECT
			id,
			team_name,
			category,
			COALESCE(football_division, ''),
			COALESCE(age_category, ''),
			pitch_address,
			verification_status,
			registration_classification = 'OFFICIALLY_REGISTERED',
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
		if category != "Football Club" && category != "Football Academy" && category != "Old Boys" {
			http.Error(
				w,
				"Category must be Football Academy, Football Club, or Old Boys",
				http.StatusBadRequest,
			)
			return
		}

		query += " AND category = $" + strconv.Itoa(argNumber)
		args = append(args, category)
		argNumber++
	}

	if division != "" { if division != "MENS" && division != "WOMENS" { http.Error(w,"Invalid division",400);return };query += " AND football_division = $" + strconv.Itoa(argNumber);args=append(args,division);argNumber++ }
	if age != "" { if age != "U13" && age != "U15" && age != "U17" && age != "U20" && age != "SENIOR" {http.Error(w,"Invalid age category",400);return};query += " AND age_category = $" + strconv.Itoa(argNumber);args=append(args,age);argNumber++ }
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
			&team.FootballDivision,
			&team.AgeCategory,
			&team.PitchAddress,
			&team.VerificationStatus,
			&team.OfficiallyRegistered,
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

	if safety.Enabled() && (!team.CommunityTermsAccepted || team.CommunityTermsVersion != safety.PolicyVersion) { http.Error(w,"Accept current Community Terms",http.StatusBadRequest);return }
 if !team.PrivacyPolicyAccepted { http.Error(w, "Privacy Policy acceptance is required", http.StatusBadRequest); return }
	team.TeamName = strings.TrimSpace(team.TeamName)
	team.ContactName = strings.TrimSpace(team.ContactName)
	team.Phone = strings.TrimSpace(team.Phone)
	team.Email = strings.TrimSpace(team.Email)
	team.PitchAddress = strings.TrimSpace(team.PitchAddress)
	team.FootballDivision = strings.ToUpper(strings.TrimSpace(team.FootballDivision))
	team.AgeCategory = strings.ToUpper(strings.TrimSpace(team.AgeCategory))

	if team.TeamName == "" {
		http.Error(w, "Team name is required", http.StatusBadRequest)
		return
	}

	if team.Category != "Football Academy" && team.Category != "Football Club" && team.Category != "Old Boys" {
		http.Error(
			w,
			"Category must be Football Academy, Football Club, or Old Boys",
			http.StatusBadRequest,
		)
		return
	}

	if team.FootballDivision != "MENS" && team.FootballDivision != "WOMENS" { http.Error(w, "Invalid football division", http.StatusBadRequest); return }
	if team.Category == "Old Boys" { team.AgeCategory = "SENIOR" } // Internal compatibility value; no age limit for Old Boys.
	if team.AgeCategory != "U13" && team.AgeCategory != "U15" && team.AgeCategory != "U17" && team.AgeCategory != "U20" && team.AgeCategory != "SENIOR" { http.Error(w, "Invalid age category", http.StatusBadRequest); return }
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

	var emailExists bool
	err = conn.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM teams WHERE LOWER(email)=LOWER($1))`, team.Email).Scan(&emailExists)
	if err != nil {
		http.Error(w, "Failed to validate email", http.StatusInternalServerError)
		return
	}
	if emailExists {
		http.Error(w, "An account with this email already exists", http.StatusConflict)
		return
	}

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

	tx, err := conn.Begin(r.Context())
 if err != nil { http.Error(w,"Unable to create team",http.StatusInternalServerError);return }
 defer tx.Rollback(context.Background())
 var newTeamID int
 err = tx.QueryRow(
		r.Context(),
		`INSERT INTO teams (
			team_name,
			category,
			football_division,
			age_category,
			contact_name,
			phone,
			email,
			password_hash,
			pitch_address,
			state_id,
			lga_id
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id`,
		team.TeamName,
		team.Category,
		team.FootballDivision,
		team.AgeCategory,
		team.ContactName,
		team.Phone,
		team.Email,
		hashedPassword,
		team.PitchAddress,
		team.StateID,
		team.LGAID,
	).Scan(&newTeamID)

	if err != nil {
		http.Error(
			w,
			"Failed to create team",
			http.StatusInternalServerError,
		)
		return
	}

 if safety.Enabled() {
  if _, err = tx.Exec(r.Context(),`INSERT INTO community_acceptances(team_id,version) VALUES($1,$2)`,newTeamID,safety.PolicyVersion);err!=nil {http.Error(w,"Unable to save Terms acceptance",http.StatusInternalServerError);return}
 }
 if err = tx.Commit(r.Context());err!=nil {http.Error(w,"Unable to create team",http.StatusInternalServerError);return}
 // Email delivery is best-effort and never blocks successful registration.
 if strings.EqualFold(os.Getenv("NOTIFICATION_EMAILS_ENABLED"), "true") {
  recipient := strings.TrimSpace(team.Email)
  recipient = notifications.Recipient(recipient)
  if recipient != "" {
   go func(to,name string) {
    ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel()
    body:="Welcome to Naija Football Network!\n\nYour team "+name+" has been registered successfully. Sign in to your dashboard to upload your verification documents.\n\nNaija Football Network"
    if err:=notifications.FromEnv().Send(ctx,to,"Welcome to Naija Football Network",body);err!=nil {log.Printf("registration notification failed: %v",err)} else {log.Printf("registration notification sent successfully")}
   }(recipient,team.TeamName)
  }
 }

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Team created successfully",
	})
}

func ApproveTeam(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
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
		AND EXISTS (
			SELECT 1 FROM payments p
			WHERE p.team_id = teams.id
			  AND p.status = 'SUCCESS'
			  AND p.amount = 5000
			  AND p.currency = 'NGN'
			  AND p.review_consumed_at IS NOT NULL
		)
		AND (
			SELECT COUNT(*) = 2 AND BOOL_AND(latest.status = 'APPROVED')
			FROM (
				SELECT DISTINCT ON (document_type) document_type, status
				FROM verification_documents
				WHERE team_id = $1
				AND document_type IN ('REGISTRATION', 'COACH_LETTER')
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

	notifyFinalReview(r.Context(), conn, request.TeamID, "VERIFIED", "")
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

	notifyFinalReview(r.Context(), conn, request.TeamID, "REJECTED", request.Reason)
	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Team rejected successfully",
	})
}

func HandleTeams(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		auth.Middleware(GetTeams)(w, r)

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
		context.Background(),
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
		context.Background(),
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
