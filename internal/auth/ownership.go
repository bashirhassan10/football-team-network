package auth

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
)

// RequireTeamOwnership ensures a team_id supplied by the client belongs to the
// authenticated team. It must be used inside Middleware so team_id is already
// available in the request context.
func RequireTeamOwnership(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		teamIDString, ok := r.Context().Value("team_id").(string)
		if !ok {
			http.Error(w, "Team ID not found in token", http.StatusUnauthorized)
			return
		}

		authenticatedTeamID, err := strconv.Atoi(teamIDString)
		if err != nil || authenticatedTeamID <= 0 {
			http.Error(w, "Invalid team ID in token", http.StatusUnauthorized)
			return
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}
		defer r.Body.Close()

		var request struct {
			TeamID int `json:"team_id"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		if request.TeamID <= 0 {
			http.Error(w, "Team ID is required", http.StatusBadRequest)
			return
		}

		if request.TeamID != authenticatedTeamID {
			http.Error(w, "You can only perform this action for your own team", http.StatusForbidden)
			return
		}

		// Restore the body so the existing handler can decode it normally.
		r.Body = io.NopCloser(bytes.NewReader(body))
		next(w, r)
	}
}
