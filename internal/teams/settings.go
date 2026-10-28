package teams

import (
 "context"
 "bytes"
 "io"
 "encoding/json"
 "math"
 "net/http"
 "strconv"
 "strings"

 "football-team-network/internal/database"
)

type TeamSettings struct {
 TeamName string `json:"team_name"`
 ContactName string `json:"contact_name"`
 Phone string `json:"phone"`
 Email string `json:"email"`
 PitchAddress string `json:"pitch_address"`
 PitchName string `json:"pitch_name"`
 PitchLatitude *float64 `json:"pitch_latitude"`
 PitchLongitude *float64 `json:"pitch_longitude"`
}

func validPitchCoordinates(lat, lon *float64) bool {
 if (lat == nil) != (lon == nil) { return false }
 if lat == nil { return true }
 return !math.IsNaN(*lat) && !math.IsInf(*lat, 0) && !math.IsNaN(*lon) && !math.IsInf(*lon, 0) && *lat >= -90 && *lat <= 90 && *lon >= -180 && *lon <= 180
}

func AccountSettings(w http.ResponseWriter, r *http.Request) {
 raw, _ := r.Context().Value("team_id").(string)
 id, _ := strconv.Atoi(raw)
 if id <= 0 { http.Error(w, "Unauthorized", http.StatusUnauthorized); return }
 db, err := database.ConnectContext(r.Context())
 if err != nil { http.Error(w, "Database unavailable", http.StatusInternalServerError); return }
 defer db.Close(context.Background())

 switch r.Method {
 case http.MethodGet:
  var t TeamSettings
  err = db.QueryRow(r.Context(), `SELECT team_name, contact_name, phone, COALESCE(email,''), pitch_address, COALESCE(pitch_name,''), pitch_latitude, pitch_longitude FROM teams WHERE id=$1`, id).Scan(&t.TeamName, &t.ContactName, &t.Phone, &t.Email, &t.PitchAddress, &t.PitchName, &t.PitchLatitude, &t.PitchLongitude)
  if err != nil { http.Error(w, "Unable to load team", http.StatusNotFound); return }
  w.Header().Set("Content-Type", "application/json")
  _ = json.NewEncoder(w).Encode(t)
 case http.MethodPatch:
  var v struct {
   ContactName string `json:"contact_name"`
   Phone string `json:"phone"`
   PitchAddress string `json:"pitch_address"`
   PitchName *string `json:"pitch_name"`
   PitchLatitude *float64 `json:"pitch_latitude"`
   PitchLongitude *float64 `json:"pitch_longitude"`
  }
  r.Body = http.MaxBytesReader(w, r.Body, 4096)
  body, readErr := io.ReadAll(r.Body)
  if readErr != nil { http.Error(w, "Invalid settings", http.StatusBadRequest); return }
  d := json.NewDecoder(bytes.NewReader(body))
  d.DisallowUnknownFields()
  if d.Decode(&v) != nil { http.Error(w, "Invalid settings", http.StatusBadRequest); return }
  var fields map[string]json.RawMessage
  if json.Unmarshal(body, &fields) != nil { http.Error(w, "Invalid settings", http.StatusBadRequest); return }
  _, hasLat := fields["pitch_latitude"]
  _, hasLon := fields["pitch_longitude"]
  if hasLat != hasLon { http.Error(w, "Both GPS fields must be supplied together", http.StatusBadRequest); return }
  gpsProvided := hasLat && hasLon
  v.ContactName = strings.TrimSpace(v.ContactName)
  v.Phone = strings.TrimSpace(v.Phone)
  v.PitchAddress = strings.TrimSpace(v.PitchAddress)
  if len(v.ContactName)<2 || len(v.ContactName)>120 || len(v.Phone)<5 || len(v.Phone)>30 || len(v.PitchAddress)<3 || len(v.PitchAddress)>500 {
   http.Error(w, "Invalid contact information", http.StatusBadRequest); return
  }
  if !validPitchCoordinates(v.PitchLatitude, v.PitchLongitude) {
   http.Error(w, "Invalid pitch coordinates", http.StatusBadRequest); return
  }
  if v.PitchName != nil {
   name := strings.TrimSpace(*v.PitchName)
   if len(name)>160 { http.Error(w, "Pitch name is too long", http.StatusBadRequest); return }
   v.PitchName = &name
  }
  // Legacy clients omit GPS fields: preserve existing GPS data instead of erasing it.
  tag, err := db.Exec(r.Context(), `UPDATE teams SET contact_name=$1, phone=$2, pitch_address=$3, pitch_name=COALESCE($4,pitch_name), pitch_latitude=CASE WHEN $8::boolean THEN $5 ELSE pitch_latitude END, pitch_longitude=CASE WHEN $8::boolean THEN $6 ELSE pitch_longitude END WHERE id=$7`, v.ContactName, v.Phone, v.PitchAddress, v.PitchName, v.PitchLatitude, v.PitchLongitude, id, gpsProvided)
  if err != nil { http.Error(w, "Unable to update settings", http.StatusInternalServerError); return }
  if tag.RowsAffected()==0 { http.Error(w, "Team not found", http.StatusNotFound); return }
  w.Header().Set("Content-Type", "application/json")
  _ = json.NewEncoder(w).Encode(map[string]string{"message":"Settings saved"})
 default:
  http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
 }
}
