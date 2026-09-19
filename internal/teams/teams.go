package teams

import (
	"context"
	"encoding/json"
	"net/http"

	"football-team-network/internal/database"
)

type Team struct {
	ID                 int    `json:"id"`
	TeamName           string `json:"team_name"`
	Category           string `json:"category"`
	ContactName        string `json:"contact_name"`
	Phone              string `json:"phone"`
	PitchAddress       string `json:"pitch_address"`
	VerificationStatus string `json:"verification_status"`
	StateID            int    `json:"state_id"`
	LGAID              int    `json:"lga_id"`
}

func GetTeams(w http.ResponseWriter, r *http.Request) {
	conn, err := database.Connect()
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	rows, err := conn.Query(
		context.Background(),
		`SELECT id, team_name, category, contact_name, phone,
		        pitch_address, verification_status, state_id, lga_id
		 FROM teams
		 ORDER BY id`,
	)
	if err != nil {
		http.Error(w, "Failed to get teams", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var teams []Team

	for rows.Next() {
		var team Team

		err := rows.Scan(
			&team.ID,
			&team.TeamName,
			&team.Category,
			&team.ContactName,
			&team.Phone,
			&team.PitchAddress,
			&team.VerificationStatus,
			&team.StateID,
			&team.LGAID,
		)

		if err != nil {
			http.Error(w, "Failed to read team", http.StatusInternalServerError)
			return
		}

		teams = append(teams, team)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(teams)
}