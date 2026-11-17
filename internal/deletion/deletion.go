package deletion

import (
 "context"
 "encoding/json"
 "net/http"
 "net/mail"
 "strings"
 "time"

 "football-team-network/internal/database"
)

type requestBody struct { TeamName string `json:"team_name"`; Email string `json:"email"`; Reason string `json:"reason"`; Website string `json:"website"` }
func jsonReply(w http.ResponseWriter,status int,v any){w.Header().Set("Content-Type","application/json");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(v)}
func Submit(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost {jsonReply(w,405,map[string]string{"error":"Method not allowed"});return}
 r.Body=http.MaxBytesReader(w,r.Body,4096)
 var b requestBody
 if err:=json.NewDecoder(r.Body).Decode(&b);err!=nil {jsonReply(w,400,map[string]string{"error":"Invalid request"});return}
 if b.Website!="" {jsonReply(w,200,map[string]string{"message":"Request received"});return}
 b.TeamName=strings.TrimSpace(b.TeamName);b.Email=strings.ToLower(strings.TrimSpace(b.Email));b.Reason=strings.TrimSpace(b.Reason)
 if len(b.TeamName)<2||len(b.TeamName)>100||len(b.Email)>254||len(b.Reason)>500 {jsonReply(w,400,map[string]string{"error":"Invalid form fields"});return}
 if _,err:=mail.ParseAddress(b.Email);err!=nil {jsonReply(w,400,map[string]string{"error":"Invalid email"});return}
 ctx,cancel:=context.WithTimeout(r.Context(),5*time.Second);defer cancel()
 conn,err:=database.ConnectContext(ctx);if err!=nil {jsonReply(w,503,map[string]string{"error":"Request service unavailable"});return};defer conn.Close(context.Background())
 // Do not reveal whether a team/email exists.
 _,err=conn.Exec(ctx,`INSERT INTO account_deletion_requests(team_id,team_name,requester_email,reason)
 VALUES ((SELECT id FROM teams WHERE lower(email)=lower($2) AND lower(team_name)=lower($1) ORDER BY id LIMIT 1),$1,$2,$3)`,b.TeamName,b.Email,b.Reason)
 if err!=nil {jsonReply(w,503,map[string]string{"error":"Unable to save request"});return}
 jsonReply(w,201,map[string]string{"message":"Request received"})
}
func List(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodGet {jsonReply(w,405,map[string]string{"error":"Method not allowed"});return}
 ctx,cancel:=context.WithTimeout(r.Context(),6*time.Second);defer cancel()
 conn,err:=database.ConnectContext(ctx);if err!=nil {jsonReply(w,503,map[string]string{"error":"Request service unavailable"});return};defer conn.Close(context.Background())
 rows,err:=conn.Query(ctx,`SELECT id,team_name,requester_email,coalesce(reason,''),status,ownership_verified,coalesce(admin_notes,''),created_at,updated_at FROM account_deletion_requests ORDER BY created_at DESC LIMIT 100`)
 if err!=nil {jsonReply(w,503,map[string]string{"error":"Unable to load requests"});return};defer rows.Close()
 type item struct{ ID int64 `json:"id"`;TeamName string `json:"team_name"`;Email string `json:"email"`;Reason string `json:"reason"`;Status string `json:"status"`;Verified bool `json:"ownership_verified"`;Notes string `json:"admin_notes"`;Created time.Time `json:"created_at"`;Updated time.Time `json:"updated_at"` }
 out:=[]item{}
 for rows.Next(){var x item;if err:=rows.Scan(&x.ID,&x.TeamName,&x.Email,&x.Reason,&x.Status,&x.Verified,&x.Notes,&x.Created,&x.Updated);err!=nil{jsonReply(w,500,map[string]string{"error":"Unable to load requests"});return};out=append(out,x)}
 if rows.Err()!=nil {jsonReply(w,500,map[string]string{"error":"Unable to load requests"});return}
 jsonReply(w,200,out)
}
func Update(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost {jsonReply(w,405,map[string]string{"error":"Method not allowed"});return}
 r.Body=http.MaxBytesReader(w,r.Body,4096)
 var b struct{ ID int64 `json:"id"`;Status string `json:"status"`;Notes string `json:"admin_notes"` }
 if json.NewDecoder(r.Body).Decode(&b)!=nil||b.ID<1||len(b.Notes)>2000 {jsonReply(w,400,map[string]string{"error":"Invalid request"});return}
 switch b.Status {case "PENDING","UNDER_REVIEW","AWAITING_VERIFICATION","REJECTED":default:jsonReply(w,400,map[string]string{"error":"Unsupported status. Completion requires a separate verified deletion workflow."});return}
 ctx,cancel:=context.WithTimeout(r.Context(),5*time.Second);defer cancel()
 conn,err:=database.ConnectContext(ctx);if err!=nil{jsonReply(w,503,map[string]string{"error":"Request service unavailable"});return};defer conn.Close(context.Background())
 tag,err:=conn.Exec(ctx,`UPDATE account_deletion_requests SET status=$2,admin_notes=$3,updated_at=NOW(),reviewed_at=NOW() WHERE id=$1 AND status<>'COMPLETED'`,b.ID,b.Status,strings.TrimSpace(b.Notes))
 if err!=nil {jsonReply(w,503,map[string]string{"error":"Unable to update request"});return}
 if tag.RowsAffected()==0 {jsonReply(w,404,map[string]string{"error":"Request not found or already completed"});return}
 jsonReply(w,200,map[string]string{"message":"Status saved"})
}
