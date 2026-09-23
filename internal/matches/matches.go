package matches

import (
	"context"
	"strconv"
	"encoding/json"
	"net/http"
	"time"

	"football-team-network/internal/database"
	"football-team-network/internal/teams"
)

type MatchRequest struct {
	ID             int        `json:"id"`
	SenderTeamID   int        `json:"sender_team_id"`
	ReceiverTeamID int        `json:"receiver_team_id"`
	MatchDate      time.Time  `json:"match_date"`
	Location       string     `json:"location"`
	Message        string     `json:"message"`
	Status         string     `json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at"`
}

func CreateMatchRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request struct {
		SenderTeamID   int    `json:"sender_team_id"`
		ReceiverTeamID int    `json:"receiver_team_id"`
		MatchDate      string `json:"match_date"`
		Location       string `json:"location"`
		Message        string `json:"message"`
	}

	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate team IDs
	if request.SenderTeamID <= 0 || request.ReceiverTeamID <= 0 {
		http.Error(
			w,
			"Sender and receiver team IDs are required",
			http.StatusBadRequest,
		)
		return
	}

	// Team cannot send request to itself
	if request.SenderTeamID == request.ReceiverTeamID {
		http.Error(
			w,
			"A team cannot send a match request to itself",
			http.StatusBadRequest,
		)
		return
	}

	// Check sender verification
	senderVerified, err := teams.IsTeamVerified(request.SenderTeamID)
	if err != nil {
		http.Error(
			w,
			"Failed to check sender team",
			http.StatusInternalServerError,
		)
		return
	}

	if !senderVerified {
		http.Error(
			w,
			"Sender team must be verified",
			http.StatusForbidden,
		)
		return
	}

	// Check receiver verification
	receiverVerified, err := teams.IsTeamVerified(request.ReceiverTeamID)
	if err != nil {
		http.Error(
			w,
			"Failed to check receiver team",
			http.StatusInternalServerError,
		)
		return
	}

	if !receiverVerified {
		http.Error(
			w,
			"Receiver team must be verified",
			http.StatusForbidden,
		)
		return
	}

	// Validate match date
	matchDate, err := time.Parse(time.RFC3339, request.MatchDate)
	if err != nil {
		http.Error(
			w,
			"Invalid match date",
			http.StatusBadRequest,
		)
		return
	}

	if matchDate.Before(time.Now()) {
		http.Error(
			w,
			"Match date must be in the future",
			http.StatusBadRequest,
		)
		return
	}

	// Validate location
	if request.Location == "" {
		http.Error(
			w,
			"Match location is required",
			http.StatusBadRequest,
		)
		return
	}

	// Connect to database
	conn, err := database.Connect()
	if err != nil {
		http.Error(
			w,
			"Database connection failed",
			http.StatusInternalServerError,
		)
		return
	}
	defer conn.Close(context.Background())

	// Save match request
	_, err = conn.Exec(
		context.Background(),
		`INSERT INTO match_requests (
			sender_team_id,
			receiver_team_id,
			match_date,
			location,
			message,
			status
		)
		VALUES ($1, $2, $3, $4, $5, 'PENDING')`,
		request.SenderTeamID,
		request.ReceiverTeamID,
		matchDate,
		request.Location,
		request.Message,
	)

	if err != nil {
		http.Error(
			w,
			"Failed to create match request",
			http.StatusInternalServerError,
		)
		return
	}

	// Success response
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Match request created successfully",
	})
}

func AcceptMatchRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request struct {
		MatchRequestID int `json:"match_request_id"`
		ReceiverTeamID int `json:"receiver_team_id"`
	}

	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if request.MatchRequestID <= 0 || request.ReceiverTeamID <= 0 {
		http.Error(
			w,
			"Match request ID and receiver team ID are required",
			http.StatusBadRequest,
		)
		return
	}

	// Receiver must be verified
	receiverVerified, err := teams.IsTeamVerified(request.ReceiverTeamID)
	if err != nil {
		http.Error(
			w,
			"Failed to check receiver team",
			http.StatusInternalServerError,
		)
		return
	}

	if !receiverVerified {
		http.Error(
			w,
			"Receiver team must be verified",
			http.StatusForbidden,
		)
		return
	}

	// Connect to database
	conn, err := database.Connect()
	if err != nil {
		http.Error(
			w,
			"Database connection failed",
			http.StatusInternalServerError,
		)
		return
	}
	defer conn.Close(context.Background())

	// Only the receiver can accept a pending request
	result, err := conn.Exec(
		context.Background(),
		`UPDATE match_requests
		SET status = 'ACCEPTED',
		    updated_at = NOW()
		WHERE id = $1
		AND receiver_team_id = $2
		AND status = 'PENDING'`,
		request.MatchRequestID,
		request.ReceiverTeamID,
	)

	if err != nil {
		http.Error(
			w,
			"Failed to accept match request",
			http.StatusInternalServerError,
		)
		return
	}

	if result.RowsAffected() == 0 {
		http.Error(
			w,
			"Match request not found, already processed, or receiver team is incorrect",
			http.StatusBadRequest,
		)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Match request accepted successfully",
	})
}

func DeclineMatchRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request struct {
		MatchRequestID int `json:"match_request_id"`
		ReceiverTeamID int `json:"receiver_team_id"`
	}

	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if request.MatchRequestID <= 0 || request.ReceiverTeamID <= 0 {
		http.Error(w, "Match request ID and receiver team ID are required", http.StatusBadRequest)
		return
	}

	receiverVerified, err := teams.IsTeamVerified(request.ReceiverTeamID)
	if err != nil {
		http.Error(w, "Failed to check receiver team", http.StatusInternalServerError)
		return
	}

	if !receiverVerified {
		http.Error(w, "Receiver team must be verified", http.StatusForbidden)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	result, err := conn.Exec(
		context.Background(),
		`UPDATE match_requests
		SET status = 'DECLINED',
		    updated_at = NOW()
		WHERE id = $1
		AND receiver_team_id = $2
		AND status = 'PENDING'`,
		request.MatchRequestID,
		request.ReceiverTeamID,
	)

	if err != nil {
		http.Error(w, "Failed to decline match request", http.StatusInternalServerError)
		return
	}

	if result.RowsAffected() == 0 {
		http.Error(
			w,
			"Match request not found, already processed, or receiver team is incorrect",
			http.StatusBadRequest,
		)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Match request declined successfully",
	})
}

func CancelMatchRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request struct {
		MatchRequestID int `json:"match_request_id"`
		SenderTeamID   int `json:"sender_team_id"`
	}

	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if request.MatchRequestID <= 0 || request.SenderTeamID <= 0 {
		http.Error(w, "Match request ID and sender team ID are required", http.StatusBadRequest)
		return
	}

	senderVerified, err := teams.IsTeamVerified(request.SenderTeamID)
	if err != nil {
		http.Error(w, "Failed to check sender team", http.StatusInternalServerError)
		return
	}

	if !senderVerified {
		http.Error(w, "Sender team must be verified", http.StatusForbidden)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	result, err := conn.Exec(
		context.Background(),
		`UPDATE match_requests
		SET status = 'CANCELLED',
		    updated_at = NOW()
		WHERE id = $1
		AND sender_team_id = $2
		AND status = 'PENDING'`,
		request.MatchRequestID,
		request.SenderTeamID,
	)

	if err != nil {
		http.Error(w, "Failed to cancel match request", http.StatusInternalServerError)
		return
	}

	if result.RowsAffected() == 0 {
		http.Error(
			w,
			"Match request not found, already processed, or sender team is incorrect",
			http.StatusBadRequest,
		)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Match request cancelled successfully",
	})
}

func CompleteMatchRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request struct {
		MatchRequestID int `json:"match_request_id"`
		TeamID         int `json:"team_id"`
	}

	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if request.MatchRequestID <= 0 || request.TeamID <= 0 {
		http.Error(w, "Match request ID and team ID are required", http.StatusBadRequest)
		return
	}

	teamVerified, err := teams.IsTeamVerified(request.TeamID)
	if err != nil {
		http.Error(w, "Failed to check team", http.StatusInternalServerError)
		return
	}

	if !teamVerified {
		http.Error(w, "Team must be verified", http.StatusForbidden)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	result, err := conn.Exec(
		context.Background(),
		`UPDATE match_requests
		SET status = 'COMPLETED',
		    updated_at = NOW()
		WHERE id = $1
		AND (sender_team_id = $2 OR receiver_team_id = $2)
		AND status = 'ACCEPTED'`,
		request.MatchRequestID,
		request.TeamID,
	)

	if err != nil {
		http.Error(w, "Failed to complete match request", http.StatusInternalServerError)
		return
	}

	if result.RowsAffected() == 0 {
		http.Error(w, "Match request not found, not accepted, or team is incorrect", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Match request completed successfully",
	})
}

func ExpirePendingMatches() error {
	conn, err := database.Connect()
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())

	_, err = conn.Exec(
		context.Background(),
		`UPDATE match_requests
		SET status = 'EXPIRED',
		    updated_at = NOW()
		WHERE status = 'PENDING'
		AND match_date <= NOW()`,
	)

	return err
}

func GetTeamMatches(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	teamIDString := r.URL.Query().Get("team_id")

	teamID, err := strconv.Atoi(teamIDString)
	if err != nil || teamID <= 0 {
		http.Error(w, "Valid team ID is required", http.StatusBadRequest)
		return
	}

	verified, err := teams.IsTeamVerified(teamID)
	if err != nil {
		http.Error(w, "Failed to check team", http.StatusInternalServerError)
		return
	}

	if !verified {
		http.Error(w, "Team must be verified", http.StatusForbidden)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	rows, err := conn.Query(
		context.Background(),
		`SELECT id, sender_team_id, receiver_team_id, match_date,
		        location, message, status, created_at, updated_at
		 FROM match_requests
		 WHERE sender_team_id = $1 OR receiver_team_id = $1
		 ORDER BY created_at DESC`,
		teamID,
	)

	if err != nil {
		http.Error(w, "Failed to get match requests", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var matchRequests []MatchRequest

	for rows.Next() {
		var match MatchRequest

		err := rows.Scan(
			&match.ID,
			&match.SenderTeamID,
			&match.ReceiverTeamID,
			&match.MatchDate,
			&match.Location,
			&match.Message,
			&match.Status,
			&match.CreatedAt,
			&match.UpdatedAt,
		)

		if err != nil {
			http.Error(w, "Failed to read match request", http.StatusInternalServerError)
			return
		}

		matchRequests = append(matchRequests, match)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(matchRequests)
}