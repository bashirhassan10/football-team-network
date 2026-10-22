package teams

import (
 "context"
 "encoding/json"
 "errors"
 "net/http"
 "strconv"
 "strings"

 "football-team-network/internal/database"
 "github.com/jackc/pgx/v5"
)

// GetPublicTeamProfile exposes only directory-safe information for an actively verified team.
func GetPublicTeamProfile(w http.ResponseWriter, r *http.Request) {
 if r.Method != http.MethodGet {
  http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
  return
 }
 idText := strings.TrimPrefix(r.URL.Path, "/api/teams/")
 if idText == "" || strings.Contains(idText, "/") {
  http.Error(w, "Invalid team ID", http.StatusBadRequest)
  return
 }
 id, err := strconv.Atoi(idText)
 if err != nil || id <= 0 {
  http.Error(w, "Invalid team ID", http.StatusBadRequest)
  return
 }
 conn, err := database.ConnectContext(r.Context())
 if err != nil {
  http.Error(w, "Database connection failed", http.StatusInternalServerError)
  return
 }
 defer conn.Close(context.Background())
 var profile struct {
  ID int `json:"id"`
  TeamName string `json:"team_name"`
  Category string `json:"category"`
  PitchAddress string `json:"pitch_address"`
  VerificationStatus string `json:"verification_status"`
  OfficiallyRegistered bool `json:"officially_registered"`
  StateID int `json:"state_id"`
  LGAID int `json:"lga_id"`
  StateName string `json:"state_name"`
  LGAName string `json:"lga_name"`
 }
 err = conn.QueryRow(r.Context(), `
 SELECT t.id, t.team_name, t.category, t.pitch_address,
        t.verification_status, t.registration_classification = 'OFFICIALLY_REGISTERED', t.state_id, t.lga_id, s.name, l.name
 FROM teams t
 JOIN states s ON s.id = t.state_id
 JOIN lgas l ON l.id = t.lga_id AND l.state_id = s.id
 WHERE t.id = $1 AND t.verification_status = 'VERIFIED'
   AND t.expiry_date IS NOT NULL AND t.expiry_date > NOW()
 `, id).Scan(&profile.ID, &profile.TeamName, &profile.Category,
  &profile.PitchAddress, &profile.VerificationStatus, &profile.OfficiallyRegistered, &profile.StateID,
  &profile.LGAID, &profile.StateName, &profile.LGAName)
 if err != nil {
  if errors.Is(err, pgx.ErrNoRows) {
   http.Error(w, "Verified team not found", http.StatusNotFound)
   return
  }
  http.Error(w, "Failed to load team profile", http.StatusInternalServerError)
  return
 }
 w.Header().Set("Content-Type", "application/json")
 json.NewEncoder(w).Encode(profile)
}
