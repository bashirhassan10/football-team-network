package teams

import (
 "context"
 "encoding/json"
 "net/http"
 "strconv"
 "strings"

 "football-team-network/internal/database"
)

// FootballCategory lets legacy accounts classify once without re-registering or paying.
// Once either value is set, changes require a separate admin-approved workflow.
func FootballCategory(w http.ResponseWriter, r *http.Request) {
 raw, _ := r.Context().Value("team_id").(string)
 id, _ := strconv.Atoi(raw)
 if id <= 0 { http.Error(w,"Unauthorized",http.StatusUnauthorized); return }
 db, err := database.ConnectContext(r.Context())
 if err != nil { http.Error(w,"Database unavailable",http.StatusInternalServerError);return }
 defer db.Close(context.Background())
 switch r.Method {
 case http.MethodGet:
  var division, age, category string
  err = db.QueryRow(r.Context(),`SELECT COALESCE(football_division,''), COALESCE(age_category,''), category FROM teams WHERE id=$1`,id).Scan(&division,&age,&category)
  if err != nil {http.Error(w,"Team not found",http.StatusNotFound);return}
  w.Header().Set("Content-Type","application/json")
  _ = json.NewEncoder(w).Encode(map[string]any{"football_division":division,"age_category":age,"category":category,"complete":division!="" && age!=""})
 case http.MethodPost:
  var req struct {Division string `json:"football_division"`; Age string `json:"age_category"`}
  r.Body = http.MaxBytesReader(w,r.Body,2048)
  decoder := json.NewDecoder(r.Body)
  decoder.DisallowUnknownFields()
  if decoder.Decode(&req)!=nil {http.Error(w,"Invalid request",http.StatusBadRequest);return}
  req.Division=strings.ToUpper(strings.TrimSpace(req.Division))
  req.Age=strings.ToUpper(strings.TrimSpace(req.Age))
  if req.Division!="MENS" && req.Division!="WOMENS" {http.Error(w,"Invalid division",http.StatusBadRequest);return}
  var teamCategory string
  if err:=db.QueryRow(r.Context(),`SELECT category FROM teams WHERE id=$1`,id).Scan(&teamCategory);err!=nil {http.Error(w,"Team not found",http.StatusNotFound);return}
  if teamCategory=="Old Boys" {req.Age="SENIOR"}
  if req.Age!="U13" && req.Age!="U15" && req.Age!="U17" && req.Age!="U20" && req.Age!="SENIOR" {http.Error(w,"Invalid age category",http.StatusBadRequest);return}
  tag,err:=db.Exec(r.Context(),`UPDATE teams SET football_division=$1, age_category=$2 WHERE id=$3 AND football_division IS NULL AND age_category IS NULL`,req.Division,req.Age,id)
  if err!=nil {http.Error(w,"Unable to save football category",http.StatusInternalServerError);return}
  if tag.RowsAffected()==0 {http.Error(w,"Classification already set or team not found; contact admin",http.StatusConflict);return}
  w.Header().Set("Content-Type","application/json")
  _=json.NewEncoder(w).Encode(map[string]string{"message":"Football category saved"})
 default: http.Error(w,"Method not allowed",http.StatusMethodNotAllowed)
 }
}
