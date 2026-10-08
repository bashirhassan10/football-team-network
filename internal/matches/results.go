package matches

import (
 "context"
 "encoding/json"
 "net/http"
 "strconv"

 "football-team-network/internal/database"
)

// SubmitMatchResult requires matching score submissions from both participants.
// Scores are always ordered sender first, receiver second.
func SubmitMatchResult(w http.ResponseWriter,r *http.Request) {
 if r.Method!=http.MethodPost {http.Error(w,"Method not allowed",405);return}
 idText,ok:=r.Context().Value("team_id").(string)
 if !ok {http.Error(w,"Unauthorized",401);return}
 teamID,err:=strconv.Atoi(idText)
 if err!=nil||teamID<=0 {http.Error(w,"Unauthorized",401);return}
 var input struct {MatchRequestID int `json:"match_request_id"`; SenderScore int `json:"sender_score"`; ReceiverScore int `json:"receiver_score"`}
 r.Body=http.MaxBytesReader(w,r.Body,4096)
 decoder:=json.NewDecoder(r.Body)
 decoder.DisallowUnknownFields()
 if decoder.Decode(&input)!=nil||input.MatchRequestID<=0||input.SenderScore<0||input.ReceiverScore<0||input.SenderScore>99||input.ReceiverScore>99 {http.Error(w,"Invalid match result",400);return}
 conn,err:=database.ConnectContext(r.Context())
 if err!=nil {http.Error(w,"Database unavailable",500);return}
 defer conn.Close(context.Background())
 tx,err:=conn.Begin(r.Context())
 if err!=nil {http.Error(w,"Unable to begin transaction",500);return}
 defer tx.Rollback(r.Context())
 var sender,receiver int
 var status string
 err=tx.QueryRow(r.Context(),`SELECT sender_team_id,receiver_team_id,status FROM match_requests WHERE id=$1 FOR UPDATE`,input.MatchRequestID).Scan(&sender,&receiver,&status)
 if err!=nil {http.Error(w,"Match not found",404);return}
 if teamID!=sender&&teamID!=receiver {http.Error(w,"Not a participant",403);return}
 if status!="ACCEPTED" {http.Error(w,"Only accepted matches can record results",409);return}
 _,err=tx.Exec(r.Context(),`INSERT INTO match_result_submissions(match_request_id,team_id,sender_score,receiver_score) VALUES($1,$2,$3,$4) ON CONFLICT(match_request_id,team_id) DO UPDATE SET sender_score=EXCLUDED.sender_score,receiver_score=EXCLUDED.receiver_score,submitted_at=NOW()`,input.MatchRequestID,teamID,input.SenderScore,input.ReceiverScore)
 if err!=nil {http.Error(w,"Unable to save result",500);return}
 var count int
 err=tx.QueryRow(r.Context(),`SELECT COUNT(*) FROM match_result_submissions WHERE match_request_id=$1 AND sender_score=$2 AND receiver_score=$3`,input.MatchRequestID,input.SenderScore,input.ReceiverScore).Scan(&count)
 if err!=nil {http.Error(w,"Unable to check confirmations",500);return}
 confirmed:=false
 if count==2 {
  _,err=tx.Exec(r.Context(),`INSERT INTO match_results(match_request_id,sender_score,receiver_score) VALUES($1,$2,$3)`,input.MatchRequestID,input.SenderScore,input.ReceiverScore)
  if err!=nil {http.Error(w,"Unable to confirm result",500);return}
  _,err=tx.Exec(r.Context(),`UPDATE match_requests SET status='COMPLETED',updated_at=NOW() WHERE id=$1 AND status='ACCEPTED'`,input.MatchRequestID)
  if err!=nil {http.Error(w,"Unable to complete match",500);return}
  confirmed=true
 }
 if err=tx.Commit(r.Context());err!=nil {http.Error(w,"Unable to save result",500);return}
 w.Header().Set("Content-Type","application/json")
 json.NewEncoder(w).Encode(map[string]interface{}{"confirmed":confirmed,"message":map[bool]string{true:"Match result confirmed",false:"Result saved; waiting for matching confirmation"}[confirmed]})
}
