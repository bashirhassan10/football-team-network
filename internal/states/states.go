package states

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"football-team-network/internal/database"
)

type State struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type LGA struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	StateID int    `json:"state_id"`
}

func GetStates(w http.ResponseWriter, r *http.Request) {
	conn, err := database.ConnectContext(r.Context())
	if err != nil {
		http.Error(w, "Database connection failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(context.Background())

	rows, err := conn.Query(
		r.Context(),
		`SELECT id, name FROM states ORDER BY name`,
	)
	if err != nil {
		http.Error(w, "Failed to get states", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var states []State

	for rows.Next() {
		var state State

		err := rows.Scan(
			&state.ID,
			&state.Name,
		)

		if err != nil {
			http.Error(w, "Failed to read state", http.StatusInternalServerError)
			return
		}

		states = append(states, state)
	}

	w.Header().Set("Content-Type", "application/json")
	if err := rows.Err(); err != nil { http.Error(w, "Failed to read states", http.StatusInternalServerError); return }

	json.NewEncoder(w).Encode(states)
}

func GetLGAs(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")

	if len(parts) != 4 || parts[0] != "api" || parts[1] != "states" || parts[3] != "lgas" {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}

	stateID, err := strconv.Atoi(parts[2])
	if err != nil {
		http.Error(w, "Invalid state ID", http.StatusBadRequest)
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
		`SELECT id, name, state_id
		 FROM lgas
		 WHERE state_id = $1
		 ORDER BY name`,
		stateID,
	)
	if err != nil {
		http.Error(w, "Failed to get LGAs", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var lgas []LGA

	for rows.Next() {
		var lga LGA

		err := rows.Scan(
			&lga.ID,
			&lga.Name,
			&lga.StateID,
		)

		if err != nil {
			http.Error(w, "Failed to read LGA", http.StatusInternalServerError)
			return
		}

		lgas = append(lgas, lga)
	}

	w.Header().Set("Content-Type", "application/json")
	if err := rows.Err(); err != nil { http.Error(w, "Failed to read LGAs", http.StatusInternalServerError); return }

	json.NewEncoder(w).Encode(lgas)
}