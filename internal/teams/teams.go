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

func CreateTeam(w http.ResponseWriter, r *http.Request) {
	var team Team

	err := json.NewDecoder(r.Body).Decode(&team)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	conn, err := database.Connect()
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	_, err = conn.Exec(
		context.Background(),
		`INSERT INTO teams (
			team_name,
			category,
			contact_name,
			phone,
			pitch_address,
			state_id,
			lga_id
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		team.TeamName,
		team.Category,
		team.ContactName,
		team.Phone,
		team.PitchAddress,
		team.StateID,
		team.LGAID,
	)
	if err != nil {
		http.Error(w, "Failed to create team", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	json.NewEncoder(w).Encode(map[string]string{
		"message": "Team created successfully",
	})
}

func HandleTeams(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		GetTeams(w, r)

	case http.MethodPost:
		CreateTeam(w, r)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}