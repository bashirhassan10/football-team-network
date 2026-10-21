package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"football-team-network/internal/database"
)

type Message struct {
	ID             int       `json:"id"`
	MatchRequestID int       `json:"match_request_id"`
	SenderTeamID   int       `json:"sender_team_id"`
	Message        string    `json:"message"`
	CreatedAt      time.Time `json:"created_at"`
}

// SendMessage allows participants to chat until the final score is confirmed.
func SendMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get authenticated team ID from JWT middleware.
	teamIDString, ok := r.Context().Value("team_id").(string)
	if !ok {
		http.Error(w, "Authenticated team not found", http.StatusUnauthorized)
		return
	}

	teamID, err := strconv.Atoi(teamIDString)
	if err != nil || teamID <= 0 {
		http.Error(w, "Invalid authenticated team", http.StatusUnauthorized)
		return
	}

	var request struct {
		MatchRequestID int    `json:"match_request_id"`
		Message        string `json:"message"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	err = json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	request.Message = strings.TrimSpace(request.Message)

	if request.MatchRequestID <= 0 {
		http.Error(w, "Match request ID is required", http.StatusBadRequest)
		return
	}

	if request.Message == "" {
		http.Error(w, "Message is required", http.StatusBadRequest)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	// Serialize sends with result confirmation and enforce authorization server-side.
	tx, err := conn.Begin(r.Context())
	if err != nil { http.Error(w, "Unable to begin chat transaction", http.StatusInternalServerError); return }
	defer tx.Rollback(r.Context())
	var status string
	err = tx.QueryRow(r.Context(), `SELECT status FROM match_requests
		WHERE id=$1 AND (sender_team_id=$2 OR receiver_team_id=$2)
		FOR UPDATE`, request.MatchRequestID, teamID).Scan(&status)
	if err != nil { http.Error(w, "Chat is unavailable for this match", http.StatusForbidden); return }
	if !chatMatchEligible(status) {
		http.Error(w, "Chat is only available for accepted or completed matches", http.StatusForbidden); return
	}
	if !chatWritable(status) {
		http.Error(w, "Chat is read-only after final score confirmation", http.StatusForbidden); return
	}
	var message Message
	err = tx.QueryRow(r.Context(), `INSERT INTO match_messages (match_request_id,sender_team_id,message)
		VALUES ($1,$2,$3) RETURNING id,match_request_id,sender_team_id,message,created_at`,
		request.MatchRequestID, teamID, request.Message).Scan(
		&message.ID,&message.MatchRequestID,&message.SenderTeamID,&message.Message,&message.CreatedAt)
	if err != nil { http.Error(w, "Failed to send message", http.StatusInternalServerError); return }
	if err = tx.Commit(r.Context()); err != nil {
		http.Error(w, "Failed to send message", http.StatusInternalServerError); return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	json.NewEncoder(w).Encode(message)
}

// GetMessages returns messages for an accepted or completed match.
func GetMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	teamIDString, ok := r.Context().Value("team_id").(string)
	if !ok {
		http.Error(w, "Authenticated team not found", http.StatusUnauthorized)
		return
	}

	teamID, err := strconv.Atoi(teamIDString)
	if err != nil || teamID <= 0 {
		http.Error(w, "Invalid authenticated team", http.StatusUnauthorized)
		return
	}

	matchIDString := r.URL.Query().Get("match_request_id")

	matchID, err := strconv.Atoi(matchIDString)
	if err != nil || matchID <= 0 {
		http.Error(w, "Valid match request ID is required", http.StatusBadRequest)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	var allowed bool

	err = conn.QueryRow(
		r.Context(),
		`SELECT EXISTS(
			SELECT 1
			FROM match_requests
			WHERE id = $1
			AND status IN ('ACCEPTED', 'COMPLETED')
			AND (
				sender_team_id = $2
				OR receiver_team_id = $2
			)
		)`,
		matchID,
		teamID,
	).Scan(&allowed)

	if err != nil {
		http.Error(w, "Failed to check match", http.StatusInternalServerError)
		return
	}

	if !allowed {
		http.Error(
			w,
			"Chat history is only available to teams in an accepted or completed match",
			http.StatusForbidden,
		)
		return
	}

	rows, err := conn.Query(
		r.Context(),
		`SELECT
			id,
			match_request_id,
			sender_team_id,
			message,
			created_at
		FROM match_messages
		WHERE match_request_id = $1
		ORDER BY created_at ASC`,
		matchID,
	)

	if err != nil {
		http.Error(w, "Failed to get messages", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	messages := []Message{}

	for rows.Next() {
		var message Message

		err = rows.Scan(
			&message.ID,
			&message.MatchRequestID,
			&message.SenderTeamID,
			&message.Message,
			&message.CreatedAt,
		)

		if err != nil {
			http.Error(w, "Failed to read messages", http.StatusInternalServerError)
			return
		}

		messages = append(messages, message)
	}

	if err = rows.Err(); err != nil {
		http.Error(w, "Failed to read messages", http.StatusInternalServerError)
		return
	}

	// Mark messages actually returned as read, without swallowing messages arriving afterward.
	if len(messages)>0 {
		lastSeen:=messages[len(messages)-1].CreatedAt
		_,err=conn.Exec(r.Context(),`INSERT INTO match_chat_reads(match_request_id,team_id,last_read_at)
		VALUES($1,$2,$3) ON CONFLICT(match_request_id,team_id)
		DO UPDATE SET last_read_at=GREATEST(match_chat_reads.last_read_at,EXCLUDED.last_read_at)`,matchID,teamID,lastSeen)
		if err!=nil {http.Error(w,"Failed to mark messages read",http.StatusInternalServerError);return}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(messages)
}

func HandleMessages(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		SendMessage(w, r)

	case http.MethodGet:
		GetMessages(w, r)

	default:
		http.Error(
			w,
			"Method not allowed",
			http.StatusMethodNotAllowed,
		)
	}
}

// chatMatchEligible restricts chat to matches that have been accepted.
func chatMatchEligible(status string) bool {
	return status == "ACCEPTED" || status == "COMPLETED"
}

// chatWritable closes sending once result confirmation marks the match COMPLETED.
// Per-team completion leaves the match ACCEPTED and chat writable.
func chatWritable(status string) bool {
	return status == "ACCEPTED"
}
