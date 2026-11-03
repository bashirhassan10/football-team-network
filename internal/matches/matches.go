package matches

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"football-team-network/internal/database"
	"football-team-network/internal/teams"

	"github.com/jackc/pgx/v5/pgconn"
)

type MatchRequest struct {
	ID             int        `json:"id"`
	SenderTeamID   int        `json:"sender_team_id"`
	ReceiverTeamID int        `json:"receiver_team_id"`
	MatchDate      time.Time  `json:"match_date"`
	Location       string     `json:"location"`
	VenueLatitude *float64 `json:"venue_latitude"`
	VenueLongitude *float64 `json:"venue_longitude"`
	Message        string     `json:"message"`
	Status         string     `json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at"`
	ViewerRole     string     `json:"viewer_role,omitempty"`
	SenderScore    *int       `json:"sender_score,omitempty"`
	ReceiverScore  *int       `json:"receiver_score,omitempty"`
	ResultPending  bool       `json:"result_pending"`
	CompletedForTeam bool `json:"completed_for_team"`
	UnreadMessages int `json:"unread_messages"`
}

func CreateMatchRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get sender team ID from JWT context
	teamIDString, ok := r.Context().Value("team_id").(string)
	if !ok {
		http.Error(w, "Team ID not found in token", http.StatusUnauthorized)
		return
	}

	senderTeamID, err := strconv.Atoi(teamIDString)
	if err != nil || senderTeamID <= 0 {
		http.Error(w, "Invalid team ID in token", http.StatusUnauthorized)
		return
	}

	// Client only provides receiver and match details.
	var request struct {
		ReceiverTeamID int    `json:"receiver_team_id"`
		MatchDate      string `json:"match_date"`
		Location       string `json:"location"`
		VenueLatitude *float64 `json:"venue_latitude"`
		VenueLongitude *float64 `json:"venue_longitude"`
		Message        string `json:"message"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	err = json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if request.ReceiverTeamID <= 0 {
		http.Error(
			w,
			"Receiver team ID is required",
			http.StatusBadRequest,
		)
		return
	}

	// Team cannot send request to itself
	if senderTeamID == request.ReceiverTeamID {
		http.Error(
			w,
			"A team cannot send a match request to itself",
			http.StatusBadRequest,
		)
		return
	}

	// Check sender verification
	senderVerified, err := teams.IsTeamVerified(senderTeamID)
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

	if !validVenueCoordinates(request.VenueLatitude, request.VenueLongitude) {
		http.Error(w, "Invalid venue GPS coordinates: provide both latitude and longitude or neither", http.StatusBadRequest)
		return
	}

	// Connect to database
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

	// Enforce same explicitly selected division and age band on the server.
	// Legacy teams without classification cannot request new matches until classified.
	var compatible bool
	err = conn.QueryRow(r.Context(), `SELECT EXISTS (
		SELECT 1 FROM teams sender JOIN teams receiver ON receiver.id = $2
		WHERE sender.id = $1
		AND sender.football_division IS NOT NULL
		AND sender.age_category IS NOT NULL
		AND sender.football_division = receiver.football_division
				AND (
			(sender.category = 'Old Boys' AND receiver.category = 'Old Boys')
			OR (sender.category = 'Old Boys' AND receiver.category <> 'Old Boys' AND receiver.age_category = 'SENIOR')
			OR (receiver.category = 'Old Boys' AND sender.category <> 'Old Boys' AND sender.age_category = 'SENIOR')
			OR (sender.category <> 'Old Boys' AND receiver.category <> 'Old Boys' AND sender.age_category = receiver.age_category)
		)
	)`, senderTeamID, request.ReceiverTeamID).Scan(&compatible)
	if err != nil {
		http.Error(w, "Failed to check football categories", http.StatusInternalServerError)
		return
	}
	if !compatible {
		http.Error(w, "Both teams must have the same football division and age category", http.StatusForbidden)
		return
	}

	// Save match request
	var newMatchID int64
	err = conn.QueryRow(
		r.Context(),
		`INSERT INTO match_requests (
			sender_team_id,
			receiver_team_id,
			match_date,
			location,
			venue_latitude,
			venue_longitude,
			message,
			status
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'PENDING') RETURNING id`,
		senderTeamID,
		request.ReceiverTeamID,
		matchDate,
		request.Location,
		request.VenueLatitude,
		request.VenueLongitude,
		request.Message,
	).Scan(&newMatchID)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "match_requests_pending_team_pair_unique" {
			http.Error(
				w,
				"A pending match request already exists between these teams",
				http.StatusConflict,
			)
			return
		}

		http.Error(
			w,
			"Failed to create match request",
			http.StatusInternalServerError,
		)
		return
	}

	notifyMatchEvent(r.Context(), conn, newMatchID, "REQUESTED")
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

	// Get logged-in team ID from JWT context
	teamIDString, ok := r.Context().Value("team_id").(string)
	if !ok {
		http.Error(w, "Team ID not found in token", http.StatusUnauthorized)
		return
	}

	receiverTeamID, err := strconv.Atoi(teamIDString)
	if err != nil || receiverTeamID <= 0 {
		http.Error(w, "Invalid team ID in token", http.StatusUnauthorized)
		return
	}

	// Client only provides the match request ID
	var request struct {
		MatchRequestID int `json:"match_request_id"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	err = json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if request.MatchRequestID <= 0 {
		http.Error(
			w,
			"Match request ID is required",
			http.StatusBadRequest,
		)
		return
	}

	// Logged-in receiver must be verified
	receiverVerified, err := teams.IsTeamVerified(receiverTeamID)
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

	// Only the authenticated receiver can accept a pending request
	result, err := conn.Exec(
		r.Context(),
		`UPDATE match_requests
		SET status = 'ACCEPTED',
		    updated_at = NOW()
		WHERE id = $1
		AND receiver_team_id = $2
		AND status = 'PENDING'
		AND EXISTS (
			SELECT 1 FROM teams sender
			JOIN teams receiver ON receiver.id = match_requests.receiver_team_id
			WHERE sender.id = match_requests.sender_team_id
			AND sender.football_division IS NOT NULL
			AND sender.age_category IS NOT NULL
			AND sender.football_division = receiver.football_division
						AND (
			(sender.category = 'Old Boys' AND receiver.category = 'Old Boys')
			OR (sender.category = 'Old Boys' AND receiver.category <> 'Old Boys' AND receiver.age_category = 'SENIOR')
			OR (receiver.category = 'Old Boys' AND sender.category <> 'Old Boys' AND sender.age_category = 'SENIOR')
			OR (sender.category <> 'Old Boys' AND receiver.category <> 'Old Boys' AND sender.age_category = receiver.age_category)
		)
			AND sender.verification_status = 'VERIFIED'
			AND receiver.verification_status = 'VERIFIED'
			AND sender.expiry_date > NOW()
			AND receiver.expiry_date > NOW()
		)`,
		request.MatchRequestID,
		receiverTeamID,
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
			"Match request not found, already processed, or you are not the receiver",
			http.StatusBadRequest,
		)
		return
	}

	notifyMatchEvent(r.Context(), conn, int64(request.MatchRequestID), "ACCEPTED")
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

	// Get logged-in team ID from JWT context
	teamIDString, ok := r.Context().Value("team_id").(string)
	if !ok {
		http.Error(w, "Team ID not found in token", http.StatusUnauthorized)
		return
	}

	receiverTeamID, err := strconv.Atoi(teamIDString)
	if err != nil || receiverTeamID <= 0 {
		http.Error(w, "Invalid team ID in token", http.StatusUnauthorized)
		return
	}

	// Client only provides match request ID
	var request struct {
		MatchRequestID int `json:"match_request_id"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	err = json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if request.MatchRequestID <= 0 {
		http.Error(
			w,
			"Match request ID is required",
			http.StatusBadRequest,
		)
		return
	}

	// Logged-in receiver must be verified
	receiverVerified, err := teams.IsTeamVerified(receiverTeamID)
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

	// Only authenticated receiver can decline a pending request
	result, err := conn.Exec(
		r.Context(),
		`UPDATE match_requests
		SET status = 'DECLINED',
		    updated_at = NOW()
		WHERE id = $1
		AND receiver_team_id = $2
		AND status = 'PENDING'`,
		request.MatchRequestID,
		receiverTeamID,
	)

	if err != nil {
		http.Error(
			w,
			"Failed to decline match request",
			http.StatusInternalServerError,
		)
		return
	}

	if result.RowsAffected() == 0 {
		http.Error(
			w,
			"Match request not found, already processed, or you are not the receiver",
			http.StatusBadRequest,
		)
		return
	}

	notifyMatchEvent(r.Context(), conn, int64(request.MatchRequestID), "DECLINED")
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

	// Get logged-in team ID from JWT context
	teamIDString, ok := r.Context().Value("team_id").(string)
	if !ok {
		http.Error(w, "Team ID not found in token", http.StatusUnauthorized)
		return
	}

	senderTeamID, err := strconv.Atoi(teamIDString)
	if err != nil || senderTeamID <= 0 {
		http.Error(w, "Invalid team ID in token", http.StatusUnauthorized)
		return
	}

	// Client only provides match request ID
	var request struct {
		MatchRequestID int `json:"match_request_id"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	err = json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if request.MatchRequestID <= 0 {
		http.Error(
			w,
			"Match request ID is required",
			http.StatusBadRequest,
		)
		return
	}

	// Logged-in sender must be verified
	senderVerified, err := teams.IsTeamVerified(senderTeamID)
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

	// Connect to database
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

	// Only authenticated sender can cancel a pending request
	result, err := conn.Exec(
		r.Context(),
		`UPDATE match_requests
		SET status = 'CANCELLED',
		    updated_at = NOW()
		WHERE id = $1
		AND sender_team_id = $2
		AND status = 'PENDING'`,
		request.MatchRequestID,
		senderTeamID,
	)

	if err != nil {
		http.Error(
			w,
			"Failed to cancel match request",
			http.StatusInternalServerError,
		)
		return
	}

	if result.RowsAffected() == 0 {
		http.Error(
			w,
			"Match request not found, already processed, or you are not the sender",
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

	// Get logged-in team ID from JWT context
	teamIDString, ok := r.Context().Value("team_id").(string)
	if !ok {
		http.Error(w, "Team ID not found in token", http.StatusUnauthorized)
		return
	}

	teamID, err := strconv.Atoi(teamIDString)
	if err != nil || teamID <= 0 {
		http.Error(w, "Invalid team ID in token", http.StatusUnauthorized)
		return
	}

	// Client only provides match request ID
	var request struct {
		MatchRequestID int `json:"match_request_id"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	err = json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if request.MatchRequestID <= 0 {
		http.Error(
			w,
			"Match request ID is required",
			http.StatusBadRequest,
		)
		return
	}

	// Logged-in team must be verified
	teamVerified, err := teams.IsTeamVerified(teamID)
	if err != nil {
		http.Error(
			w,
			"Failed to check team",
			http.StatusInternalServerError,
		)
		return
	}

	if !teamVerified {
		http.Error(
			w,
			"Team must be verified",
			http.StatusForbidden,
		)
		return
	}

	// Connect to database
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

	// Only sender or receiver of an ACCEPTED match can complete it
	result, err := conn.Exec(
		r.Context(),
		`UPDATE match_requests
		SET status = 'COMPLETED',
		    updated_at = NOW()
		WHERE id = $1
		AND (sender_team_id = $2 OR receiver_team_id = $2)
		AND status = 'ACCEPTED'`,
		request.MatchRequestID,
		teamID,
	)

	if err != nil {
		http.Error(
			w,
			"Failed to complete match request",
			http.StatusInternalServerError,
		)
		return
	}

	if result.RowsAffected() == 0 {
		http.Error(
			w,
			"Match request not found, not accepted, or you are not part of this match",
			http.StatusBadRequest,
		)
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

	teamIDString, ok := r.Context().Value("team_id").(string)
	if !ok {
		http.Error(w, "Team ID not found in token", http.StatusUnauthorized)
		return
	}

	teamID, err := strconv.Atoi(teamIDString)
	if err != nil || teamID <= 0 {
		http.Error(w, "Invalid team ID in token", http.StatusUnauthorized)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	rows, err := conn.Query(
		r.Context(),
		`SELECT m.id, m.sender_team_id, m.receiver_team_id, m.match_date,
		        m.location, m.venue_latitude, m.venue_longitude, m.message, m.status, m.created_at, m.updated_at,
		        res.sender_score, res.receiver_score,
		        EXISTS (SELECT 1 FROM match_result_submissions sub WHERE sub.match_request_id=m.id AND sub.team_id=$1),
		        EXISTS (SELECT 1 FROM match_team_completions c WHERE c.match_request_id=m.id AND c.team_id=$1),
		        (SELECT COUNT(*)::integer FROM match_messages msg WHERE msg.match_request_id=m.id AND msg.sender_team_id<>$1 AND msg.created_at > COALESCE((SELECT rd.last_read_at FROM match_chat_reads rd WHERE rd.match_request_id=m.id AND rd.team_id=$1), '-infinity'::timestamptz))
		 FROM match_requests m
		 LEFT JOIN match_results res ON res.match_request_id=m.id
		 WHERE m.sender_team_id = $1 OR m.receiver_team_id = $1
		 ORDER BY m.created_at DESC`,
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
			&match.VenueLatitude,
			&match.VenueLongitude,
			&match.Message,
			&match.Status,
			&match.CreatedAt,
			&match.UpdatedAt,
			&match.SenderScore,
			&match.ReceiverScore,
			&match.ResultPending,
			&match.CompletedForTeam,
			&match.UnreadMessages,
		)

		if err != nil {
			http.Error(w, "Failed to read match request", http.StatusInternalServerError)
			return
		}

		if match.SenderTeamID == teamID {
			match.ViewerRole = "SENDER"
		} else {
			match.ViewerRole = "RECEIVER"
		}

		matchRequests = append(matchRequests, match)
	}

	w.Header().Set("Content-Type", "application/json")
	if err := rows.Err(); err != nil {
		http.Error(w, "Failed to read match requests", http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(matchRequests)
}

func validVenueCoordinates(lat, lon *float64) bool {
	if lat == nil || lon == nil { return lat == nil && lon == nil }
	return !math.IsNaN(*lat) && !math.IsNaN(*lon) && !math.IsInf(*lat, 0) && !math.IsInf(*lon, 0) && *lat >= -90 && *lat <= 90 && *lon >= -180 && *lon <= 180
}
