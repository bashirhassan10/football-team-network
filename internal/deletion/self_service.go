package deletion

import (
 "context"
 "encoding/json"
 "net/http"
 "strconv"
 "time"

 "football-team-network/internal/database"
 "github.com/jackc/pgx/v5"
 "golang.org/x/crypto/bcrypt"
)

func authenticatedTeam(r *http.Request)int{raw,_:=r.Context().Value("team_id").(string);id,_:=strconv.Atoi(raw);return id}

// Rate limits are per team and stored in PostgreSQL, not per process. Passwords
// are never persisted. Successful reauthentication clears failed attempts.
func reauthenticate(ctx context.Context,db *pgx.Conn,id int,password string)(int,string){
 var attempts int
 err:=db.QueryRow(ctx,`INSERT INTO deletion_auth_windows(team_id,window_start,attempts) VALUES($1,now(),1)
 ON CONFLICT(team_id) DO UPDATE SET attempts=CASE WHEN deletion_auth_windows.window_start < now()-interval '15 minutes' THEN 1 ELSE deletion_auth_windows.attempts+1 END,
 window_start=CASE WHEN deletion_auth_windows.window_start < now()-interval '15 minutes' THEN now() ELSE deletion_auth_windows.window_start END RETURNING attempts`,id).Scan(&attempts)
 if err!=nil{return 503,"Ownership verification unavailable"};if attempts>5{return 429,"Too many verification attempts. Wait 15 minutes before trying again."}
 var hash string
 err=db.QueryRow(ctx,`SELECT password_hash FROM teams WHERE id=$1 AND deletion_pending_at IS NULL`,id).Scan(&hash)
 if err!=nil||bcrypt.CompareHashAndPassword([]byte(hash),[]byte(password))!=nil{return 403,"Account reauthentication failed"}
 if _,err=db.Exec(ctx,`DELETE FROM deletion_auth_windows WHERE team_id=$1`,id);err!=nil{return 503,"Ownership verification unavailable"}
 return 0,""
}

func MyRequests(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodGet{jsonReply(w,405,map[string]string{"error":"Method not allowed"});return}
 id:=authenticatedTeam(r);if id<1{jsonReply(w,401,map[string]string{"error":"Unauthorized"});return}
 ctx,cancel:=context.WithTimeout(r.Context(),6*time.Second);defer cancel()
 db,err:=database.ConnectContext(ctx);if err!=nil{jsonReply(w,503,map[string]string{"error":"Request service unavailable"});return};defer db.Close(context.Background())
 rows,err:=db.Query(ctx,`SELECT id,status,COALESCE(ownership_verified AND ownership_verified_at > now()-interval '24 hours',false),created_at,updated_at FROM account_deletion_requests WHERE team_id=$1 ORDER BY created_at DESC,id DESC LIMIT 50`,id)
 if err!=nil{jsonReply(w,503,map[string]string{"error":"Unable to load your requests"});return};defer rows.Close()
 type item struct{ID int64 `json:"id"`;Status string `json:"status"`;Fresh bool `json:"ownership_fresh"`;Created time.Time `json:"created_at"`;Updated time.Time `json:"updated_at"`}
 out:=[]item{};for rows.Next(){var x item;if rows.Scan(&x.ID,&x.Status,&x.Fresh,&x.Created,&x.Updated)!=nil{jsonReply(w,503,map[string]string{"error":"Unable to load your requests"});return};out=append(out,x)}
 if rows.Err()!=nil{jsonReply(w,503,map[string]string{"error":"Unable to load your requests"});return};jsonReply(w,200,out)
}

func Cancel(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodPost{jsonReply(w,405,map[string]string{"error":"Method not allowed"});return}
 id:=authenticatedTeam(r);if id<1{jsonReply(w,401,map[string]string{"error":"Unauthorized"});return}
 r.Body=http.MaxBytesReader(w,r.Body,2048);var b struct{ID int64 `json:"request_id"`;Password string `json:"password"`}
 if json.NewDecoder(r.Body).Decode(&b)!=nil||b.ID<1||len(b.Password)<1||len(b.Password)>72{jsonReply(w,400,map[string]string{"error":"Request and current password required"});return}
 ctx,cancel:=context.WithTimeout(r.Context(),8*time.Second);defer cancel();db,err:=database.ConnectContext(ctx);if err!=nil{jsonReply(w,503,map[string]string{"error":"Request service unavailable"});return};defer db.Close(context.Background())
 if code,message:=reauthenticate(ctx,db,id,b.Password);code!=0{jsonReply(w,code,map[string]string{"error":message});return}
 tx,err:=db.Begin(ctx);if err!=nil{jsonReply(w,503,map[string]string{"error":"Unable to cancel request"});return};defer tx.Rollback(context.Background())
 var status string
 err=tx.QueryRow(ctx,`SELECT d.status FROM account_deletion_requests d JOIN teams t ON t.id=d.team_id WHERE d.id=$1 AND d.team_id=$2 AND t.deletion_pending_at IS NULL FOR UPDATE OF d,t`,b.ID,id).Scan(&status)
 if err!=nil{jsonReply(w,409,map[string]string{"error":"Request unavailable or account deactivation has begun"});return}
 if status=="CANCELLED"{jsonReply(w,200,map[string]string{"status":"CANCELLED"});return}
 switch status{case "PENDING","UNDER_REVIEW","AWAITING_VERIFICATION","APPROVED_FOR_DELETION":default:jsonReply(w,409,map[string]string{"error":"Request cannot be cancelled in this state"});return}
 _,err=tx.Exec(ctx,`UPDATE account_deletion_requests SET status='CANCELLED',ownership_verified=false,ownership_verified_at=NULL,approved_at=NULL,approval_note=NULL,updated_at=now() WHERE id=$1`,b.ID)
 if err==nil{_,err=tx.Exec(ctx,`INSERT INTO account_deletion_audit(request_id,event_type,actor_type,details) VALUES($1,'DELETION_CANCELLED','TEAM','{}')`,b.ID)}
 if err!=nil||tx.Commit(ctx)!=nil{jsonReply(w,503,map[string]string{"error":"Unable to cancel request"});return}
 jsonReply(w,200,map[string]string{"status":"CANCELLED","message":"Your request was cancelled. Your account remains active."})
}
