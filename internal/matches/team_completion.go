package matches

import (
 "context"
 "encoding/json"
 "net/http"
 "strconv"

 "football-team-network/internal/database"
)

// CompleteMatchForTeam records a team's own completion without changing shared match status.
func CompleteMatchForTeam(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost {http.Error(w,"Method not allowed",http.StatusMethodNotAllowed);return}
 idString,ok:=r.Context().Value("team_id").(string)
 if !ok {http.Error(w,"Unauthorized",http.StatusUnauthorized);return}
 teamID,err:=strconv.Atoi(idString)
 if err!=nil||teamID<=0 {http.Error(w,"Unauthorized",http.StatusUnauthorized);return}
 var body struct{ MatchRequestID int `json:"match_request_id"` }
 r.Body=http.MaxBytesReader(w,r.Body,4096)
 if json.NewDecoder(r.Body).Decode(&body)!=nil||body.MatchRequestID<=0 {http.Error(w,"Invalid match request",http.StatusBadRequest);return}
 conn,err:=database.ConnectContext(r.Context())
 if err!=nil {http.Error(w,"Database unavailable",http.StatusInternalServerError);return}
 defer conn.Close(context.Background())
 var allowed bool
 err=conn.QueryRow(r.Context(),`SELECT EXISTS(SELECT 1 FROM match_requests WHERE id=$1 AND status IN ('ACCEPTED','COMPLETED') AND (sender_team_id=$2 OR receiver_team_id=$2))`,body.MatchRequestID,teamID).Scan(&allowed)
 if err!=nil {http.Error(w,"Unable to check match",http.StatusInternalServerError);return}
 if !allowed {http.Error(w,"Match not eligible for completion",http.StatusForbidden);return}
 _,err=conn.Exec(r.Context(),`INSERT INTO match_team_completions(match_request_id,team_id) VALUES($1,$2) ON CONFLICT(match_request_id,team_id) DO NOTHING`,body.MatchRequestID,teamID)
 if err!=nil {http.Error(w,"Unable to complete match",http.StatusInternalServerError);return}
 w.Header().Set("Content-Type","application/json")
 json.NewEncoder(w).Encode(map[string]any{"completed_for_team":true,"match_request_id":body.MatchRequestID})
}
