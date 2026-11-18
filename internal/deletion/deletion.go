package deletion

import (
 "context"
 "encoding/json"
 "net/http"
 "net/mail"
 "strconv"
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
 tag,err:=conn.Exec(ctx,`UPDATE account_deletion_requests SET status=$2,admin_notes=$3,updated_at=NOW(),reviewed_at=NOW() WHERE id=$1 AND status IN ('PENDING','UNDER_REVIEW','AWAITING_VERIFICATION','REJECTED')`,b.ID,b.Status,strings.TrimSpace(b.Notes))
 if err!=nil {jsonReply(w,503,map[string]string{"error":"Unable to update request"});return}
 if tag.RowsAffected()==0 {jsonReply(w,404,map[string]string{"error":"Request not found or review already approved/completed"});return}
 jsonReply(w,200,map[string]string{"message":"Status saved"})
}

 // VerifyOwnership requires an authenticated team session and matching registered team identity.
 // It does not delete data or authorize irreversible deletion.
func VerifyOwnership(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost {jsonReply(w,405,map[string]string{"error":"Method not allowed"});return}
 teamIDStr,ok:=r.Context().Value("team_id").(string)
 if !ok {jsonReply(w,401,map[string]string{"error":"Invalid team session"});return}
 teamID,err:=strconv.Atoi(teamIDStr)
 if err!=nil||teamID<1 {jsonReply(w,401,map[string]string{"error":"Invalid team session"});return}
 r.Body=http.MaxBytesReader(w,r.Body,2048)
 var b struct{ RequestID int64 `json:"request_id"` }
 if json.NewDecoder(r.Body).Decode(&b)!=nil||b.RequestID<1 {jsonReply(w,400,map[string]string{"error":"Invalid request"});return}
 ctx,cancel:=context.WithTimeout(r.Context(),6*time.Second);defer cancel()
 conn,err:=database.ConnectContext(ctx);if err!=nil {jsonReply(w,503,map[string]string{"error":"Service unavailable"});return};defer conn.Close(context.Background())
 tag,err:=conn.Exec(ctx,`UPDATE account_deletion_requests d SET ownership_verified=TRUE, status='UNDER_REVIEW', updated_at=NOW()
 FROM teams t WHERE d.id=$1 AND t.id=$2 AND d.team_id=t.id AND lower(trim(d.requester_email))=lower(trim(t.email))
 AND lower(trim(d.team_name))=lower(trim(t.team_name)) AND d.status IN ('PENDING','UNDER_REVIEW','AWAITING_VERIFICATION')`,b.RequestID,teamID)
 if err!=nil {jsonReply(w,503,map[string]string{"error":"Unable to verify ownership"});return}
 if tag.RowsAffected()==0 {jsonReply(w,403,map[string]string{"error":"Request not eligible or account identity does not match"});return}
 jsonReply(w,200,map[string]string{"message":"Account ownership confirmed by authenticated team session. No data was deleted."})
}

type impactItem struct {Table string `json:"table"`;Count int64 `json:"count"`}
func Impact(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodGet {jsonReply(w,405,map[string]string{"error":"Method not allowed"});return}
 id,err:=strconv.ParseInt(r.URL.Query().Get("id"),10,64);if err!=nil||id<1 {jsonReply(w,400,map[string]string{"error":"Invalid request ID"});return}
 ctx,cancel:=context.WithTimeout(r.Context(),12*time.Second);defer cancel()
 conn,err:=database.ConnectContext(ctx);if err!=nil {jsonReply(w,503,map[string]string{"error":"Service unavailable"});return};defer conn.Close(context.Background())
 var teamID int64;var verified bool;var status string
 err=conn.QueryRow(ctx,`SELECT coalesce(team_id,0),ownership_verified,status FROM account_deletion_requests WHERE id=$1`,id).Scan(&teamID,&verified,&status)
 if err!=nil {jsonReply(w,404,map[string]string{"error":"Request not found"});return}
 if teamID==0 {jsonReply(w,409,map[string]string{"error":"Request has no linked team; manual review required"});return}
 tables:=[]struct{table,column string}{
 {"match_requests","sender_team_id"},{"match_requests","receiver_team_id"},{"match_messages","sender_team_id"},{"match_chat_reads","team_id"},{"match_result_submissions","team_id"},{"match_team_completions","team_id"},{"payments","team_id"},{"squad_players","team_id"},{"team_logos","team_id"},{"verification_documents","team_id"},
 }
 out:=[]impactItem{}
 for _,t:=range tables{
 var count int64
 // All identifiers are static, never user input.
 err=conn.QueryRow(ctx,"SELECT count(*) FROM "+t.table+" WHERE "+t.column+"=$1",teamID).Scan(&count)
 if err!=nil {jsonReply(w,503,map[string]string{"error":"Unable to inspect dependencies"});return}
 out=append(out,impactItem{Table:t.table+"."+t.column,Count:count})
 }
 jsonReply(w,200,map[string]any{"request_id":id,"team_id":teamID,"ownership_verified":verified,"status":status,"dependencies":out,"warning":"Preview only. Payments and shared match history require retention/anonymization decisions; no deletion performed."})
}
func Approve(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost {jsonReply(w,405,map[string]string{"error":"Method not allowed"});return}
 r.Body=http.MaxBytesReader(w,r.Body,4096)
 var b struct{ID int64 `json:"id"`;Confirmation string `json:"confirmation"`;Note string `json:"note"`}
 if json.NewDecoder(r.Body).Decode(&b)!=nil||b.ID<1||b.Confirmation!="APPROVE REVIEW ONLY"||len(strings.TrimSpace(b.Note))<20||len(b.Note)>1000 {jsonReply(w,400,map[string]string{"error":"Explicit approval confirmation and review note (20-1000 characters) required"});return}
 ctx,cancel:=context.WithTimeout(r.Context(),6*time.Second);defer cancel()
 conn,err:=database.ConnectContext(ctx);if err!=nil {jsonReply(w,503,map[string]string{"error":"Service unavailable"});return};defer conn.Close(context.Background())
 tag,err:=conn.Exec(ctx,`UPDATE account_deletion_requests SET status='APPROVED_FOR_DELETION',approved_at=NOW(),approval_note=$2,updated_at=NOW() WHERE id=$1 AND ownership_verified=TRUE AND team_id IS NOT NULL AND status='UNDER_REVIEW'`,b.ID,strings.TrimSpace(b.Note))
 if err!=nil {jsonReply(w,503,map[string]string{"error":"Unable to approve request"});return}
 if tag.RowsAffected()==0 {jsonReply(w,409,map[string]string{"error":"Only verified requests under review can be approved"});return}
 jsonReply(w,200,map[string]string{"message":"Review approved. No account data was deleted. Deletion execution is disabled pending retention and security review."})
}

 
// PrepareDeactivation atomically marks an approved team as deletion-pending.
// It does not erase financial records, documents, or shared match history.
// Admins must review the impact before invoking this separately gated action.
func PrepareDeactivation(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost {jsonReply(w,405,map[string]string{"error":"Method not allowed"});return}
 r.Body=http.MaxBytesReader(w,r.Body,2048)
 var b struct{ID int64 `json:"id"`;Confirmation string `json:"confirmation"`}
 if json.NewDecoder(r.Body).Decode(&b)!=nil||b.ID<1||b.Confirmation!="DEACTIVATE APPROVED TEAM" {
  jsonReply(w,400,map[string]string{"error":"Explicit deactivation confirmation required"});return
 }
 ctx,cancel:=context.WithTimeout(r.Context(),8*time.Second);defer cancel()
 conn,err:=database.ConnectContext(ctx);if err!=nil {jsonReply(w,503,map[string]string{"error":"Service unavailable"});return};defer conn.Close(context.Background())
 tx,err:=conn.Begin(ctx);if err!=nil {jsonReply(w,503,map[string]string{"error":"Unable to begin review"});return}
 defer tx.Rollback(context.Background())
 var teamID int64
 err=tx.QueryRow(ctx,`SELECT d.team_id FROM account_deletion_requests d JOIN teams t ON t.id=d.team_id
 WHERE d.id=$1 AND d.ownership_verified=TRUE AND d.status='APPROVED_FOR_DELETION'
 AND d.approved_at IS NOT NULL AND t.deletion_pending_at IS NULL FOR UPDATE OF d,t`,b.ID).Scan(&teamID)
 if err!=nil {jsonReply(w,409,map[string]string{"error":"Request not eligible or team already deactivated"});return}
 tag,err:=tx.Exec(ctx,`UPDATE teams SET deletion_pending_at=NOW() WHERE id=$1 AND deletion_pending_at IS NULL`,teamID)
 if err!=nil||tag.RowsAffected()!=1 {jsonReply(w,503,map[string]string{"error":"Unable to deactivate team"});return}
 _,err=tx.Exec(ctx,`INSERT INTO account_deletion_audit(request_id,event_type,actor_type,details)
 VALUES ($1,'DELETION_PREPARED','ADMIN',jsonb_build_object('team_id',$2,'data_deleted',false))`,b.ID,teamID)
 if err!=nil {jsonReply(w,503,map[string]string{"error":"Unable to record audit"});return}
 if err=tx.Commit(ctx);err!=nil {jsonReply(w,503,map[string]string{"error":"Unable to commit deactivation"});return}
 jsonReply(w,200,map[string]any{"message":"Team access deactivated; no account records deleted.","request_id":b.ID,"team_id":teamID})
}
