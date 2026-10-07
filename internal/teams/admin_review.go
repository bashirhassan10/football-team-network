package teams

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"football-team-network/internal/database"
)

type PendingReviewTeam struct {
	ID               int       `json:"id"`
	TeamName         string    `json:"team_name"`
	Category         string    `json:"category"`
	ContactName      string    `json:"contact_name"`
	Email            string    `json:"email"`
	Phone            string    `json:"phone"`
	PitchAddress     string    `json:"pitch_address"`
	StateID          int       `json:"state_id"`
	LGAID            int       `json:"lga_id"`
	ReviewSubmittedAt time.Time `json:"review_submitted_at"`
}

func ListPendingReviewTeams(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	rows, err := conn.Query(r.Context(), `
		SELECT t.id, t.team_name, t.category, t.contact_name, t.email, t.phone,
		       t.pitch_address, t.state_id, t.lga_id, p.review_consumed_at
		FROM teams t
		JOIN LATERAL (
			SELECT review_consumed_at
			FROM payments
			WHERE team_id = t.id
			  AND status = 'SUCCESS'
			  AND review_consumed_at IS NOT NULL
			ORDER BY review_consumed_at DESC
			LIMIT 1
		) p ON TRUE
		WHERE t.verification_status = 'PENDING_REVIEW'
		ORDER BY p.review_consumed_at ASC, t.id ASC
	`)
	if err != nil {
		http.Error(w, "Failed to get pending review teams", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	teams := []PendingReviewTeam{}
	for rows.Next() {
		var team PendingReviewTeam
		if err := rows.Scan(&team.ID, &team.TeamName, &team.Category, &team.ContactName,
			&team.Email, &team.Phone, &team.PitchAddress, &team.StateID, &team.LGAID,
			&team.ReviewSubmittedAt); err != nil {
			http.Error(w, "Failed to read pending review teams", http.StatusInternalServerError)
			return
		}
		teams = append(teams, team)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Failed to read pending review teams", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(teams)
}
