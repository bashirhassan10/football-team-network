package matches

import (
 "context"
 "encoding/json"
 "net/http"
 "time"
 "football-team-network/internal/database"
)

type Fixture struct {
 ID int `json:"id"`
 SenderTeamID int `json:"sender_team_id"`
 ReceiverTeamID int `json:"receiver_team_id"`
 MatchDate time.Time `json:"match_date"`
 Location string `json:"location"`
 Status string `json:"status"`
}

// AcceptedFixtures exposes confirmed fixtures to signed-in team accounts only.
// No pending requests, private contact details, or payment information.
func AcceptedFixtures(w http.ResponseWriter,r *http.Request) {
 if r.Method!=http.MethodGet {http.Error(w,"Method not allowed",http.StatusMethodNotAllowed);return}
 db,err:=database.ConnectContext(r.Context())
 if err!=nil {http.Error(w,"Database unavailable",http.StatusInternalServerError);return}
 defer db.Close(context.Background())
 rows,err:=db.Query(r.Context(),`SELECT id,sender_team_id,receiver_team_id,match_date,COALESCE(location,''),status FROM match_requests WHERE status='ACCEPTED' ORDER BY match_date ASC LIMIT 500`)
 if err!=nil {http.Error(w,"Unable to load fixtures",http.StatusInternalServerError);return}
 defer rows.Close()
 fixtures:=[]Fixture{}
 for rows.Next(){var f Fixture;if err=rows.Scan(&f.ID,&f.SenderTeamID,&f.ReceiverTeamID,&f.MatchDate,&f.Location,&f.Status);err!=nil {http.Error(w,"Unable to read fixtures",http.StatusInternalServerError);return};fixtures=append(fixtures,f)}
 if rows.Err()!=nil {http.Error(w,"Unable to read fixtures",http.StatusInternalServerError);return}
 w.Header().Set("Content-Type","application/json")
 _=json.NewEncoder(w).Encode(fixtures)
}
